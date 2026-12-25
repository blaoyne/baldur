package sshx

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/binary"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// testServer – mały serwer SSH: klucz z authorized albo hasło "tajne"; "exec" = bash -c.
type testServer struct {
	addr       string
	ln         net.Listener
	authorized sync.Map // klucz → true
	conns      int
	mu         sync.Mutex
}

func startServer(t *testing.T, hostKey ssh.Signer) *testServer {
	return startServerKeys(t, []ssh.Signer{hostKey})
}

func startServerKeys(t *testing.T, hostKeys []ssh.Signer) *testServer {
	t.Helper()
	s := &testServer{}
	cfg := &ssh.ServerConfig{
		PublicKeyCallback: func(_ ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
			if _, ok := s.authorized.Load(string(k.Marshal())); ok {
				return nil, nil
			}
			return nil, io.EOF
		},
		PasswordCallback: func(_ ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
			if string(p) == "tajne" {
				return nil, nil
			}
			return nil, io.EOF
		},
	}
	for _, k := range hostKeys {
		cfg.AddHostKey(k)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s.ln, s.addr = ln, ln.Addr().String()
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			s.mu.Lock()
			s.conns++
			s.mu.Unlock()
			go s.serve(c, cfg)
		}
	}()
	return s
}

func (s *testServer) serve(c net.Conn, cfg *ssh.ServerConfig) {
	_, chans, reqs, err := ssh.NewServerConn(c, cfg)
	if err != nil {
		return
	}
	go func() {
		for r := range reqs {
			if r.WantReply {
				_ = r.Reply(true, nil)
			}
		}
	}()
	for nc := range chans {
		ch, rq, err := nc.Accept()
		if err != nil {
			continue
		}
		go func() {
			defer ch.Close()
			for r := range rq {
				switch r.Type {
				case "pty-req", "env":
					_ = r.Reply(true, nil)
				case "exec":
					n := binary.BigEndian.Uint32(r.Payload)
					cmd := string(r.Payload[4 : 4+n])
					_ = r.Reply(true, nil)
					x := exec.Command("bash", "-c", cmd)
					x.Stdout, x.Stderr = ch, ch.Stderr()
					in, _ := x.StdinPipe()
					go func() { _, _ = io.Copy(in, ch); in.Close() }()
					code := 0
					if err := x.Run(); err != nil {
						if ee, ok := err.(*exec.ExitError); ok {
							code = ee.ExitCode()
						} else {
							code = 127
						}
					}
					_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ C uint32 }{uint32(code)}))
					return
				default:
					_ = r.Reply(false, nil)
				}
			}
		}()
	}
}

func ecdsaKey() (ssh.Signer, error) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	return ssh.NewSignerFromKey(k)
}

func knownhostsLine(host, port string, k ssh.PublicKey) string {
	return knownhosts.Line([]string{knownhosts.Normalize(net.JoinHostPort(host, port))}, k)
}

func setup(t *testing.T) (*testServer, string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("BALDUR_SSH_DIR", dir)
	KnownHostsFile = filepath.Join(t.TempDir(), "known_hosts")
	_, hk, _ := ed25519.GenerateKey(rand.Reader)
	hs, _ := ssh.NewSignerFromKey(hk)
	s := startServer(t, hs)
	_, pub, err := GenerateKey("test")
	if err != nil {
		t.Fatal(err)
	}
	k, _, _, _, _ := ssh.ParseAuthorizedKey([]byte(pub))
	s.authorized.Store(string(k.Marshal()), true)
	return s, "tester@" + s.addr
}

func TestPoolRun(t *testing.T) {
	s, spec := setup(t)
	p := NewPool()
	defer p.CloseAll()
	var out []string
	code, err := p.Run(context.Background(), spec, "cat; echo koniec; exit 3", []byte("ala\nma kota\n"), func(l string) { out = append(out, l) })
	if err != nil || code != 3 || strings.Join(out, "|") != "ala|ma kota|koniec" {
		t.Fatalf("code=%d err=%v out=%v", code, err, out)
	}
	// kolejne polecenia idą tym samym połączeniem
	for i := 0; i < 5; i++ {
		if _, err := p.Run(context.Background(), spec, "true", nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	if s.conns != 1 {
		t.Fatalf("połączeń: %d (ma być 1 – IPS)", s.conns)
	}
	if d, err := p.Rtt(spec); err != nil || d <= 0 {
		t.Fatalf("rtt %v %v", d, err)
	}
	b, _ := os.ReadFile(KnownHostsFile)
	if !strings.Contains(string(b), "ssh-ed25519") {
		t.Fatal("known_hosts nie zapisany")
	}
}

func TestHostKeyChanged(t *testing.T) {
	_, spec := setup(t)
	p := NewPool()
	if err := p.TestKey(spec); err != nil {
		t.Fatal(err)
	}
	p.CloseAll()
	// ten sam adres, nowy klucz serwera → odmowa
	b, _ := os.ReadFile(KnownHostsFile)
	addr := strings.TrimPrefix(spec, "tester@")
	_, hk, _ := ed25519.GenerateKey(rand.Reader)
	hs, _ := ssh.NewSignerFromKey(hk)
	pk := hs.PublicKey()
	line := strings.Fields(string(b))[0] + " " + pk.Type() + " " + strings.Fields(string(ssh.MarshalAuthorizedKey(pk)))[1]
	_ = os.WriteFile(KnownHostsFile, []byte(line+"\n"), 0o600)
	err := NewPool().TestKey("tester@" + addr)
	if err == nil || !strings.Contains(err.Error(), "się zmienił") {
		t.Fatalf("oczekiwano odmowy, jest %v", err)
	}
}

func TestPasswordPrompt(t *testing.T) {
	_, spec := setup(t)
	p := NewPool()
	defer p.CloseAll()
	var out []string
	code, err := p.RunWithPassword(context.Background(), spec, `printf 'sudo zapyta o hasło użytkownika x:\n'; printf '[sudo] password for x: '; read -r p; [ "$p" = sekret ] && echo dobrze`, "sekret", func(l string) { out = append(out, l) })
	if err != nil || code != 0 || !strings.Contains(strings.Join(out, "|"), "dobrze") {
		t.Fatalf("code=%d err=%v out=%v", code, err, out)
	}
	for _, l := range out {
		if strings.Contains(l, "sekret") {
			t.Fatal("hasło w wyjściu")
		}
	}
}

func TestInstallKey(t *testing.T) {
	s, spec := setup(t)
	home := t.TempDir()
	// „serwer” zapisze authorized_keys w HOME testu
	t.Setenv("HOME", home)
	_, pub, _ := PublicKey()
	s.authorized = sync.Map{}
	if err := InstallKey(spec, "złe", pub); err == nil || !strings.Contains(err.Error(), "złe hasło") {
		t.Fatalf("złe hasło: %v", err)
	}
	if err := InstallKey(spec, "tajne", pub); err != nil {
		t.Fatal(err)
	}
	if err := InstallKey(spec, "tajne", pub); err != nil { // drugi raz – bez duplikatu
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(home, ".ssh", "authorized_keys"))
	if strings.Count(string(b), "ssh-ed25519") != 1 {
		t.Fatalf("authorized_keys: %q", b)
	}
}

// serwer ma dwa klucze (ecdsa i ed25519), w known_hosts tylko ed25519 (tak zapisuje OpenSSH z Windows) – nie może to wyglądać na podmianę
func TestKnownKeyTypePreferred(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BALDUR_SSH_DIR", dir)
	KnownHostsFile = filepath.Join(t.TempDir(), "known_hosts")
	_, ek, _ := ed25519.GenerateKey(rand.Reader)
	es, _ := ssh.NewSignerFromKey(ek)
	ec, _ := ecdsaKey()
	s := startServerKeys(t, []ssh.Signer{es, ec})
	_, pub, _ := GenerateKey("test")
	k, _, _, _, _ := ssh.ParseAuthorizedKey([]byte(pub))
	s.authorized.Store(string(k.Marshal()), true)
	host, port, _ := net.SplitHostPort(s.addr)
	line := knownhostsLine(host, port, es.PublicKey())
	_ = os.WriteFile(filepath.Join(dir, "known_hosts"), []byte(line+"\n"), 0o600)
	if err := NewPool().TestKey("tester@" + s.addr); err != nil {
		t.Fatalf("znany klucz ed25519, a jest błąd: %v", err)
	}
}

// port 22 – tak jest na pve1, pbs i nas1 (w 2.0.0 tu był błąd: zawsze „klucz się zmienił”)
func TestKnownAlgosPort22(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BALDUR_SSH_DIR", dir)
	KnownHostsFile = ""
	_, ek, _ := ed25519.GenerateKey(rand.Reader)
	es, _ := ssh.NewSignerFromKey(ek)
	line := knownhosts.Line([]string{"pve1.example.com"}, es.PublicKey())
	_ = os.WriteFile(filepath.Join(dir, "known_hosts"), []byte(line+"\n"), 0o600)
	got := knownAlgos(Parse("root@pve1.example.com"))
	if len(got) != 1 || got[0] != ssh.KeyAlgoED25519 {
		t.Fatalf("algorytmy: %v", got)
	}
}

func TestParseConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BALDUR_SSH_DIR", dir)
	_ = os.WriteFile(filepath.Join(dir, "config"), []byte("Host nas1\n  HostName nas1.example.com\n  User admin\n  Port 2222\n"), 0o600)
	tg := Parse("nas1")
	if tg.Host != "nas1.example.com" || tg.User != "admin" || tg.Port != 2222 {
		t.Fatalf("%+v", tg)
	}
	tg = Parse("root@pve1.example.com")
	if tg.User != "root" || tg.Port != 22 {
		t.Fatalf("%+v", tg)
	}
	_ = time.Second
}

// serwer bez logowania hasłem – inny komunikat niż przy złym haśle
func TestInstallKeyNoPasswordAuth(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BALDUR_SSH_DIR", dir)
	KnownHostsFile = filepath.Join(t.TempDir(), "known_hosts")
	_, hk, _ := ed25519.GenerateKey(rand.Reader)
	hs, _ := ssh.NewSignerFromKey(hk)
	cfg := &ssh.ServerConfig{PublicKeyCallback: func(ssh.ConnMetadata, ssh.PublicKey) (*ssh.Permissions, error) { return nil, io.EOF }}
	cfg.AddHostKey(hs)
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { _, _, _, _ = ssh.NewServerConn(c, cfg) }()
		}
	}()
	_, pub, _ := GenerateKey("t")
	err := InstallKey("root@"+ln.Addr().String(), "cokolwiek", pub)
	if err == nil || !strings.Contains(err.Error(), "nie pozwala logować się hasłem") {
		t.Fatalf("%v", err)
	}
}
