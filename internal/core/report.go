package core

import (
	"bufio"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// Raport błędu: wersje, błędy interfejsu, dziennik serwera i (na życzenie) log zadania – z ukrytymi danymi.
// Baldur niczego sam nie wysyła: tekst wraca do przeglądarki, użytkownik go czyta, poprawia i zgłasza sam.

// ServerLog – ostatnie linie dziennika serwera (podpięte pod log.SetOutput)
var ServerLog = &ringLog{max: 80}

type ringLog struct {
	mu    sync.Mutex
	lines []string
	max   int
}

func (r *ringLog) Write(b []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		r.lines = append(r.lines, l)
	}
	if n := len(r.lines) - r.max; n > 0 {
		r.lines = append([]string(nil), r.lines[n:]...)
	}
	return len(b), nil
}

func (r *ringLog) Lines() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.lines...)
}

// ReportReq – co dokłada przeglądarka
type ReportReq struct {
	Browser string   `json:"browser"`
	Screen  string   `json:"screen"`
	Errors  []string `json:"errors"`
	Log     bool     `json:"log"` // dołącz log ostatniego zadania
}

const reportLogMax = 40 * 1024

func (a *App) Report(q ReportReq) string {
	a.mu.Lock()
	m := newMasker(a.maskInputLocked())
	var b strings.Builder
	line := func(k, v string) {
		if v != "" {
			fmt.Fprintf(&b, "- %s: %s\n", k, v)
		}
	}
	b.WriteString("### Środowisko\n")
	line("Baldur", fmt.Sprintf("%s (%s, %s/%s)", Version, a.Mode, runtime.GOOS, runtime.GOARCH))
	line("system Baldura", osRelease())
	line("przeglądarka", q.Browser)
	line("ekran", q.Screen)
	sys := map[string]int{}
	for _, x := range a.last {
		s := x.Product
		if s == "" {
			s = x.Os
		}
		if s != "" {
			if !strings.HasPrefix(s, x.Kind) {
				s = x.Kind + " " + s
			}
			sys[s]++
		}
	}
	var ks []string
	for k, n := range sys {
		ks = append(ks, fmt.Sprintf("%s ×%d", k, n))
	}
	sort.Strings(ks)
	line("maszyny", strings.Join(ks, ", "))
	logName := ""
	if j := a.job; j != nil {
		state := "trwa"
		if !j.Running {
			state = "udane"
			if !j.Ok {
				state = "nieudane"
			}
		}
		fmt.Fprintf(&b, "\n### Ostatnie zadanie\n- %s: %s\n", j.Kind, state)
		line("wynik", j.Result)
		for _, x := range j.Queue {
			if x.State == "err" {
				line(x.Kind+" "+x.Name, x.Note)
			}
		}
		if i := strings.LastIndexAny(j.LogFile, `/\`); i >= 0 {
			logName = j.LogFile[i+1:]
		}
	}
	a.mu.Unlock()

	block := func(title string, ls []string) {
		fmt.Fprintf(&b, "\n### %s\n", title)
		if len(ls) == 0 {
			b.WriteString("brak\n")
			return
		}
		b.WriteString("```\n" + strings.ReplaceAll(strings.Join(ls, "\n"), "```", "'''") + "\n```\n")
	}
	if len(q.Errors) > 50 {
		q.Errors = q.Errors[len(q.Errors)-50:]
	}
	block("Błędy interfejsu", q.Errors)
	block("Dziennik serwera", ServerLog.Lines())
	if q.Log && logName != "" {
		if t, err := a.ReadLog(logName); err == nil {
			t = strings.TrimSpace(strings.ReplaceAll(t, "\r", ""))
			if len(t) > reportLogMax {
				t = t[len(t)-reportLogMax:]
				if i := strings.IndexByte(t, '\n'); i >= 0 {
					t = "(początek pominięty)" + t[i:]
				}
			}
			block("Log zadania", strings.Split(t, "\n"))
		}
	}
	return m.mask(b.String())
}

func osRelease() string {
	f, err := os.Open("/etc/os-release")
	if err != nil {
		return ""
	}
	defer f.Close()
	for sc := bufio.NewScanner(f); sc.Scan(); {
		if v, ok := strings.CutPrefix(sc.Text(), "PRETTY_NAME="); ok {
			return strings.Trim(v, `"`)
		}
	}
	return ""
}

// ---------------------------------------------------------------- ukrywanie danych

type maskInput struct{ secrets, hosts, users []string }

func (a *App) maskInputLocked() maskInput {
	c := a.cfg
	in := maskInput{secrets: []string{c.PveToken, c.NtfyToken, c.PushToken, c.PushUser, c.NotifyHA, c.NotifyNtfy, c.CtKeys}}
	if _, s, ok := strings.Cut(c.PveToken, "="); ok {
		in.secrets = append(in.secrets, s)
	}
	for _, t := range c.Targets() {
		u, h, ok := strings.Cut(t, "@")
		if !ok {
			u, h = "", t
		}
		in.users = append(in.users, u)
		in.hosts = append(in.hosts, stripPort(h))
	}
	for _, s := range []string{c.PveAPI, c.PublicURL, c.NotifyHA, c.NotifyNtfy} {
		if u, err := url.Parse(s); err == nil && u.Hostname() != "" {
			in.hosts = append(in.hosts, u.Hostname())
		}
	}
	in.hosts = append(in.hosts, c.PveNode, selfHost())
	for _, m := range a.last {
		in.hosts = append(in.hosts, m.Name, m.Hostname)
	}
	for _, v := range a.vms {
		in.hosts = append(in.hosts, v.Name)
	}
	for _, t := range c.Targets() {
		if s := a.status[t]; s != nil {
			in.hosts = append(in.hosts, s.Kv["hostname"], s.Kv["host"])
		}
	}
	if a.mon != nil {
		for _, x := range a.mon.state.Items {
			in.hosts = append(in.hosts, x.Name)
		}
	}
	for _, h := range a.hist {
		in.hosts = append(in.hosts, h.Name)
	}
	return in
}

func stripPort(h string) string {
	if i := strings.LastIndexByte(h, ':'); i > 0 && strings.Count(h, ":") == 1 {
		return h[:i]
	}
	return strings.Trim(h, "[]")
}

// słowa, które nikogo nie wskazują, a ich podmiana popsułaby raport („docker”, „pbs”, „debian”…)
var maskCommon = wordSet("pve pbs root localhost debian ubuntu baldur proxmox server serwer host node docker media web dns proxy backup nas vpn git test tools panel lxc self local system apt sudo user admin")

// domeny publiczne, które w logach są potrzebne (repozytoria, rejestry)
var maskPublic = strings.Fields("debian.org ubuntu.com proxmox.com github.com githubusercontent.com ghcr.io docker.com docker.io ookla.com speedtest.net packagecloud.io cloudflare.com hetzner.com hetzner.de open-meteo.com ntfy.sh pushover.net jellyfin.org nodesource.com kernel.org launchpad.net archive.org example.com")

func wordSet(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

type masker struct {
	secrets []string
	names   *regexp.Regexp    // wszystkie znane nazwy naraz, najdłuższe pierwsze
	known   map[string]string // nazwa (małe litery) → znacznik
	seen    map[string]string // reszta: ip, mac, domeny
	count   map[string]int
}

func newMasker(in maskInput) *masker {
	m := &masker{known: map[string]string{}, seen: map[string]string{}, count: map[string]int{}}
	for _, s := range in.secrets {
		for _, l := range strings.Split(s, "\n") {
			if l = strings.TrimSpace(l); len(l) >= 6 {
				m.secrets = append(m.secrets, l)
			}
		}
	}
	sort.Slice(m.secrets, func(i, k int) bool { return len(m.secrets[i]) > len(m.secrets[k]) })
	add := func(kind, n, tag string) string {
		n = strings.ToLower(strings.TrimSpace(n))
		if len(n) < 3 || maskCommon[n] {
			return tag
		}
		if t := m.known[n]; t != "" {
			return t
		}
		if tag == "" {
			m.count[kind]++
			tag = fmt.Sprintf("%s-%d", kind, m.count[kind])
		}
		m.known[n] = tag
		return tag
	}
	for _, h := range in.hosts {
		if _, err := netip.ParseAddr(h); err == nil || isPublic(h) {
			continue
		}
		short, _, fq := strings.Cut(h, ".")
		tag := add("host", short, "") // krótka i pełna nazwa to ta sama maszyna
		if fq {
			add("host", h, tag)
		}
	}
	for _, u := range in.users {
		add("user", u, "")
	}
	var ns []string
	for n := range m.known {
		ns = append(ns, n)
	}
	sort.Slice(ns, func(i, k int) bool { return len(ns[i]) > len(ns[k]) || len(ns[i]) == len(ns[k]) && ns[i] < ns[k] })
	if len(ns) > 0 {
		for i := range ns {
			ns[i] = regexp.QuoteMeta(ns[i])
		}
		m.names = regexp.MustCompile(`(?i)(^|[^\pL\pN])(` + strings.Join(ns, "|") + `)($|[^\pL\pN])`)
	}
	return m
}

func (m *masker) tag(kind, v string) string {
	k := kind + "|" + strings.ToLower(v)
	if t := m.seen[k]; t != "" {
		return t
	}
	m.count[kind]++
	m.seen[k] = fmt.Sprintf("%s-%d", kind, m.count[kind])
	return m.seen[k]
}

func isPublic(d string) bool {
	d = strings.ToLower(d)
	for _, p := range maskPublic {
		if d == p || strings.HasSuffix(d, "."+p) {
			return true
		}
	}
	return false
}

const hidden = "[ukryte]"

var (
	reMaskPEM   = regexp.MustCompile(`(?s)-----BEGIN [^-]*PRIVATE KEY-----.*?(-----END [^-]*PRIVATE KEY-----|$)`)
	reMaskSSH   = regexp.MustCompile(`\b(ssh-(?:ed25519|rsa|dss)|ecdsa-sha2-\S+) [A-Za-z0-9+/=]{20,}( \S+@\S+)?`)
	reMaskToken = regexp.MustCompile(`(?i)([\w.-]+@(?:pve|pam|pbs)![\w.-]+)[=:][\w-]+|\bBearer\s+\S+|\btk_\w+`)
	reMaskPass  = regexp.MustCompile(`(?i)\b(password|passwd|haslo|hasło|token|secret|sekret|api[_-]?key)(["']?\s*[=:]\s*)("[^"]*"|'[^']*'|[^\s,;]+)`)
	reMaskURL   = regexp.MustCompile(`(https?://)[^/\s:@]+:[^/\s@]+@`)
	reMaskFP    = regexp.MustCompile(`\bSHA256:[A-Za-z0-9+/=]{20,}|\b(?:[0-9A-Fa-f]{2}:){15,}[0-9A-Fa-f]{2}\b`)
	reMaskMail  = regexp.MustCompile(`[\w.+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+`)
	reMaskHome  = regexp.MustCompile(`(/home/|\\Users\\)([^/\\\s:"']+)`)
	reMaskMAC   = regexp.MustCompile(`\b(?:[0-9A-Fa-f]{2}[:-]){5}[0-9A-Fa-f]{2}\b`)
	reMaskIP4   = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`)
	reMaskIP6   = regexp.MustCompile(`(^|[^\w:.])([0-9A-Fa-f]{0,4}(?::[0-9A-Fa-f]{0,4}){2,7})`)
	reMaskDom   = regexp.MustCompile(`(?i)\b(?:[a-z0-9_](?:[a-z0-9_-]*[a-z0-9])?\.)+(?:com|net|org|eu|pl|de|es|fr|it|nl|uk|us|ch|at|cz|sk|se|no|dk|fi|io|dev|app|me|info|biz|cloud|online|xyz|ovh|tv|cc|co|home|lan|local|internal|intranet|arpa)\b`)
)

func (m *masker) mask(s string) string {
	s = reMaskPEM.ReplaceAllString(s, hidden)
	for _, x := range m.secrets {
		s = strings.ReplaceAll(s, x, hidden)
	}
	s = reMaskSSH.ReplaceAllString(s, "$1 "+hidden)
	s = reMaskToken.ReplaceAllString(s, hidden)
	s = reMaskPass.ReplaceAllString(s, "${1}${2}"+hidden)
	s = reMaskURL.ReplaceAllString(s, "${1}"+hidden+"@")
	s = reMaskFP.ReplaceAllString(s, hidden)
	s = reMaskHome.ReplaceAllStringFunc(s, func(x string) string {
		g := reMaskHome.FindStringSubmatch(x)
		if t := m.known[strings.ToLower(g[2])]; t != "" {
			return g[1] + t
		}
		return g[1] + m.tag("user", g[2])
	})
	if m.names != nil {
		// dwa przebiegi: sąsiednie nazwy dzielą separator („a b”), a pierwszy przebieg go zjada
		for i := 0; i < 2; i++ {
			s = m.names.ReplaceAllStringFunc(s, func(x string) string {
				g := m.names.FindStringSubmatch(x)
				return g[1] + m.known[strings.ToLower(g[2])] + g[3]
			})
		}
	}
	s = reMaskMail.ReplaceAllStringFunc(s, func(x string) string { return m.tag("mail", x) })
	s = reMaskMAC.ReplaceAllStringFunc(s, func(x string) string { return m.tag("mac", x) })
	ip := func(x string) string {
		a, err := netip.ParseAddr(x)
		if err != nil || a.IsLoopback() || a.IsUnspecified() {
			return x
		}
		return m.tag("ip", x)
	}
	s = reMaskIP6.ReplaceAllStringFunc(s, func(x string) string {
		g := reMaskIP6.FindStringSubmatch(x)
		return g[1] + ip(g[2])
	})
	s = reMaskIP4.ReplaceAllStringFunc(s, ip)
	return reMaskDom.ReplaceAllStringFunc(s, func(x string) string {
		if isPublic(x) {
			return x
		}
		return m.tag("domena", x)
	})
}
