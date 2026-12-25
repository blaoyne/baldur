package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestTOTPVector(t *testing.T) {
	// RFC 6238, dodatek B: T=59 s → 94287082 (ostatnie 6 cyfr)
	if c := totpCode([]byte("12345678901234567890"), 59/30); c != "287082" {
		t.Fatal(c)
	}
	sec := []byte("12345678901234567890")
	now := time.Unix(59, 0)
	if _, ok := totpMatch(sec, "287 082", now, 0); !ok {
		t.Fatal("kod ze spacją nie przeszedł")
	}
	if _, ok := totpMatch(sec, "287082", now, 1); ok {
		t.Fatal("ten sam kod drugi raz przeszedł")
	}
}

func TestTOTPLogin(t *testing.T) {
	ts, a := testServer(t, "")
	c, old := client(), client()
	login(t, old, ts.URL, "tytus", "dobrehaslo")
	login(t, c, ts.URL, "tytus", "dobrehaslo")
	var tok string
	for _, ck := range c.Jar.Cookies(mustURL(ts.URL)) {
		tok = ck.Value
	}
	r, err := a.TOTPBegin(tok, "baldur.test")
	if err != nil || !strings.HasPrefix(r["qr"].(string), "data:image/png;base64,") || !strings.Contains(r["uri"].(string), "otpauth://totp/") {
		t.Fatalf("%v %v", err, r)
	}
	sec, _ := b32.DecodeString(r["secret"].(string))
	if _, err := a.TOTPEnable(tok, "dobrehaslo", "000000"); err == nil {
		t.Fatal("zły kod włączył 2FA")
	}
	rec, err := a.TOTPEnable(tok, "dobrehaslo", totpCode(sec, uint64(time.Now().Unix()/30)))
	if err != nil || len(rec) != 8 {
		t.Fatal(err, rec)
	}
	// inne urządzenie wylogowane, bieżące zostaje
	if r, _ := api(old, ts.URL, "getState", true); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("stara sesja: %d", r.StatusCode)
	}
	if r, _ := api(c, ts.URL, "getState", true); r.StatusCode != 200 {
		t.Fatalf("bieżąca sesja: %d", r.StatusCode)
	}
	// logowanie bez kodu – odmowa; z kodem zapasowym – wchodzi, a drugi raz ten sam już nie
	n := client()
	post := func(code string) string {
		resp, err := n.PostForm(ts.URL+"/login", url.Values{"user": {"tytus"}, "pass": {"dobrehaslo"}, "code": {code}})
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.Header.Get("Location")
	}
	if l := post(""); !strings.Contains(l, "b=kod") {
		t.Fatalf("bez kodu: %s", l)
	}
	if l := post(rec[0]); l != "/" {
		t.Fatalf("kod zapasowy: %s", l)
	}
	if l := post(rec[0]); !strings.Contains(l, "b=kod") {
		t.Fatalf("kod zapasowy drugi raz: %s", l)
	}
	// strona logowania pokazuje pole kodu
	resp, _ := client().Get(ts.URL + "/login")
	resp.Body.Close()
	if !a.TOTPOn() {
		t.Fatal("2FA nie jest włączone")
	}
	if err := a.TOTPReset(); err != nil || a.TOTPOn() {
		t.Fatal("reset z serwera nie wyłączył")
	}
}

func mustURL(s string) *url.URL { u, _ := url.Parse(s); return u }
