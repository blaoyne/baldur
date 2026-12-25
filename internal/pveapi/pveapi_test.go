package pveapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func srv(t *testing.T) *httptest.Server {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "PVEAPIToken=panel@pve!baldur=tajny" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/api2/json/version":
			io.WriteString(w, `{"data":{"version":"9.3.1"}}`)
		case "/api2/json/access/permissions":
			io.WriteString(w, `{"data":{"/vms":{"VM.PowerMgmt":1,"VM.Audit":1}}}`)
		case "/api2/json/nodes/pve1/lxc/101/status/start":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(500)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func TestCertPinAndErrors(t *testing.T) {
	s := srv(t)
	c := &Client{URL: s.URL, Token: "panel@pve!baldur=tajny", Node: "pve1"}
	// samopodpisany: najpierw błąd z odciskiem
	_, _, err := c.Probe(context.Background())
	var ce *CertError
	if !errors.As(err, &ce) || len(ce.Fingerprint) != 95 {
		t.Fatalf("oczekiwany CertError z odciskiem, jest: %v", err)
	}
	fp, err := PeerFingerprint(context.Background(), s.URL)
	if err != nil || fp != ce.Fingerprint {
		t.Fatalf("odcisk: %s vs %s (%v)", fp, ce.Fingerprint, err)
	}
	// przypięty – działa
	c = &Client{URL: s.URL, Token: "panel@pve!baldur=tajny", Node: "pve1", Pin: strings.ToLower(fp)}
	v, perms, err := c.Probe(context.Background())
	if err != nil || v != "9.3.1" || len(perms) != 2 {
		t.Fatalf("probe: %s %v %v", v, perms, err)
	}
	// zły odcisk – czytelny błąd
	c2 := &Client{URL: s.URL, Token: "panel@pve!baldur=tajny", Pin: "AA:BB"}
	if _, err := c2.Get(context.Background(), "/version"); err == nil || !strings.Contains(err.Error(), "się zmienił") {
		t.Fatalf("zły odcisk: %v", err)
	}
	// zły token
	c3 := &Client{URL: s.URL, Token: "panel@pve!baldur=zly", Pin: fp}
	if _, err := c3.Get(context.Background(), "/version"); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("401: %v", err)
	}
	// 404 → „Proxmox odmówił”
	if _, err := c.Get(context.Background(), "/nie-ma"); err == nil || !strings.Contains(err.Error(), "odmówił") {
		t.Fatalf("404: %v", err)
	}
	if err := (&Client{URL: "http://x", Token: "a!b=c"}).Valid(); err == nil {
		t.Fatal("http zamiast https powinno być odrzucone")
	}
}
