package core

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseServices(t *testing.T) {
	l, err := ParseServices("films.example.com  http://media.example.com:8096\n# komentarz\n\nhttp://nas1/x nas1 # opis\nfilms.example.com\n")
	if err != nil || len(l) != 2 || l[0].URL != "https://films.example.com" || l[1].URL != "http://nas1/x" || l[1].Dest != "nas1" {
		t.Fatalf("%+v %v", l, err)
	}
	for _, x := range []string{"a b c", "ftp://x y", "https://u:p@x y"} {
		if _, err := ParseServices(x); err == nil {
			t.Errorf("%q powinno być błędem", x)
		}
	}
	if d := destHost("https://media.example.com:9443/a"); d != "media.example.com" {
		t.Error(d)
	}
}

func TestProbe(t *testing.T) {
	code := 200
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }))
	defer s.Close()
	for _, c := range []struct {
		code int
		ok   bool
	}{{200, true}, {302, true}, {401, true}, {404, true}, {502, false}} {
		code = c.code
		if r := probe(context.Background(), s.URL); r.OK != c.ok || r.Code != c.code || r.CertEnd == 0 || r.CertFP == "" {
			t.Errorf("%d: %+v", c.code, r)
		}
	}
	s.Close()
	if r := probe(context.Background(), s.URL); r.OK || r.Err != "odmowa połączenia" {
		t.Errorf("%+v", r)
	}
}

func svcTest(t *testing.T, a *App, f func(u string) bool) {
	t.Helper()
	w, st := svcWait, svcStep
	svcWait, svcStep = 300*time.Millisecond, 50*time.Millisecond
	FakeProbe = func(u string) Svc { return Svc{URL: u, OK: f(u)} }
	t.Cleanup(func() { svcWait, svcStep, FakeProbe = w, st, nil })
}

func TestServicesAfterUpgrade(t *testing.T) {
	a, _ := newTestApp(t)
	a.cfg.Services = "films.example.com http://media.example.com:8096\nold.example.com media\nslow.example.com media\nother.example.com tools\nhome.example.com homeassistant"
	var done atomic.Bool
	var slow atomic.Int32
	svcTest(t, a, func(u string) bool {
		switch {
		case strings.Contains(u, "old."): // nie działał już wcześniej
			return false
		case strings.Contains(u, "films.") && done.Load():
			return false
		case strings.Contains(u, "slow.") && done.Load(): // wstaje po chwili
			return slow.Add(1) > 3
		}
		return true
	})
	if err := a.Check(); err != nil {
		t.Fatal(err)
	}
	waitJob(t, a)
	a.mu.Lock()
	l := a.servicesLocked()
	a.mu.Unlock()
	if l[0].Machine != "media" || l[3].Machine != "tools" || l[4].Machine != "" || !l[0].OK || l[1].OK {
		t.Fatalf("dopasowanie: %+v", l)
	}
	ct := MachineKey("CT", "root@pve", "101")
	pve := MachineKey("PVE", "root@pve", "")
	var m, p *Machine
	for _, x := range a.last {
		switch x.Key {
		case ct:
			m = x
		case pve:
			p = x
		}
	}
	if n := len(a.svcOf(m)); n != 3 {
		t.Fatalf("adresy maszyny: %d", n)
	}
	if n := len(a.svcOf(p)); n != 5 {
		t.Fatalf("po hoście PVE wszystkie: %d", n)
	}
	a.cfg.ProxyOn = "media"
	if n := len(a.svcOf(m)); n != 5 {
		t.Fatalf("po proxy wszystkie: %d", n)
	}
	a.cfg.ProxyOn = ""
	if err := a.Upgrade([]string{ct}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100; i++ { // stan „przed” zebrany → usługa pada
		a.mu.Lock()
		n := len(a.job.Queue[0].Pre)
		a.mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	done.Store(true)
	j := waitJob(t, a)
	if b := strings.Join(j.Broken(), " "); b != "https://films.example.com" || j.Ok || !strings.Contains(j.Result, "nie odpowiadają po aktualizacji: films.example.com") {
		t.Fatalf("%q ok=%v %s\n%s", b, j.Ok, j.Result, strings.Join(j.Lines, "\n"))
	}
	if j.Queue[0].State != "ok" {
		t.Fatalf("sama aktualizacja się udała: %+v", j.Queue[0])
	}
}

func TestCertNotice(t *testing.T) {
	a, _ := newTestApp(t)
	a.cfg.Services = "a.example.com\nb.example.com\nc.example.com"
	set := func(d float64) {
		end := time.Now().Add(time.Duration(d * 24 * float64(time.Hour))).Unix()
		a.svc.res = map[string]*Svc{}
		for _, u := range []string{"a", "b"} {
			a.svc.res["https://"+u+".example.com"] = &Svc{OK: true, CertCN: "*.example.com", CertFP: "x", CertEnd: end}
		}
		a.svc.res["https://c.example.com"] = &Svc{OK: true, CertCN: "c", CertFP: "y", CertEnd: time.Now().Add(9000 * time.Hour).Unix()}
	}
	for _, c := range []struct {
		d    float64
		n    int
		due  bool
		text string
	}{{40, 0, false, ""}, {21.5, 1, true, "certyfikat *.example.com – zostało dni: 21 · adresów: 2"}, {20.5, 1, false, "zostało dni: 20"}, {2.5, 1, true, "zostało dni: 2"}, {-0.5, 1, true, "certyfikat *.example.com wygasł · adresów: 2"}} {
		set(c.d)
		l, due := a.CertNotice()
		if len(l) != c.n || due != c.due || c.n > 0 && !strings.Contains(l[0], c.text) {
			t.Errorf("%v: %q %v", c.d, l, due)
		}
	}
}
