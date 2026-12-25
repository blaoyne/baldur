package notify

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSend(t *testing.T) {
	var ha, nt map[string]any
	var auth, path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/api/webhook/baldur" {
			json.Unmarshal(b, &ha)
		} else {
			path, auth = r.URL.Path, r.Header.Get("Authorization")
			json.Unmarshal(b, &nt)
		}
	}))
	defer srv.Close()
	errs := Send(Targets{HA: srv.URL + "/api/webhook/baldur", Ntfy: srv.URL + "/baldur-dom", NtfyToken: "tk_x"},
		Msg{Title: "Baldur: 2 maszyny do aktualizacji · 1 bezp.", Body: "pve1: 6 (1 bezp.)", Prio: 4, Click: "https://baldur.example"})
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if ha["title"] != "Baldur: 2 maszyny do aktualizacji · 1 bezp." || ha["message"] != "pve1: 6 (1 bezp.)" {
		t.Fatalf("HA: %v", ha)
	}
	if path != "/" || nt["topic"] != "baldur-dom" || nt["priority"].(float64) != 4 || nt["click"] != "https://baldur.example" || auth != "Bearer tk_x" {
		t.Fatalf("ntfy: %s %v %s", path, nt, auth)
	}
	// Pushover
	var po map[string][]string
	ps := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		po = r.PostForm
		if r.PostForm.Get("token") == "zly" {
			w.WriteHeader(400)
			io.WriteString(w, `{"token":"invalid","errors":["application token is invalid"],"status":0}`)
			return
		}
		io.WriteString(w, `{"status":1}`)
	}))
	defer ps.Close()
	pushoverURL = ps.URL
	if errs := Send(Targets{PushToken: "a1", PushUser: "u1"}, Msg{Title: "Baldur: 1 maszyna · 1 bezp.", Body: "pve1", Prio: 4, Click: "https://b"}); len(errs) > 0 {
		t.Fatal(errs)
	}
	if po["priority"][0] != "1" || po["user"][0] != "u1" || po["title"][0] != "Baldur: 1 maszyna · 1 bezp." || po["url"][0] != "https://b" {
		t.Fatalf("pushover: %v", po)
	}
	if errs := Send(Targets{PushToken: "zly", PushUser: "u1"}, Msg{Title: "x"}); len(errs) != 1 || !strings.Contains(errs[0].Error(), "application token is invalid") {
		t.Fatalf("zły token: %v", errs)
	}
	if errs := Send(Targets{PushUser: "u1"}, Msg{Title: "x"}); len(errs) != 1 {
		t.Fatal("brak tokenu powinien dać błąd")
	}
	if errs := Send(Targets{Ntfy: "ntfy.sh/x"}, Msg{Title: "x"}); len(errs) != 1 {
		t.Fatal("zły adres powinien dać błąd")
	}
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "nie", 403) }))
	defer bad.Close()
	if errs := Send(Targets{HA: bad.URL}, Msg{Title: "x"}); len(errs) != 1 {
		t.Fatal("403 powinno dać błąd")
	}
}
