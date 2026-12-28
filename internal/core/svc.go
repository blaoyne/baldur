package core

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/blaoyne/baldur/internal/config"
)

// Adresy usług (Ustawienia → Adresy usług): Baldur otwiera je przed aktualizacją maszyny i po niej, żeby zauważyć,
// że coś przestało działać, a przy okazji pilnuje końca ważności certyfikatów.

// CertWarnDays – od ilu dni przed końcem certyfikatu ostrzegać
const CertWarnDays = 21

// svcWait, svcStep – jak długo po aktualizacji czekać, aż usługa wstanie, i co ile sprawdzać (zmieniane w testach)
var svcWait, svcStep = 90 * time.Second, 5 * time.Second

// Svc – jeden adres i ostatni wynik
type Svc struct {
	URL     string `json:"url"`
	Name    string `json:"name"`              // sam host, do pokazania
	Dest    string `json:"dest"`              // to, co wpisano jako cel (maszyna, IP albo adres z reverse proxy)
	Machine string `json:"machine,omitempty"` // dopasowana maszyna („” = tylko podgląd)
	Key     string `json:"key,omitempty"`
	Port    int    `json:"port,omitempty"` // z celu: po nim adres trafia do kontenera albo usługi na maszynie
	OK      bool   `json:"ok"`
	Code    int    `json:"code,omitempty"`
	Ms      int64  `json:"ms,omitempty"`
	Err     string `json:"err,omitempty"`
	CertEnd int64  `json:"certEnd,omitempty"`
	CertCN  string `json:"certCN,omitempty"`
	CertFP  string `json:"certFP,omitempty"`
	At      int64  `json:"at,omitempty"`
}

// Cert – certyfikat używany przez jeden lub więcej adresów
type Cert struct {
	Name string `json:"name"`
	End  int64  `json:"end"`
	Days int    `json:"days"` // ile pełnych dni zostało (ujemne = wygasł)
	N    int    `json:"n"`
}

type svcBox struct {
	res  map[string]*Svc // URL → ostatni wynik
	at   int64
	busy bool
}

// FakeProbe – udawane odpowiedzi (tryb pokazowy)
var FakeProbe func(url string) Svc

// ParseServices – po jednym adresie w linii: „adres [maszyna albo cel z reverse proxy]”; # zaczyna komentarz.
func ParseServices(s string) ([]Svc, error) {
	var out []Svc
	seen := map[string]bool{}
	for i, l := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		if k := strings.Index(l, "#"); k >= 0 {
			l = l[:k]
		}
		f := strings.Fields(strings.NewReplacer("→", " ", "\t", " ").Replace(l))
		if len(f) == 0 {
			continue
		}
		a := f[0]
		if !strings.Contains(a, "://") {
			a = "https://" + a
		}
		u, err := url.Parse(a)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || len(f) > 2 {
			return nil, fmt.Errorf("adresy usług, linia %d: ma być adres i ewentualnie maszyna, np. app.example.com media", i+1)
		}
		if seen[a] {
			continue
		}
		seen[a] = true
		v := Svc{URL: a, Name: strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(a, "https://"), "http://"), "/")}
		if len(f) == 2 {
			v.Dest = f[1]
		}
		out = append(out, v)
	}
	if len(out) > 200 {
		return nil, errors.New("adresy usług: najwyżej 200")
	}
	return out, nil
}

// destHost – „http://media.example.com:8096” → „media.example.com”
func destHost(d string) string {
	if i := strings.Index(d, "://"); i >= 0 {
		d = d[i+3:]
	}
	d, _, _ = strings.Cut(d, "/")
	if h, _, err := net.SplitHostPort(d); err == nil {
		d = h
	}
	return strings.ToLower(strings.Trim(d, "[]"))
}

func ownIPs() map[string]bool {
	m := map[string]bool{}
	as, _ := net.InterfaceAddrs()
	for _, x := range as {
		if n, ok := x.(*net.IPNet); ok && !n.IP.IsLoopback() {
			m[n.IP.String()] = true
		}
	}
	return m
}

// servicesLocked – adresy z ustawień z dopasowanymi maszynami i ostatnimi wynikami
func (a *App) servicesLocked() []Svc {
	list, err := ParseServices(a.cfg.Services)
	if err != nil || len(list) == 0 {
		return nil
	}
	byName := map[string]*Machine{}
	for _, m := range a.last {
		for _, n := range []string{m.Name, m.Hostname, "ct" + m.ID, m.ID, destHost(m.Target[strings.LastIndex(m.Target, "@")+1:])} {
			if n == "" || n == "ct" || m.Kind == "CT" && strings.Contains(n, ".") { // adres SSH kontenera to adres hosta PVE
				continue
			}
			if n = strings.ToLower(n); byName[n] == nil {
				byName[n] = m
			}
		}
	}
	var own map[string]bool
	for i := range list {
		s := &list[i]
		s.Port = destPort(s.Dest)
		if d := destHost(s.Dest); d != "" {
			m := byName[d]
			if m == nil && net.ParseIP(d) != nil {
				if own == nil {
					own = ownIPs()
				}
				if own[d] {
					m = byName[strings.ToLower(selfHost())]
				}
			} else if m == nil {
				short, _, _ := strings.Cut(d, ".")
				m = byName[short]
			}
			if m != nil {
				s.Machine, s.Key = m.Name, m.Key
			}
		}
		if r := a.svc.res[s.URL]; r != nil {
			s.OK, s.Code, s.Ms, s.Err, s.CertEnd, s.CertCN, s.CertFP, s.At = r.OK, r.Code, r.Ms, r.Err, r.CertEnd, r.CertCN, r.CertFP, r.At
		}
	}
	return list
}

func certsOf(list []Svc, now time.Time) []Cert {
	by := map[string]*Cert{}
	for _, s := range list {
		if s.CertFP == "" {
			continue
		}
		c := by[s.CertFP]
		if c == nil {
			d := time.Unix(s.CertEnd, 0).Sub(now)
			c = &Cert{Name: s.CertCN, End: s.CertEnd, Days: int(d.Hours() / 24)}
			if d < 0 {
				c.Days = -1
			}
			by[s.CertFP] = c
		}
		c.N++
	}
	out := []Cert{}
	for _, c := range by {
		out = append(out, *c)
	}
	sort.Slice(out, func(i, k int) bool {
		if out[i].End != out[k].End {
			return out[i].End < out[k].End
		}
		return out[i].Name < out[k].Name
	})
	return out
}

func (a *App) svcStateLocked() map[string]any {
	l := a.servicesLocked()
	if l == nil {
		l = []Svc{}
	}
	return map[string]any{"list": l, "certs": certsOf(l, time.Now()), "at": a.svc.at, "busy": a.svc.busy, "warnDays": CertWarnDays}
}

// probe – jedno zapytanie. Działa = odpowiedź z kodem poniżej 500 (przekierowanie, logowanie i 404 też: serwer żyje; 502–504 daje proxy, gdy usługi nie ma).
func probe(ctx context.Context, u string) Svc {
	if FakeProbe != nil {
		return FakeProbe(u)
	}
	s := Svc{URL: u, At: time.Now().Unix()}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	tr := &http.Transport{
		DialContext:       (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
		DisableKeepAlives: true,
		// certyfikat oceniamy osobno (data końca); pytanie „czy usługa żyje” ma działać także przy wygasłym albo własnym
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // nic tajnego nie wysyłamy
	}
	defer tr.CloseIdleConnections()
	c := &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	rq, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		s.Err = err.Error()
		return s
	}
	rq.Header.Set("User-Agent", "Baldur/"+Version)
	t0 := time.Now()
	rs, err := c.Do(rq)
	if err != nil {
		s.Err = probeErr(err)
		return s
	}
	rs.Body.Close()
	s.Ms, s.Code = max(1, time.Since(t0).Milliseconds()), rs.StatusCode
	if s.OK = rs.StatusCode < 500; !s.OK {
		s.Err = fmt.Sprintf("odpowiedź %d", rs.StatusCode)
	}
	if rs.TLS != nil && len(rs.TLS.PeerCertificates) > 0 {
		x := rs.TLS.PeerCertificates[0]
		fp := sha256.Sum256(x.Raw)
		s.CertEnd, s.CertFP, s.CertCN = x.NotAfter.Unix(), hex.EncodeToString(fp[:8]), x.Subject.CommonName
		if s.CertCN == "" && len(x.DNSNames) > 0 {
			s.CertCN = x.DNSNames[0]
		}
	}
	return s
}

func probeErr(err error) string {
	var de *net.DNSError
	var te interface{ Timeout() bool }
	switch {
	case errors.As(err, &de) && !de.IsTimeout:
		return "nieznana nazwa hosta"
	case errors.As(err, &te) && te.Timeout():
		return "brak odpowiedzi"
	case strings.Contains(err.Error(), "connection refused"):
		return "odmowa połączenia"
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	return err.Error()
}

// probeAll – sprawdza adresy (po 8 naraz), zapamiętuje wyniki i zwraca te, które odpowiadają
func (a *App) probeAll(urls []string) map[string]bool {
	ok := map[string]bool{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	res := map[string]*Svc{}
	for _, u := range urls {
		wg.Add(1)
		go func(u string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			s := probe(a.ctx, u)
			mu.Lock()
			ok[u], res[u] = s.OK, &s
			mu.Unlock()
		}(u)
	}
	wg.Wait()
	if a.ctx.Err() != nil {
		return ok
	}
	a.mu.Lock()
	if a.svc.res == nil {
		a.svc.res = map[string]*Svc{}
	}
	for u, s := range res {
		if o := a.svc.res[u]; o != nil && s.CertFP == "" { // bez odpowiedzi – data certyfikatu z poprzedniego razu
			s.CertEnd, s.CertFP, s.CertCN = o.CertEnd, o.CertFP, o.CertCN
		}
		a.svc.res[u] = s
	}
	a.saveSvcLocked()
	a.mu.Unlock()
	a.changed()
	return ok
}

// CheckServices – wszystkie adresy naraz (przycisk, codzienne sprawdzenie)
func (a *App) CheckServices() {
	a.mu.Lock()
	l := a.servicesLocked()
	if len(l) == 0 || a.svc.busy {
		a.mu.Unlock()
		return
	}
	a.svc.busy = true
	a.mu.Unlock()
	a.changed()
	var us []string
	for _, s := range l {
		us = append(us, s.URL)
	}
	a.probeAll(us)
	a.mu.Lock()
	a.svc.busy, a.svc.at = false, time.Now().Unix()
	a.saveSvcLocked()
	a.mu.Unlock()
	a.changed()
}

// svcOf – adresy zależne od maszyny: jej własne, a dla maszyny z reverse proxy i hosta PVE – wszystkie
func (a *App) svcOf(m *Machine) []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	all := m.Kind == "PVE" || a.cfg.ProxyOn != "" && a.cfg.ProxyOn == m.Name
	var out []string
	for _, s := range a.servicesLocked() {
		if all || s.Key == m.Key {
			out = append(out, s.URL)
		}
	}
	return out
}

func (a *App) svcNames(us []string) string {
	var n []string
	for _, u := range us {
		n = append(n, strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://"), "/"))
	}
	return strings.Join(n, ", ")
}

// svcBefore – co odpowiadało przed aktualizacją tej maszyny
func (a *App) svcBefore(j *Job, m *Machine) []string {
	us := a.svcOf(m)
	if len(us) == 0 {
		return nil
	}
	ok := a.probeAll(us)
	var pre, down []string
	for _, u := range us {
		if ok[u] {
			pre = append(pre, u)
		} else {
			down = append(down, u)
		}
	}
	a.jobLine(j, fmt.Sprintf("   %s: adresy przed aktualizacją – odpowiada %d z %d", m.Name, len(pre), len(us)))
	if len(down) > 0 {
		a.jobLine(j, "   nie odpowiadały już przed aktualizacją: "+a.svcNames(down))
	}
	return pre
}

// svcAfter – czeka, aż wrócą adresy, które działały przed aktualizacją; zwraca te, które nie wróciły
func (a *App) svcAfter(j *Job, m *Machine, pre []string) []string {
	if len(pre) == 0 {
		return nil
	}
	a.mu.Lock()
	q := j.item(m.Key)
	state, note := "", ""
	if q != nil {
		state, note = q.State, q.Note
		q.State, q.Note = "run", "sprawdzam adresy"
	}
	a.mu.Unlock()
	a.changed()
	left, end := pre, time.Now().Add(svcWait)
	for {
		ok := a.probeAll(left)
		var bad []string
		for _, u := range left {
			if !ok[u] {
				bad = append(bad, u)
			}
		}
		if left = bad; len(left) == 0 || time.Now().After(end) {
			break
		}
		select {
		case <-a.ctx.Done():
			return nil
		case <-time.After(svcStep):
		}
	}
	a.mu.Lock()
	if q != nil {
		q.State, q.Note = state, note
	}
	a.mu.Unlock()
	if len(left) == 0 {
		a.jobLine(j, fmt.Sprintf("   %s: adresy po aktualizacji – odpowiadają wszystkie (%d) ✓", m.Name, len(pre)))
	} else {
		a.jobLine(j, "   ✗ nie odpowiadają po aktualizacji: "+a.svcNames(left))
	}
	return left
}

// CertNotice – linie o kończących się certyfikatach i czy przypomnieć dziś (co tydzień, a od 3 dni codziennie)
func (a *App) CertNotice() (lines []string, due bool) {
	a.mu.Lock()
	cs := certsOf(a.servicesLocked(), time.Now())
	a.mu.Unlock()
	for _, c := range cs {
		switch {
		case c.Days < 0:
			lines = append(lines, fmt.Sprintf("certyfikat %s wygasł · adresów: %d", c.Name, c.N))
			due = true
		case c.Days <= CertWarnDays:
			lines = append(lines, fmt.Sprintf("certyfikat %s – zostało dni: %d · adresów: %d", c.Name, c.Days, c.N))
			due = due || c.Days <= 3 || c.Days%7 == 0
		}
	}
	return lines, due
}

func svcFile() string { return filepath.Join(config.Dir(), "adresy.json") }

type svcSave struct {
	At  int64           `json:"at"`
	Res map[string]*Svc `json:"res"`
}

func (a *App) saveSvcLocked() {
	keep := map[string]*Svc{}
	for _, s := range a.servicesLocked() {
		if r := a.svc.res[s.URL]; r != nil {
			keep[s.URL] = r
		}
	}
	a.svc.res = keep
	b, _ := json.Marshal(svcSave{a.svc.at, keep})
	_ = os.WriteFile(svcFile(), b, 0o600)
}

func (a *App) loadSvc() {
	b, err := os.ReadFile(svcFile())
	var s svcSave
	if err == nil && json.Unmarshal(b, &s) == nil {
		a.svc.res, a.svc.at = s.Res, s.At
	}
}
