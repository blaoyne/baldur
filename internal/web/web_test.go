package web

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

func init() { bcryptCost = 4 }

func testServer(t *testing.T, proxy string) (*httptest.Server, *Auth) {
	t.Helper()
	ts, a, _, _ := testServerS(t, proxy)
	return ts, a
}

func testServerS(t *testing.T, proxy string) (*httptest.Server, *Auth, *Server, func()) {
	t.Helper()
	a := NewAuth(t.TempDir())
	if err := a.SetPassword("tytus", "dobrehaslo"); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	subs := map[int]func(){}
	n := 0
	s := New(a, Backend{
		Dispatch: func(m string, b []byte) (any, error) {
			if m == "getState" {
				return map[string]string{"ok": "1"}, nil
			}
			if m == "termOpen" {
				return map[string]any{"id": "t1", "title": "CT 101"}, nil
			}
			if m == "dlogOpen" {
				return map[string]any{"id": "l1"}, nil
			}
			if m == "termWrite" || m == "dlogRead" {
				return "zapisane", nil
			}
			return nil, errors.New("nieznane")
		},
		State:     func() []byte { return []byte(`{"stan":1}`) },
		Subscribe: func(f func()) func() { mu.Lock(); defer mu.Unlock(); n++; subs[n] = f; return func() {} },
		ReadLog: func(name string) (string, error) {
			if strings.Contains(name, "..") || strings.Contains(name, "/") {
				return "", errors.New("zła nazwa logu")
			}
			return "treść", nil
		},
		Page:      func() string { return "<html>baldur</html>" },
		LoginPage: func(_, msg string, has, totp, _, _ bool) string { return "login:" + msg },
	}, proxy)
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts, a, s, func() {
		mu.Lock()
		defer mu.Unlock()
		for _, f := range subs {
			f()
		}
	}
}

func client() *http.Client {
	j, _ := cookiejar.New(nil)
	return &http.Client{Jar: j, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func login(t *testing.T, c *http.Client, base, user, pass string) *http.Response {
	t.Helper()
	r, err := c.PostForm(base+"/login", url.Values{"user": {user}, "pass": {pass}})
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	return r
}

func api(c *http.Client, base, m string, hdr bool) (*http.Response, string) {
	req, _ := http.NewRequest("POST", base+"/api/"+m, strings.NewReader("{}"))
	if hdr {
		req.Header.Set("X-Baldur", "1")
	}
	r, err := c.Do(req)
	if err != nil {
		return nil, err.Error()
	}
	defer r.Body.Close()
	var sb strings.Builder
	sc := bufio.NewScanner(r.Body)
	for sc.Scan() {
		sb.WriteString(sc.Text())
	}
	return r, sb.String()
}

func TestLoginFlow(t *testing.T) {
	ts, _ := testServer(t, "")
	c := client()
	// bez logowania: strona → /login, API → 401
	r, _ := c.Get(ts.URL + "/")
	if r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/login" {
		t.Fatalf("strona bez logowania: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	if r, _ := api(c, ts.URL, "getState", true); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("api bez logowania: %d", r.StatusCode)
	}
	if r := login(t, c, ts.URL, "tytus", "złe"); !strings.Contains(r.Header.Get("Location"), "b=zle") {
		t.Fatalf("złe hasło: %s", r.Header.Get("Location"))
	}
	r = login(t, c, ts.URL, "tytus", "dobrehaslo")
	if r.Header.Get("Location") != "/" {
		t.Fatalf("logowanie: %s", r.Header.Get("Location"))
	}
	ck := r.Cookies()
	if len(ck) != 1 || !ck[0].HttpOnly || ck[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("ciasteczko: %+v", ck)
	}
	if r, body := api(c, ts.URL, "getState", true); r.StatusCode != 200 || !strings.Contains(body, `"ok":"1"`) {
		t.Fatalf("api: %d %s", r.StatusCode, body)
	}
	// bez nagłówka X-Baldur (CSRF) – 403
	if r, _ := api(c, ts.URL, "getState", false); r.StatusCode != http.StatusForbidden {
		t.Fatalf("bez nagłówka: %d", r.StatusCode)
	}
	// log: zła nazwa – 400
	if r, _ := c.Get(ts.URL + "/log/..%2Fkonto.json"); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("log ..: %d", r.StatusCode)
	}
	// wylogowanie
	req, _ := http.NewRequest("POST", ts.URL+"/logout", nil)
	req.Header.Set("X-Baldur", "1")
	if _, err := c.Do(req); err != nil {
		t.Fatal(err)
	}
	if r, _ := api(c, ts.URL, "getState", true); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("po wylogowaniu: %d", r.StatusCode)
	}
}

func TestLockout(t *testing.T) {
	ts, _ := testServer(t, "")
	c := client()
	for i := 0; i < 5; i++ {
		login(t, c, ts.URL, "tytus", "zle")
	}
	// po 5 złych nawet dobre hasło nie wchodzi
	if r := login(t, c, ts.URL, "tytus", "dobrehaslo"); !strings.Contains(r.Header.Get("Location"), "blokada") {
		t.Fatalf("blokada: %s", r.Header.Get("Location"))
	}
}

func TestProxyHeadersOnlyFromProxy(t *testing.T) {
	// proxy = 127.0.0.1 → blokada liczona per X-Real-IP (dwa różne „komputery” za NPM)
	ts, _ := testServer(t, "127.0.0.1")
	do := func(ip, pass string) string {
		req, _ := http.NewRequest("POST", ts.URL+"/login", strings.NewReader(url.Values{"user": {"tytus"}, "pass": {pass}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("X-Real-IP", ip)
		r, err := client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.Header.Get("Location")
	}
	for i := 0; i < 5; i++ {
		do("192.168.60.50", "zle")
	}
	if l := do("192.168.60.51", "dobrehaslo"); l != "/" {
		t.Fatalf("inny komputer zablokowany: %s", l)
	}
	if l := do("192.168.60.50", "dobrehaslo"); !strings.Contains(l, "blokada") {
		t.Fatalf("blokada per IP: %s", l)
	}
}

func TestEventsFirstState(t *testing.T) {
	ts, _ := testServer(t, "")
	c := client()
	login(t, c, ts.URL, "tytus", "dobrehaslo")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", ts.URL+"/events", nil)
	r, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	line, _ := bufio.NewReader(r.Body).ReadString('\n')
	if line != "data: {\"stan\":1}\n" {
		t.Fatalf("pierwsza linia: %q", line)
	}
}

func TestSessionsSurviveRestart(t *testing.T) {
	dir := t.TempDir()
	a := NewAuth(dir)
	_ = a.SetPassword("tytus", "dobrehaslo")
	tok, err := a.Login("tytus", "dobrehaslo", "", "1.2.3.4", "test")
	if err != nil {
		t.Fatal(err)
	}
	b := NewAuth(dir) // „restart usługi”
	if !b.Check(tok, "1.2.3.4") {
		t.Fatal("sesja zniknęła po restarcie")
	}
	if err := b.ChangePassword("złe", "nowehaslo1", tok); err == nil {
		t.Fatal("zmiana hasła ze złym starym")
	}
	tok2, _ := b.Login("tytus", "dobrehaslo", "", "1.2.3.5", "drugi")
	if err := b.ChangePassword("dobrehaslo", "nowehaslo1", tok); err != nil {
		t.Fatal(err)
	}
	if !b.Check(tok, "") || b.Check(tok2, "") {
		t.Fatal("po zmianie hasła: bieżące zostaje, inne wylogowane")
	}
}

func apiBody(c *http.Client, base, m, body string) string {
	req, _ := http.NewRequest("POST", base+"/api/"+m, strings.NewReader(body))
	req.Header.Set("X-Baldur", "1")
	r, err := c.Do(req)
	if err != nil {
		return err.Error()
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return string(b)
}

func TestTerminalNeedsPassword(t *testing.T) {
	ts, _ := testServer(t, "")
	c, other := client(), client()
	login(t, c, ts.URL, "tytus", "dobrehaslo")
	login(t, other, ts.URL, "tytus", "dobrehaslo")
	if b := apiBody(c, ts.URL, "termOpen", `{"target":"ct:101"}`); !strings.Contains(b, `"elevate":"1"`) {
		t.Fatalf("terminal bez hasła: %s", b)
	}
	if b := apiBody(c, ts.URL, "putStart", `{"target":"ct:101"}`); !strings.Contains(b, `"elevate":"1"`) {
		t.Fatal("wgrywanie bez hasła", b)
	}
	for _, m := range []string{"stackRead", "stackCheck", "stackApply", "stackRestore", "stackRename"} {
		if b := apiBody(c, ts.URL, m, `{"target":"ct:101","name":"immich"}`); !strings.Contains(b, `"elevate":"1"`) {
			t.Fatal(m+" bez hasła", b)
		}
	}
	if b := apiBody(c, ts.URL, "elevate", `{"password":"złe"}`); !strings.Contains(b, "złe hasło") {
		t.Fatalf("złe hasło: %s", b)
	}
	if b := apiBody(c, ts.URL, "elevate", `{"password":"dobrehaslo"}`); strings.Contains(b, "error") {
		t.Fatalf("dobre hasło: %s", b)
	}
	if b := apiBody(c, ts.URL, "termOpen", `{"target":"ct:101"}`); !strings.Contains(b, `"id":"t1"`) {
		t.Fatalf("po haśle: %s", b)
	}
	if b := apiBody(c, ts.URL, "termWrite", `{"tid":"t1","data":"ls"}`); !strings.Contains(b, "zapisane") {
		t.Fatalf("własny terminal: %s", b)
	}
	// inne zalogowane urządzenie nie może pisać do cudzego terminala
	if b := apiBody(other, ts.URL, "termWrite", `{"tid":"t1","data":"rm"}`); !strings.Contains(b, "innym urządzeniu") {
		t.Fatalf("cudzy terminal: %s", b)
	}
	// log kontenera czyta tylko urządzenie, które go otworzyło
	apiBody(c, ts.URL, "dlogOpen", `{"target":"ct:101","name":"web"}`)
	if b := apiBody(c, ts.URL, "dlogRead", `{"tid":"l1"}`); !strings.Contains(b, "zapisane") {
		t.Fatalf("własny log: %s", b)
	}
	if b := apiBody(other, ts.URL, "dlogRead", `{"tid":"l1"}`); strings.Contains(b, "zapisane") || !strings.Contains(b, `"gone":true`) {
		t.Fatalf("cudzy log: %s", b)
	}
}
