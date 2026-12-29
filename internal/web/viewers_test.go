package web

import (
	"bufio"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// konto tylko do podglądu od założenia do usunięcia: co widzi, czego nie zrobi i kiedy przestaje działać
func TestViewer(t *testing.T) {
	ts, a, s, notifySubs := testServerS(t, "")
	s.be.ViewState = func() []byte { return []byte(`{"podglad":1}`) }
	s.be.ViewDispatch = func(m string, _ []byte) (any, error) {
		if m == "history" {
			return "historia", nil
		}
		return nil, ErrNotAllowed
	}
	adm := client()
	login(t, adm, ts.URL, "tytus", "dobrehaslo")
	add := func(u, p string) string {
		b := apiBody(adm, ts.URL, "viewerAdd", `{"user":"`+u+`","password":"`+p+`"}`)
		return b
	}
	for _, c := range [][2]string{{"Gość", "krotkie"}, {"zły login", "haslogoscia"}, {"", "haslogoscia"}, {"TYTUS", "haslogoscia"}, {"<b>", "haslogoscia"}} {
		if b := add(c[0], c[1]); !strings.Contains(b, "error") {
			t.Fatalf("przyjęto konto %v: %s", c, b)
		}
	}
	if b := add("Gość", "haslogoscia"); strings.Contains(b, "error") || strings.Contains(b, "$2") {
		t.Fatal(b)
	}
	if b := add("gość", "haslogoscia"); !strings.Contains(b, "już jest") {
		t.Fatal("dwa takie same loginy", b)
	}
	v := client()
	login(t, v, ts.URL, "gość", "haslogoscia")
	if r, b := api(v, ts.URL, "history", true); r.StatusCode != 200 || !strings.Contains(b, "historia") {
		t.Fatal(r.StatusCode, b)
	}
	// wszystko spoza listy – także polecenia, których serwer jeszcze nie zna
	for _, m := range []string{"check", "upgrade", "reboot", "saveConfig", "termOpen", "termRead", "termWrite", "termClose", "dlogOpen", "dlogRead", "dlogClose", "dockCtl", "destroyInfo", "destroy", "elevate", "speedToken", "speedLANSave",
		"viewers", "viewerAdd", "viewerPassword", "viewerDelete", "viewerTotpOff", "readLog", "logs", "testKeys", "nowePolecenie"} {
		if r, b := api(v, ts.URL, m, true); r.StatusCode != 403 {
			t.Fatalf("podgląd: %s przeszło (%d %s)", m, r.StatusCode, b)
		}
	}
	if len(a.Viewers()) != 1 {
		t.Fatal("podgląd zmienił konta")
	}
	for _, p := range []string{"/log/a.log", "/speed/down"} {
		r, err := v.Get(ts.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode == 200 {
			t.Fatalf("podgląd pobrał %s", p)
		}
	}
	rq, _ := http.NewRequest("POST", ts.URL+"/upload", strings.NewReader("x"))
	rq.Header.Set("X-Baldur", "1")
	if r, err := v.Do(rq); err != nil || r.StatusCode != 403 {
		t.Fatal("podgląd wgrał paczkę", err)
	}
	rq, _ = http.NewRequest("POST", ts.URL+"/put", strings.NewReader("x"))
	rq.Header.Set("X-Baldur", "1")
	if r, err := v.Do(rq); err != nil || r.StatusCode != 403 {
		t.Fatal("podgląd wgrał plik na maszynę", err)
	}
	// swoje urządzenia i nic poza nimi
	if _, b := api(v, ts.URL, "sessions", true); strings.Count(b, `"id"`) != 1 {
		t.Fatal("podgląd widzi obce urządzenia", b)
	}
	if _, b := api(adm, ts.URL, "sessions", true); strings.Count(b, `"id"`) != 2 || !strings.Contains(b, "Gość") {
		t.Fatal(b)
	}
	apiBody(v, ts.URL, "revoke", `{"id":"*"}`)
	admID := ""
	for h, x := range a.sessions {
		if x.User == "" {
			admID = h[:8]
		}
	}
	apiBody(v, ts.URL, "revoke", `{"id":"`+admID+`"}`)
	if r, _ := api(adm, ts.URL, "viewers", true); r.StatusCode != 200 {
		t.Fatal("podgląd wylogował administratora")
	}
	// stan na żywo: okrojony, a po usunięciu konta strumień się kończy
	r, err := v.Get(ts.URL + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	br := bufio.NewReader(r.Body)
	if l, _ := br.ReadString('\n'); !strings.Contains(l, "podglad") {
		t.Fatal("podgląd dostał pełny stan", l)
	}
	// sesje podglądu osobno: starszy Baldur nie weźmie ich za administratora
	a.flush()
	b1, _ := os.ReadFile(a.sessFile())
	b2, _ := os.ReadFile(a.viewSessFile())
	if strings.Contains(string(b1), "gość") || strings.Count(string(b1), `"id"`) != 1 || strings.Count(string(b2), `"id"`) != 1 {
		t.Fatalf("sesje: %s / %s", b1, b2)
	}
	if n := NewAuth(a.dir); len(n.viewers) != 1 || len(n.sessions) != 2 {
		t.Fatal("po restarcie")
	}
	if b := apiBody(adm, ts.URL, "viewerDelete", `{"user":"Gość"}`); strings.Contains(b, "error") {
		t.Fatal(b)
	}
	notifySubs()
	done := make(chan bool, 1)
	go func() {
		for {
			if _, err := br.ReadString('\n'); err != nil {
				done <- true
				return
			}
		}
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("usunięte konto dalej ogląda stan")
	}
	if r, _ := api(v, ts.URL, "history", true); r.StatusCode != 401 {
		t.Fatal("usunięte konto dalej działa", r.StatusCode)
	}
}

func TestViewerPasswords(t *testing.T) {
	a := NewAuth(t.TempDir())
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(a.SetPassword("admin", "hasloadmina"))
	must(a.AddViewer("gosc", "haslogoscia"))
	adm, err := a.Login("admin", "hasloadmina", "", "1.1.1.1", "x")
	must(err)
	v1, err := a.Login("GOSC", "haslogoscia", "", "2.2.2.2", "x")
	must(err)
	v2, _ := a.Login("gosc", "haslogoscia", "", "2.2.2.2", "x")
	if a.Role(adm) != RoleAdmin || a.Role(v1) != RoleViewer || a.Role("zmyślony") != "" {
		t.Fatal("role")
	}
	if a.Elevate(v1, "haslogoscia", "", "2.2.2.2") == nil || a.Elevated(v1) {
		t.Fatal("podgląd dostał terminal")
	}
	// zmiana własnego hasła: inne urządzenia tego konta odpadają, administrator zostaje
	must(a.ChangePassword("haslogoscia", "nowehaslo1", v1))
	if a.Role(v1) != RoleViewer || a.Role(v2) != "" || a.Role(adm) != RoleAdmin {
		t.Fatal("po zmianie hasła podglądu")
	}
	if _, err := a.Login("admin", "nowehaslo1", "", "3.3.3.3", "x"); err == nil {
		t.Fatal("hasło podglądu otwiera konto administratora")
	}
	must(a.SetViewerPassword("gosc", "hasloodadmina"))
	if a.Role(v1) != "" {
		t.Fatal("nowe hasło od administratora nie wylogowało")
	}
	// kod z aplikacji: każde konto swój
	v1, err = a.Login("gosc", "hasloodadmina", "", "2.2.2.2", "x")
	must(err)
	r, err := a.TOTPBegin(v1, "baldur.test")
	must(err)
	sec, _ := b32.DecodeString(r["secret"].(string))
	_, err = a.TOTPEnable(v1, "hasloodadmina", totpCode(sec, uint64(time.Now().Unix()/30)))
	must(err)
	if a.acc.TOTP != "" || !a.TOTPOn() || !a.TOTPOptional() {
		t.Fatal("kod podglądu trafił do administratora")
	}
	if _, err := a.Login("gosc", "hasloodadmina", "", "4.4.4.4", "x"); err == nil {
		t.Fatal("podgląd wszedł bez kodu")
	}
	if _, err := a.Login("admin", "hasloadmina", "", "4.4.4.4", "x"); err != nil {
		t.Fatal("administrator pytany o cudzy kod", err)
	}
	must(a.ViewerTOTPOff("gosc"))
	// udane logowanie podglądu nie zeruje licznika: inaczej mógłby bez końca zgadywać hasło administratora
	for i := 0; i < 4; i++ {
		_, _ = a.Login("admin", "zgaduje123", "", "5.5.5.5", "x")
		_, _ = a.Login("gosc", "hasloodadmina", "", "5.5.5.5", "x")
	}
	_, _ = a.Login("admin", "zgaduje123", "", "5.5.5.5", "x")
	if a.Locked("5.5.5.5") == 0 {
		t.Fatal("brak blokady")
	}
	// nowe hasło administratora nie rusza podglądu
	must(a.SetPassword("admin", "innehaslo1"))
	if a.Role(adm) != "" || len(a.Viewers()) != 1 {
		t.Fatal("po haśle administratora")
	}
	if st, err := os.Stat(filepath.Join(a.dir, "konta-podglad.json")); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatal("prawa pliku z hasłami", err)
	}
}
