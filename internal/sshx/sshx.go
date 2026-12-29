// Package sshx – połączenia SSH Baldura: jedno stałe połączenie na maszynę (systemy IPS potrafią blokować
// adres po >5 nowych połączeniach SSH w 2 minuty), klucze z ~/.ssh i agent OpenSSH, known_hosts.
package sshx

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"
)

// Target – "user@host[:port]" po rozwinięciu ~/.ssh/config.
type Target struct {
	User, Host string
	Port       int
	Identity   []string // IdentityFile z ~/.ssh/config
}

func (t Target) Addr() string { return net.JoinHostPort(t.Host, strconv.Itoa(t.Port)) }

func SSHDir() string {
	if d := os.Getenv("BALDUR_SSH_DIR"); d != "" {
		return d
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".ssh")
}

// Parse – "admin@nas1.example.com", "root@pve1:2222", albo alias z ~/.ssh/config.
func Parse(spec string) Target {
	t := Target{Port: 22}
	s := strings.TrimSpace(spec)
	if i := strings.LastIndex(s, "@"); i >= 0 {
		t.User, s = s[:i], s[i+1:]
	}
	if h, p, err := net.SplitHostPort(s); err == nil {
		s = h
		t.Port, _ = strconv.Atoi(p)
	}
	t.Host = s
	applyConfig(&t)
	if t.User == "" {
		t.User = "root"
	}
	if t.Port == 0 {
		t.Port = 22
	}
	return t
}

// applyConfig – najprostsza część ~/.ssh/config: Host (dokładna nazwa lub *), HostName, User, Port, IdentityFile.
func applyConfig(t *Target) {
	b, err := os.ReadFile(filepath.Join(SSHDir(), "config"))
	if err != nil {
		return
	}
	alias := t.Host
	match := false
	setUser, setPort, setHost := t.User != "", false, false
	for _, ln := range strings.Split(string(b), "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" || strings.HasPrefix(ln, "#") {
			continue
		}
		f := strings.Fields(strings.Replace(ln, "=", " ", 1))
		if len(f) < 2 {
			continue
		}
		k, v := strings.ToLower(f[0]), strings.Trim(f[1], `"`)
		if k == "host" {
			match = false
			for _, pat := range f[1:] {
				if ok, _ := filepath.Match(strings.ToLower(pat), strings.ToLower(alias)); ok {
					match = true
				}
			}
			continue
		}
		if !match {
			continue
		}
		switch k {
		case "hostname":
			if !setHost {
				t.Host, setHost = v, true
			}
		case "user":
			if !setUser {
				t.User, setUser = v, true
			}
		case "port":
			if !setPort {
				t.Port, _ = strconv.Atoi(v)
				setPort = true
			}
		case "identityfile":
			if strings.HasPrefix(v, "~") {
				h, _ := os.UserHomeDir()
				v = filepath.Join(h, v[1:])
			}
			t.Identity = append(t.Identity, v)
		}
	}
}

// ---------------------------------------------------------------- uwierzytelnianie

// keySigners – klucze bez hasła z ~/.ssh (i z IdentityFile); klucze z hasłem bierze agent.
func keySigners(t Target) []ssh.Signer {
	var out []ssh.Signer
	seen := map[string]bool{}
	files := append([]string{}, t.Identity...)
	for _, n := range []string{"id_ed25519", "id_ecdsa", "id_rsa"} {
		files = append(files, filepath.Join(SSHDir(), n))
	}
	for _, f := range files {
		if seen[f] {
			continue
		}
		seen[f] = true
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		if s, err := ssh.ParsePrivateKey(b); err == nil {
			out = append(out, s)
		}
	}
	return out
}

func authMethods(t Target, password string) ([]ssh.AuthMethod, func()) {
	var ms []ssh.AuthMethod
	closer := func() {}
	signers := keySigners(t)
	if c, err := dialAgent(); err == nil && c != nil {
		ag := agent.NewClient(c)
		if as, err := ag.Signers(); err == nil {
			signers = append(as, signers...)
		}
		closer = func() { c.Close() }
	}
	if len(signers) > 0 {
		ms = append(ms, ssh.PublicKeys(signers...))
	}
	if password != "" {
		ms = append(ms, ssh.Password(password), ssh.KeyboardInteractive(func(_, _ string, qs []string, _ []bool) ([]string, error) {
			a := make([]string, len(qs))
			for i := range a {
				a[i] = password
			}
			return a, nil
		}))
	}
	return ms, closer
}

// ---------------------------------------------------------------- known_hosts

// KnownHostsFile – własny plik Baldura (do ~/.ssh/known_hosts tylko czytamy).
var KnownHostsFile = ""

var khMu sync.Mutex

// odciski kluczy serwerów widziane przy połączeniu (do porównania z serwerem w Ustawieniach)
var (
	fpMu sync.Mutex
	fps  = map[string]string{}
)

// Fingerprint – SHA256 klucza serwera z ostatniego połączenia (pusty, gdy jeszcze nie łączyliśmy).
func (p *Pool) Fingerprint(spec string) string {
	t := Parse(spec)
	fpMu.Lock()
	defer fpMu.Unlock()
	return fps[t.Addr()]
}

func hostKeyCallback() ssh.HostKeyCallback {
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		fpMu.Lock()
		fps[hostname] = ssh.FingerprintSHA256(key)
		fpMu.Unlock()
		khMu.Lock()
		defer khMu.Unlock()
		var files []string
		for _, f := range []string{filepath.Join(SSHDir(), "known_hosts"), KnownHostsFile} {
			if f == "" {
				continue
			}
			if _, err := os.Stat(f); err == nil {
				files = append(files, f)
			}
		}
		if len(files) > 0 {
			cb, err := knownhosts.New(files...)
			if err == nil {
				err = cb(hostname, remote, key)
				if err == nil {
					return nil
				}
				var ke *knownhosts.KeyError
				if errors.As(err, &ke) && len(ke.Want) > 0 {
					return fmt.Errorf("klucz serwera %s się zmienił – jeśli to zamierzone (reinstalacja), usuń jego wpis z known_hosts", hostname)
				}
			}
		}
		// pierwszy raz: zapamiętujemy (jak ssh z „accept-new”)
		if KnownHostsFile == "" {
			return nil
		}
		_ = os.MkdirAll(filepath.Dir(KnownHostsFile), 0o755)
		f, err := os.OpenFile(KnownHostsFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return nil
		}
		defer f.Close()
		addrs := []string{knownhosts.Normalize(hostname)}
		if remote != nil {
			if ra := knownhosts.Normalize(remote.String()); ra != addrs[0] {
				addrs = append(addrs, ra)
			}
		}
		_, _ = f.WriteString(knownhosts.Line(addrs, key) + "\n")
		return nil
	}
}

// knownAlgos – typy kluczy zapisane już dla tego hosta (jak w OpenSSH: o te prosimy serwer najpierw,
// inaczej serwer mógłby pokazać inny typ klucza i wyglądałoby to na podmianę).
func knownAlgos(t Target) []string {
	var files []string
	for _, f := range []string{filepath.Join(SSHDir(), "known_hosts"), KnownHostsFile} {
		if f == "" {
			continue
		}
		if _, err := os.Stat(f); err == nil {
			files = append(files, f)
		}
	}
	if len(files) == 0 {
		return nil
	}
	cb, err := knownhosts.New(files...)
	if err != nil {
		return nil
	}
	_, probe, _ := ed25519.GenerateKey(rand.Reader)
	pk, _ := ssh.NewPublicKey(probe.Public())
	// adres z portem (host:22) – Normalize ucina „:22” i wtedy knownhosts nic nie znajduje
	err = cb(t.Addr(), &net.TCPAddr{IP: net.IPv4zero, Port: t.Port}, pk)
	var ke *knownhosts.KeyError
	if !errors.As(err, &ke) {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	add := func(a string) {
		if !seen[a] {
			seen[a] = true
			out = append(out, a)
		}
	}
	for _, k := range ke.Want {
		switch k.Key.Type() {
		case ssh.KeyAlgoRSA:
			add(ssh.KeyAlgoRSASHA512)
			add(ssh.KeyAlgoRSASHA256)
			add(ssh.KeyAlgoRSA)
		default:
			add(k.Key.Type())
		}
	}
	return out
}

// ---------------------------------------------------------------- pula połączeń

type conn struct {
	c    *ssh.Client
	done chan struct{}
}

type Pool struct {
	mu    sync.Mutex
	conns map[string]*conn
	dial  sync.Map // spec → *sync.Mutex (jedno zestawianie naraz na maszynę)
	slots sync.Map // spec → chan struct{} – sesje naraz na jednym połączeniu
}

// MaxSessions – sshd domyślnie wpuszcza 10 sesji na połączenie (MaxSessions); nadmiar kończy się
// „open failed”. Zostawiamy zapas na podtrzymanie i ręczne logowanie.
const MaxSessions = 8

func (p *Pool) slot(spec string) chan struct{} {
	c, _ := p.slots.LoadOrStore(spec, make(chan struct{}, MaxSessions))
	return c.(chan struct{})
}

func NewPool() *Pool { return &Pool{conns: map[string]*conn{}} }

func dialClient(spec, password string) (*ssh.Client, error) {
	t := Parse(spec)
	ms, closer := authMethods(t, password)
	defer closer()
	if len(ms) == 0 {
		return nil, errors.New("brak klucza SSH (Ustawienia → Logowanie kluczem)")
	}
	cfg := &ssh.ClientConfig{
		User:              t.User,
		Auth:              ms,
		HostKeyCallback:   hostKeyCallback(),
		HostKeyAlgorithms: knownAlgos(t),
		Timeout:           10 * time.Second,
	}
	c, err := ssh.Dial("tcp", t.Addr(), cfg)
	if err != nil {
		authMu.Lock()
		authErrs[spec] = err.Error()
		authMu.Unlock()
		if fe := Friendly(err); fe.Error() != err.Error() {
			return nil, fe
		}
		return nil, errors.New(strings.TrimPrefix(err.Error(), "ssh: handshake failed: "))
	}
	return c, nil
}

var (
	authMu   sync.Mutex
	authErrs = map[string]string{}
)

// lastAuth – surowy błąd ostatniego logowania (z listą metod, które serwer przyjmuje).
func lastAuth(spec string) string {
	authMu.Lock()
	defer authMu.Unlock()
	return authErrs[spec]
}

// Friendly – komunikat dla człowieka.
func Friendly(err error) error {
	if err == nil {
		return nil
	}
	s := strings.TrimPrefix(err.Error(), "ssh: handshake failed: ")
	switch {
	case strings.Contains(s, "unable to authenticate"):
		return errors.New("brak logowania kluczem (Ustawienia → Logowanie kluczem)")
	case strings.Contains(s, "i/o timeout"), strings.Contains(s, "deadline exceeded"):
		return errors.New("brak odpowiedzi (host wyłączony albo zablokowany przez IPS?)")
	case strings.Contains(s, "connection refused"):
		return errors.New("odmowa połączenia na porcie SSH")
	case strings.Contains(s, "no such host"):
		return errors.New("nieznana nazwa hosta")
	}
	return err
}

// Client – stałe połączenie (zestawiane przy pierwszym użyciu, podtrzymywane co 30 s).
func (p *Pool) Client(spec string) (*ssh.Client, error) {
	p.mu.Lock()
	if c, ok := p.conns[spec]; ok {
		p.mu.Unlock()
		return c.c, nil
	}
	p.mu.Unlock()
	lk, _ := p.dial.LoadOrStore(spec, &sync.Mutex{})
	lk.(*sync.Mutex).Lock()
	defer lk.(*sync.Mutex).Unlock()
	p.mu.Lock()
	if c, ok := p.conns[spec]; ok {
		p.mu.Unlock()
		return c.c, nil
	}
	p.mu.Unlock()
	c, err := dialClient(spec, "")
	if err != nil {
		return nil, err
	}
	cn := &conn{c: c, done: make(chan struct{})}
	p.mu.Lock()
	p.conns[spec] = cn
	p.mu.Unlock()
	go p.keepalive(spec, cn)
	return c, nil
}

func (p *Pool) keepalive(spec string, cn *conn) {
	tk := time.NewTicker(30 * time.Second)
	defer tk.Stop()
	go func() { _ = cn.c.Wait(); p.drop(spec, cn) }()
	for {
		select {
		case <-cn.done:
			return
		case <-tk.C:
			ch := make(chan error, 1)
			go func() { _, _, err := cn.c.SendRequest("keepalive@openssh.com", true, nil); ch <- err }()
			select {
			case err := <-ch:
				if err != nil {
					p.drop(spec, cn)
					return
				}
			case <-time.After(20 * time.Second):
				p.drop(spec, cn)
				return
			}
		}
	}
}

func (p *Pool) drop(spec string, cn *conn) {
	p.mu.Lock()
	if cur, ok := p.conns[spec]; ok && cur == cn {
		delete(p.conns, spec)
		select {
		case <-cn.done:
		default:
			close(cn.done)
		}
		_ = cn.c.Close()
	}
	p.mu.Unlock()
}

// Forget – zamyka połączenie (np. po zmianie adresu albo restarcie hosta).
func (p *Pool) Forget(spec string) {
	p.mu.Lock()
	cn := p.conns[spec]
	p.mu.Unlock()
	if cn != nil {
		p.drop(spec, cn)
	}
}

func (p *Pool) CloseAll() {
	p.mu.Lock()
	var all []string
	for k := range p.conns {
		all = append(all, k)
	}
	p.mu.Unlock()
	for _, k := range all {
		p.Forget(k)
	}
}

// Connected – czy mamy teraz otwarte połączenie.
func (p *Pool) Connected(spec string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, ok := p.conns[spec]
	return ok
}

// ---------------------------------------------------------------- polecenia

// Run – polecenie w nowej sesji stałego połączenia; stdout i stderr linia po linii do onLine.
// Przy zerwanym połączeniu (np. host po restarcie) – jedna ponowna próba z nowym połączeniem.
func (p *Pool) Run(ctx context.Context, spec, cmd string, stdin []byte, onLine func(string)) (int, error) {
	code, err, fresh := p.run(ctx, spec, cmd, stdin, onLine)
	if err != nil && !fresh && isConnErr(err) {
		code, err, _ = p.run(ctx, spec, cmd, stdin, onLine)
	}
	return code, err
}

func isConnErr(err error) bool {
	s := err.Error()
	return strings.Contains(s, "EOF") || strings.Contains(s, "closed") || strings.Contains(s, "reset") || strings.Contains(s, "broken pipe")
}

func (p *Pool) run(ctx context.Context, spec, cmd string, stdin []byte, onLine func(string)) (code int, err error, started bool) {
	sl := p.slot(spec)
	select {
	case sl <- struct{}{}:
	case <-ctx.Done():
		return -1, ctx.Err(), true
	}
	defer func() { <-sl }()
	c, err := p.Client(spec)
	if err != nil {
		return -1, err, true
	}
	s, err := c.NewSession()
	if err != nil {
		p.Forget(spec)
		return -1, err, false
	}
	defer s.Close()
	if stdin != nil {
		s.Stdin = bytes.NewReader(stdin)
	}
	pr, pw := io.Pipe()
	s.Stdout, s.Stderr = pw, pw
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for sc.Scan() {
			if onLine != nil {
				onLine(strings.TrimRight(sc.Text(), "\r"))
			}
		}
		_, _ = io.Copy(io.Discard, pr)
	}()
	if err := s.Start(cmd); err != nil {
		pw.Close()
		wg.Wait()
		p.Forget(spec)
		return -1, err, false
	}
	waitc := make(chan error, 1)
	go func() { waitc <- s.Wait() }()
	select {
	case err = <-waitc:
	case <-ctx.Done():
		_ = s.Signal(ssh.SIGTERM)
		_ = s.Close()
		err = ctx.Err()
	}
	pw.Close()
	wg.Wait()
	if err == nil {
		return 0, nil, true
	}
	var ee *ssh.ExitError
	if errors.As(err, &ee) {
		return ee.ExitStatus(), nil, true
	}
	var em *ssh.ExitMissingError
	if errors.As(err, &em) {
		// połączenie zerwane w trakcie (np. restart hosta)
		return -1, errors.New("połączenie przerwane"), true
	}
	return -1, err, true
}

// RunWithPassword – polecenie z terminalem (sudo pyta o hasło): hasło wpisywane, gdy pojawi się pytanie.
// Hasło nie trafia do onLine ani do logu.
func (p *Pool) RunWithPassword(ctx context.Context, spec, cmd, password string, onLine func(string)) (int, error) {
	c, err := p.Client(spec)
	if err != nil {
		return -1, err
	}
	s, err := c.NewSession()
	if err != nil {
		return -1, err
	}
	defer s.Close()
	if err := s.RequestPty("xterm", 40, 120, ssh.TerminalModes{ssh.ECHO: 0}); err != nil {
		return -1, err
	}
	in, _ := s.StdinPipe()
	out, _ := s.StdoutPipe()
	if err := s.Start(cmd); err != nil {
		return -1, err
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		r := bufio.NewReader(out)
		var line []byte
		sent := 0
		for {
			b, err := r.ReadByte()
			if err != nil {
				if len(line) > 0 && onLine != nil {
					onLine(string(line))
				}
				return
			}
			if b == '\n' {
				if onLine != nil {
					onLine(strings.TrimRight(string(line), "\r"))
				}
				line = line[:0]
				continue
			}
			line = append(line, b)
			l := strings.ToLower(strings.TrimSpace(string(line)))
			if strings.HasSuffix(l, ":") && (strings.Contains(l, "password") || strings.HasPrefix(l, "[sudo]")) {
				if sent >= 2 {
					_ = s.Signal(ssh.SIGINT)
					_ = s.Close()
					continue
				}
				sent++
				if onLine != nil {
					onLine(string(line) + " ••••")
				}
				line = line[:0]
				_, _ = io.WriteString(in, password+"\n")
			}
		}
	}()
	waitc := make(chan error, 1)
	go func() { waitc <- s.Wait() }()
	select {
	case err = <-waitc:
	case <-ctx.Done():
		_ = s.Close()
		err = ctx.Err()
	}
	<-done
	if err == nil {
		return 0, nil
	}
	var ee *ssh.ExitError
	if errors.As(err, &ee) {
		return ee.ExitStatus(), nil
	}
	return -1, err
}

// Rtt – czas odpowiedzi stałego połączenia (keepalive, bez uruchamiania czegokolwiek).
func (p *Pool) Rtt(spec string) (time.Duration, error) {
	p.mu.Lock()
	cn := p.conns[spec]
	p.mu.Unlock()
	if cn == nil {
		return 0, errors.New("brak połączenia")
	}
	t0 := time.Now()
	ch := make(chan error, 1)
	go func() { _, _, err := cn.c.SendRequest("keepalive@openssh.com", true, nil); ch <- err }()
	select {
	case err := <-ch:
		return time.Since(t0), err
	case <-time.After(5 * time.Second):
		return 0, errors.New("brak odpowiedzi")
	}
}

// TestKey – czy da się zalogować samym kluczem (otwiera stałe połączenie, które potem zostaje).
func (p *Pool) TestKey(spec string) error {
	_, err := p.Client(spec)
	return err
}

// InstallKey – logowanie hasłem i dopisanie klucza publicznego do ~/.ssh/authorized_keys.
func InstallKey(spec, password, pubKey string) error {
	c, err := dialClient(spec, password)
	if err != nil {
		if strings.Contains(err.Error(), "brak logowania kluczem") {
			if lastAuthErr := lastAuth(spec); lastAuthErr != "" && !strings.Contains(lastAuthErr, "password") && !strings.Contains(lastAuthErr, "keyboard-interactive") {
				return errors.New("serwer nie pozwala logować się hasłem przez SSH – dopisz klucz ręcznie, polecenie jest w tym samym oknie")
			}
			return errors.New("serwer nie przyjął hasła (złe hasło?)")
		}
		return err
	}
	defer c.Close()
	s, err := c.NewSession()
	if err != nil {
		return err
	}
	defer s.Close()
	s.Stdin = strings.NewReader(strings.TrimSpace(pubKey) + "\n")
	cmd := `umask 077; mkdir -p ~/.ssh && touch ~/.ssh/authorized_keys && sed -i 's/^\xef\xbb\xbf//' ~/.ssh/authorized_keys && ` +
		`read -r k && (grep -qxF "$k" ~/.ssh/authorized_keys || printf '%s\n' "$k" >> ~/.ssh/authorized_keys) && chmod 700 ~/.ssh && chmod 600 ~/.ssh/authorized_keys`
	out, err := s.CombinedOutput(cmd)
	if err != nil {
		return fmt.Errorf("%v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Shell – sesja z terminalem (PTY) na stałym połączeniu; cmd == "" to powłoka logowania.
type Shell struct {
	s    *ssh.Session
	in   io.WriteCloser
	out  io.Reader
	free func()
	once sync.Once
}

func (p *Pool) Shell(spec, cmd string, cols, rows int) (*Shell, error) {
	sl := p.slot(spec)
	select {
	case sl <- struct{}{}:
	default:
		return nil, errors.New("za dużo otwartych sesji na tym połączeniu – zamknij któryś terminal")
	}
	ok := false
	defer func() {
		if !ok {
			<-sl
		}
	}()
	c, err := p.Client(spec)
	if err != nil {
		return nil, err
	}
	s, err := c.NewSession()
	if err != nil {
		p.Forget(spec)
		return nil, err
	}
	if err := s.RequestPty("xterm-256color", rows, cols, ssh.TerminalModes{ssh.ECHO: 1, ssh.TTY_OP_ISPEED: 115200, ssh.TTY_OP_OSPEED: 115200}); err != nil {
		s.Close()
		return nil, err
	}
	in, err := s.StdinPipe()
	if err != nil {
		s.Close()
		return nil, err
	}
	out, err := s.StdoutPipe()
	if err != nil {
		s.Close()
		return nil, err
	}
	s.Stderr = nil // przy PTY stderr idzie tym samym strumieniem
	if cmd == "" {
		err = s.Shell()
	} else {
		err = s.Start(cmd)
	}
	if err != nil {
		s.Close()
		return nil, err
	}
	ok = true
	return &Shell{s: s, in: in, out: out, free: func() { <-sl }}, nil
}

// Stream – polecenie bez PTY z otwartym wejściem (logi na żywo). Zamknięcie sesji zamyka mu wejście.
func (p *Pool) Stream(spec, cmd string) (io.ReadWriteCloser, error) {
	sl := p.slot(spec)
	select {
	case sl <- struct{}{}:
	default:
		return nil, errors.New("za dużo otwartych sesji na tym połączeniu, spróbuj za chwilę")
	}
	ok := false
	defer func() {
		if !ok {
			<-sl
		}
	}()
	c, err := p.Client(spec)
	if err != nil {
		return nil, err
	}
	s, err := c.NewSession()
	if err != nil {
		p.Forget(spec)
		return nil, err
	}
	in, err := s.StdinPipe()
	if err == nil {
		var out io.Reader
		if out, err = s.StdoutPipe(); err == nil {
			if err = s.Start(cmd); err == nil {
				ok = true
				return &Shell{s: s, in: in, out: out, free: func() { <-sl }}, nil
			}
		}
	}
	s.Close()
	return nil, err
}

func (sh *Shell) Read(b []byte) (int, error)  { return sh.out.Read(b) }
func (sh *Shell) Write(b []byte) (int, error) { return sh.in.Write(b) }
func (sh *Shell) Resize(cols, rows int) error { return sh.s.WindowChange(rows, cols) }
func (sh *Shell) Close() error {
	sh.once.Do(sh.free)
	sh.in.Close()
	return sh.s.Close()
}
