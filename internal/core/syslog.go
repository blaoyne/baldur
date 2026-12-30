package core

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/blaoyne/baldur/internal/config"
)

// Serwer syslog: wpisy z routera, przełączników i innych urządzeń w sieci domowej.
// Nasłuch na UDP i TCP; zapis w osobnym katalogu, po jednym pliku na dzień. Treść nie trafia do logów Baldura ani do zgłoszeń błędów.

const (
	sysPort  = 5514 // poniżej 1024 usługa bez uprawnień roota nie wejdzie
	sysRing  = 3000
	sysPage  = 300
	sysTotal = 200 << 20 // wszystkie dni razem
	sysDay   = 100 << 20 // jeden dzień
	sysRate  = 1000      // wpisów na sekundę; reszta jest liczona i pomijana
	sysLine  = 8 << 10
)

// SysMsg – jeden wpis; ID to czas odbioru w mikrosekundach, zawsze rosnący
type SysMsg struct {
	ID   int64  `json:"id"`
	Src  string `json:"src"`
	Host string `json:"host"`
	Sev  int    `json:"sev"` // 0 awaria … 7 szczegóły
	App  string `json:"app,omitempty"`
	Msg  string `json:"msg"`
	Raw  string `json:"raw,omitempty"` // cały wpis CEF, bo Msg to tylko jego opis
}

type sysHost struct {
	Name string `json:"name"`
	Src  string `json:"src"`
	N    int    `json:"n"`
	Last int64  `json:"last"`
}

// SysView – odpowiedź dla ekranu
type SysView struct {
	On    bool      `json:"on"`
	Port  int       `json:"port"`
	Days  int       `json:"days"`
	Addr  string    `json:"addr"`
	Err   string    `json:"err,omitempty"`
	List  []SysMsg  `json:"list"` // od najnowszych
	More  bool      `json:"more"`
	Hosts []sysHost `json:"hosts"`
	Drop  int       `json:"drop"`
	Full  bool      `json:"full"` // dzisiejszy plik osiągnął limit
	Size  int64     `json:"size"`
}

type syslogd struct {
	mu    sync.Mutex
	dir   string
	days  int
	port  int
	err   string
	stop  func()
	ring  []SysMsg
	last  int64
	hosts map[string]*sysHost
	f     *os.File
	w     *bufio.Writer
	day   string
	size  int64
	full  bool
	drop  int
	sec   int64
	inSec int
}

func syslogDir() string { return filepath.Join(config.Dir(), "syslog") }

// sysCfg – "5514 14" (port i liczba dni); puste = wyłączony
func sysCfg(s string) (port, days int, on bool) {
	port, days = sysPort, 14
	f := strings.Fields(s)
	if len(f) != 2 {
		return port, days, false
	}
	p, e1 := strconv.Atoi(f[0])
	d, e2 := strconv.Atoi(f[1])
	if e1 != nil || e2 != nil || p < 1 || p > 65535 || d < 1 || d > 90 {
		return port, days, false
	}
	return p, d, true
}

// SyslogStart – włącza nasłuch według ustawień; wołane przy starcie serwera i po zmianie opcji
func (a *App) SyslogStart() {
	if a.Mode == "window" {
		return
	}
	port, days, on := sysCfg(a.Config().Syslog)
	a.sysMu.Lock()
	defer a.sysMu.Unlock()
	if a.sys != nil {
		a.sys.close()
	}
	s := &syslogd{dir: syslogDir(), days: days, port: port, hosts: map[string]*sysHost{}}
	a.sys = s
	if on {
		if err := s.listen(); err != nil {
			s.err = err.Error()
		}
	}
}

// SyslogSet – włączenie, port i liczba dni
func (a *App) SyslogSet(on bool, port, days int) error {
	if a.Mode == "window" {
		return errors.New("serwer syslog działa tylko w wersji na serwerze")
	}
	v := ""
	if on {
		if port < 1024 || port > 65535 {
			return errors.New("port ma być od 1024 do 65535; niższe są zastrzeżone dla roota")
		}
		if days < 1 || days > 90 {
			return errors.New("liczba dni ma być od 1 do 90")
		}
		v = fmt.Sprintf("%d %d", port, days)
	}
	a.mu.Lock()
	a.cfg.Syslog = v
	c := a.cfg
	a.mu.Unlock()
	if err := c.Save(); err != nil {
		return err
	}
	a.SyslogStart()
	a.changed()
	a.sysMu.Lock()
	defer a.sysMu.Unlock()
	if a.sys.err != "" {
		return errors.New(a.sys.err)
	}
	return nil
}

// SyslogPort – port, na którym trwa nasłuch; 0 = wyłączony
func (a *App) SyslogPort() int {
	p, _, on := sysCfg(a.Config().Syslog)
	if !on {
		return 0
	}
	return p
}

func (a *App) syslogClose() {
	a.sysMu.Lock()
	defer a.sysMu.Unlock()
	if a.sys != nil {
		a.sys.close()
	}
}

// Syslog – strona wpisów. since: tylko nowsze (odświeżanie na żywo), before: starsze od podanego
func (a *App) Syslog(q, host string, sev int, since, before int64) (*SysView, error) {
	a.sysMu.Lock()
	s := a.sys
	a.sysMu.Unlock()
	if s == nil {
		return nil, errors.New("serwer syslog działa tylko w wersji na serwerze")
	}
	_, _, on := sysCfg(a.Config().Syslog)
	v := &SysView{On: on, Port: s.port, Days: s.days, Addr: lanAddr(), List: []SysMsg{}, Hosts: []sysHost{}}
	m := sysMatch(q, host, sev)
	s.mu.Lock()
	if s.w != nil {
		_ = s.w.Flush()
	}
	v.Err, v.Drop, v.Full = s.err, s.drop, s.full
	for _, h := range s.hosts {
		v.Hosts = append(v.Hosts, *h)
	}
	if since > 0 {
		for i := len(s.ring) - 1; i >= 0 && s.ring[i].ID > since && len(v.List) < sysPage; i-- {
			if m(&s.ring[i]) {
				v.List = append(v.List, s.ring[i])
			}
		}
	}
	s.mu.Unlock()
	slices.SortFunc(v.Hosts, func(a, b sysHost) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	fs := sysFiles(s.dir)
	for _, f := range fs {
		v.Size += f.size
	}
	if since == 0 {
		v.List, v.More = sysRead(s.dir, fs, q, host, sev, before)
	}
	return v, nil
}

// lanAddr – adres Baldura w sieci domowej, do wpisania w urządzeniu
func lanAddr() string {
	if v := os.Getenv("BALDUR_LAN_IP"); v != "" {
		return v
	}
	as, _ := net.InterfaceAddrs()
	for _, x := range as {
		if n, ok := x.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			return n.IP.String()
		}
	}
	return ""
}

func sysMatch(q, host string, sev int) func(*SysMsg) bool {
	q = strings.ToLower(strings.TrimSpace(q))
	return func(m *SysMsg) bool {
		return m.Sev <= sev && (host == "" || m.Host == host) &&
			(q == "" || strings.Contains(strings.ToLower(m.Msg+"\n"+m.App+"\n"+m.Host+"\n"+m.Src+"\n"+m.Raw), q))
	}
}

type sysFile struct {
	name string
	size int64
}

var reSysFile = regexp.MustCompile(`^\d{4}-\d\d-\d\d\.jsonl$`)

// sysFiles – pliki dni, od najnowszego
func sysFiles(dir string) []sysFile {
	es, _ := os.ReadDir(dir)
	var r []sysFile
	for _, e := range es {
		if i, err := e.Info(); err == nil && reSysFile.MatchString(e.Name()) {
			r = append(r, sysFile{e.Name(), i.Size()})
		}
	}
	slices.SortFunc(r, func(a, b sysFile) int { return strings.Compare(b.name, a.name) })
	return r
}

// sysRead – ostatnie wpisy pasujące do filtra, od najnowszych; na jeden odczyt najwyżej kilka sekund
func sysRead(dir string, fs []sysFile, q, host string, sev int, before int64) ([]SysMsg, bool) {
	out, m, till := []SysMsg{}, sysMatch(q, host, sev), time.Now().Add(6*time.Second)
	// szybkie odsianie linii bez rozbierania JSON-a; znaki, które JSON zapisuje inaczej, sprawdza dopiero pełny filtr
	lq := []byte(strings.ToLower(strings.TrimSpace(q)))
	if bytes.ContainsAny(lq, "\"\\\u2028\u2029") {
		lq = nil
	}
	for _, f := range fs {
		if len(out) > sysPage {
			break
		}
		if time.Now().After(till) {
			return out, true
		}
		h, err := os.Open(filepath.Join(dir, f.name))
		if err != nil {
			continue
		}
		var day []SysMsg // bufor kołowy z końcówką dnia
		pos, need := 0, sysPage+1-len(out)
		sc := bufio.NewScanner(h)
		sc.Buffer(make([]byte, 64<<10), 256<<10)
		for sc.Scan() {
			b := sc.Bytes()
			if len(lq) > 0 && !bytes.Contains(bytes.ToLower(b), lq) {
				continue
			}
			var x SysMsg
			if json.Unmarshal(b, &x) != nil || before > 0 && x.ID >= before || !m(&x) {
				continue
			}
			if len(day) < need {
				day = append(day, x)
			} else {
				day[pos] = x
				pos = (pos + 1) % need
			}
		}
		h.Close()
		day = append(append([]SysMsg{}, day[pos:]...), day[:pos]...)
		slices.Reverse(day)
		out = append(out, day...)
	}
	if len(out) > sysPage {
		return out[:sysPage], true
	}
	return out, false
}

// ---- nasłuch

func (s *syslogd) listen() error {
	addr := fmt.Sprintf(":%d", s.port)
	u, err := net.ListenPacket("udp", addr)
	if err != nil {
		return fmt.Errorf("port %d jest zajęty albo niedostępny", s.port)
	}
	t, err := net.Listen("tcp", addr)
	if err != nil {
		u.Close()
		return fmt.Errorf("port %d jest zajęty albo niedostępny", s.port)
	}
	done := make(chan struct{})
	var once sync.Once
	s.stop = func() { once.Do(func() { close(done); u.Close(); t.Close() }) }
	go func() {
		b := make([]byte, 64<<10)
		for {
			n, from, err := u.ReadFrom(b)
			if err != nil {
				select {
				case <-done:
					return
				case <-time.After(50 * time.Millisecond):
					continue
				}
			}
			if ip, ok := homeAddr(from); ok {
				s.add(ip, b[:n])
			}
		}
	}()
	go func() {
		slots := make(chan struct{}, 32)
		for {
			c, err := t.Accept()
			if err != nil {
				select {
				case <-done:
					return
				case <-time.After(50 * time.Millisecond):
					continue
				}
			}
			ip, ok := homeAddr(c.RemoteAddr())
			select {
			case slots <- struct{}{}:
			default:
				ok = false
			}
			if !ok {
				c.Close()
				continue
			}
			go func() {
				defer func() { c.Close(); <-slots }()
				quit := make(chan struct{})
				defer close(quit)
				go func() {
					select {
					case <-done:
						c.Close()
					case <-quit:
					}
				}()
				s.tcp(c, ip)
			}()
		}
	}()
	go func() {
		k := time.NewTicker(2 * time.Second)
		defer k.Stop()
		for {
			select {
			case <-done:
				return
			case <-k.C:
				s.mu.Lock()
				if s.w != nil {
					_ = s.w.Flush()
				}
				s.mu.Unlock()
			}
		}
	}()
	return nil
}

// homeAddr – wpisy tylko z sieci prywatnych; z Internetu nikt nie dopisze niczego nawet przy otwartym porcie
func homeAddr(a net.Addr) (string, bool) {
	p, err := netip.ParseAddrPort(a.String())
	if err != nil {
		return "", false
	}
	ip := p.Addr().Unmap().WithZone("")
	cgn := netip.MustParsePrefix("100.64.0.0/10")
	return ip.String(), ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || cgn.Contains(ip)
}

// tcp – wpisy oddzielone końcem linii albo poprzedzone długością (RFC 6587)
func (s *syslogd) tcp(c net.Conn, ip string) {
	r := bufio.NewReaderSize(c, 64<<10)
	for {
		_ = c.SetReadDeadline(time.Now().Add(24 * time.Hour))
		b, err := r.Peek(1)
		if err != nil {
			return
		}
		if b[0] >= '1' && b[0] <= '9' {
			l, err := r.ReadString(' ')
			n, e2 := strconv.Atoi(strings.TrimSpace(l))
			if err != nil || e2 != nil || n > 64<<10 {
				return
			}
			m := make([]byte, n)
			if _, err := io.ReadFull(r, m); err != nil {
				return
			}
			s.add(ip, m)
			continue
		}
		l, err := r.ReadSlice('\n')
		if len(l) > 0 {
			s.add(ip, l)
		}
		if err != nil && !errors.Is(err, bufio.ErrBufferFull) {
			return
		}
	}
}

func (s *syslogd) close() {
	if s.stop != nil {
		s.stop()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shut()
}

func (s *syslogd) shut() {
	if s.f != nil {
		_ = s.w.Flush()
		s.f.Close()
		s.f, s.w = nil, nil
	}
}

func (s *syslogd) add(ip string, b []byte) {
	m, ok := parseSyslog(b)
	if !ok {
		return
	}
	m.Src = ip
	if m.Host == "" {
		m.Host = ip
	}
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if x := now.Unix(); x != s.sec {
		s.sec, s.inSec = x, 0
	}
	if s.inSec++; s.inSec > sysRate {
		s.drop++
		return
	}
	m.ID = max(s.last+1, now.UnixMicro())
	s.last = m.ID
	if s.ring = append(s.ring, m); len(s.ring) > 2*sysRing {
		s.ring = slices.Clone(s.ring[len(s.ring)-sysRing:])
	}
	h := s.hosts[m.Host]
	if h == nil {
		if len(s.hosts) >= 200 { // nazwy przychodzą z sieci, więc lista ma granicę
			h = &sysHost{}
		} else {
			h = &sysHost{Name: m.Host}
			s.hosts[m.Host] = h
		}
	}
	h.Src, h.Last = ip, m.ID
	h.N++
	s.write(&m, now)
}

func (s *syslogd) write(m *SysMsg, now time.Time) {
	if d := now.Format("2006-01-02"); d != s.day {
		s.shut()
		s.day, s.full = d, false
		_ = os.MkdirAll(s.dir, 0o700)
		s.prune(now)
		f, err := os.OpenFile(filepath.Join(s.dir, d+".jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			s.day, s.err = "", "nie da się zapisać wpisów na dysku"
			return
		}
		s.f, s.w, s.size, s.err = f, bufio.NewWriterSize(f, 32<<10), 0, ""
		if i, err := f.Stat(); err == nil {
			s.size = i.Size()
		}
	}
	if s.w == nil {
		return
	}
	if s.size > sysDay {
		s.full = true
		s.drop++
		return
	}
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if e.Encode(m) != nil {
		return
	}
	n, err := s.w.Write(b.Bytes())
	s.size += int64(n)
	if err != nil {
		s.shut()
		s.day, s.err = "", "nie da się zapisać wpisów na dysku"
	}
}

// prune – starsze niż ustawiona liczba dni i to, co nie mieści się w limicie (z miejscem na nowy dzień)
func (s *syslogd) prune(now time.Time) {
	old, sum := now.AddDate(0, 0, -s.days+1).Format("2006-01-02"), int64(0)
	for _, f := range sysFiles(s.dir) {
		if sum += f.size; f.name[:10] < old || sum > sysTotal-sysDay && f.name[:10] != now.Format("2006-01-02") {
			_ = os.Remove(filepath.Join(s.dir, f.name))
		}
	}
}

// ---- treść

var (
	rePri    = regexp.MustCompile(`^<(\d{1,3})>`)
	reBSD    = regexp.MustCompile(`^[A-Z][a-z]{2} [ \d]\d (?:\d{4} )?\d\d:\d\d:\d\d(?:\.\d+)? `)
	reISO    = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\S* `)
	re5424   = regexp.MustCompile(`^1 (\S+) (\S+) (\S+) (\S+) (\S+) `)
	reSysApp = regexp.MustCompile(`^([\w./@()-]{1,48})(?:\[\d+\])?: ?`)
	reSysDev = regexp.MustCompile(`^[0-9a-fA-F]{12},\S+: `) // access pointy UniFi: MAC i oprogramowanie
	reCefKey = regexp.MustCompile(` [A-Za-z][\w.]*=`)
)

func parseSyslog(b []byte) (SysMsg, bool) {
	if len(b) > sysLine {
		b = b[:sysLine]
	}
	s := strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return ' '
		}
		if r < 32 || r >= 0x7f && r < 0xa0 || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069 {
			return -1
		}
		return r
	}, strings.ToValidUTF8(string(b), "�")))
	m := SysMsg{Sev: 6}
	if x := rePri.FindStringSubmatch(s); x != nil {
		n, _ := strconv.Atoi(x[1])
		m.Sev, s = n&7, s[len(x[0]):]
	}
	nil5 := func(v string) string {
		if v == "-" {
			return ""
		}
		return v
	}
	if x := re5424.FindStringSubmatch(s); x != nil {
		m.Host, m.App, s = nil5(x[2]), nil5(x[3]), s[len(x[0]):]
		s = strings.TrimPrefix(skipSD(s), "\ufeff")
	} else {
		if x := reBSD.FindString(s); x != "" {
			s = s[len(x):]
		} else if x := reISO.FindString(s); x != "" {
			s = s[len(x):]
		} else if m.Sev == 6 && !strings.Contains(s, "CEF:") { // sam tekst, bez nagłówka
			m.Msg = s
			return m, s != ""
		}
		if h, cef, ok := strings.Cut(s, "CEF:"); ok && len(h) < 80 {
			m.Host, s = strings.TrimSpace(h), "CEF:"+cef
		} else if h, rest, ok := strings.Cut(s, " "); ok && !strings.HasSuffix(h, ":") && !strings.HasPrefix(h, "[") {
			m.Host, s = h, strings.TrimLeft(rest, " ")
		}
		s = strings.TrimPrefix(s, reSysDev.FindString(s))
		if x := reSysApp.FindStringSubmatch(s); x != nil && !strings.HasPrefix(s, "CEF:") {
			m.App, s = x[1], s[len(x[0]):]
		}
	}
	m.Msg = s
	if strings.HasPrefix(s, "CEF:") {
		parseCEF(&m, s)
	}
	if len(m.Host) > 80 {
		m.Host = strings.ToValidUTF8(m.Host[:80], "")
	}
	return m, m.Msg != ""
}

// skipSD – pomija dane strukturalne RFC 5424: „-” albo [a b="c"][…]
func skipSD(s string) string {
	if strings.HasPrefix(s, "-") {
		return strings.TrimPrefix(s[1:], " ")
	}
	for strings.HasPrefix(s, "[") {
		q, i := false, 1
		for ; i < len(s); i++ {
			if s[i] == '\\' && q {
				i++
			} else if s[i] == '"' {
				q = !q
			} else if s[i] == ']' && !q {
				break
			}
		}
		if i >= len(s) {
			return s
		}
		s = s[i+1:]
	}
	return strings.TrimPrefix(s, " ")
}

// parseCEF – CEF:0|producent|produkt|wersja|numer|nazwa|waga|klucz=wartość …
func parseCEF(m *SysMsg, s string) {
	var f []string
	i := 0
	for j := 0; j < len(s) && len(f) < 7; j++ {
		if s[j] == '\\' {
			j++
		} else if s[j] == '|' {
			f = append(f, strings.NewReplacer(`\|`, "|", `\\`, `\`).Replace(s[i:j]))
			i = j + 1
		}
	}
	if len(f) < 7 {
		return
	}
	ext := " " + s[i:]
	get := func(k string) string {
		_, v, ok := strings.Cut(ext, " "+k+"=")
		if !ok {
			return ""
		}
		if k != "msg" { // msg stoi na końcu i może mieć w środku znak „=”
			if x := reCefKey.FindStringIndex(v); x != nil {
				v = v[:x[0]]
			}
		}
		v = strings.TrimSpace(strings.NewReplacer(`\=`, "=", `\n`, " ", `\"`, `"`, `\\`, `\`).Replace(v))
		if len(v) > 1 && v[0] == '"' && v[len(v)-1] == '"' && strings.Count(v, `"`) == 2 { // UniFi OS bierze treść w cudzysłów
			v = v[1 : len(v)-1]
		}
		return v
	}
	m.Raw, m.Msg, m.App = s, f[5], f[2]
	if v := get("msg"); v != "" {
		m.Msg = v
	}
	if v := get("UNIFIcategory"); v != "" {
		m.App = v
	}
	if v := get("UNIFIhost"); v != "" {
		m.Host = v
	}
	m.Sev = 6
	if n, err := strconv.Atoi(f[6]); err == nil {
		switch {
		case n >= 9:
			m.Sev = 2
		case n >= 7:
			m.Sev = 3
		case n >= 4:
			m.Sev = 4
		}
	}
}
