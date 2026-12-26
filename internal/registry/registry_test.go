package registry

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	for in, want := range map[string]Ref{
		"nginx":                        {"registry-1.docker.io", "library/nginx", "latest"},
		"jellyfin/jellyfin:10.11":      {"registry-1.docker.io", "jellyfin/jellyfin", "10.11"},
		"docker.io/library/redis:7":    {"registry-1.docker.io", "library/redis", "7"},
		"ghcr.io/a/b:release":          {"ghcr.io", "a/b", "release"},
		"reg.example.com:5000/x/y/z":   {"reg.example.com:5000", "x/y/z", "latest"},
		"codeberg.org/forgejo/forgejo": {"codeberg.org", "forgejo/forgejo", "latest"},
	} {
		if r, err := Parse(in); err != nil || r != want {
			t.Fatalf("%s: %+v %v", in, r, err)
		}
	}
	if _, err := Parse("a/b@sha256:00"); !errors.Is(err, ErrPinned) {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "a/../b", "a b", "ghcr.io/a?x=1", "A/B", "a:b c"} {
		if _, err := Parse(bad); err == nil {
			t.Fatalf("przeszło: %q", bad)
		}
	}
}

func TestDigest(t *testing.T) {
	d := "sha256:" + strings.Repeat("ab", 32)
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/token":
			if r.URL.Query().Get("scope") != "repository:a/b:pull" || r.URL.Query().Get("service") != "reg" {
				w.WriteHeader(400)
				return
			}
			_, _ = w.Write([]byte(`{"token":"abc"}`))
		case r.Method != http.MethodHead:
			w.WriteHeader(405)
		case r.Header.Get("Authorization") != "Bearer abc":
			w.Header().Set("WWW-Authenticate", `Bearer realm="`+srv.URL+`/token",service="reg"`)
			w.WriteHeader(401)
		case r.URL.Path == "/v2/a/b/manifests/1" && strings.Contains(r.Header.Get("Accept"), "image.index"):
			w.Header().Set("Docker-Content-Digest", d)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), Scheme: "https"}
	h := strings.TrimPrefix(srv.URL, "https://")
	if got, err := c.Digest(context.Background(), Ref{h, "a/b", "1"}); err != nil || got != d {
		t.Fatalf("%q %v", got, err)
	}
	if _, err := c.Digest(context.Background(), Ref{h, "a/b", "2"}); err == nil {
		t.Fatal("404 ma być błędem")
	}
	bad := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="http://127.0.0.1/token"`)
		w.WriteHeader(401)
	}))
	defer bad.Close()
	c.HTTP = bad.Client()
	if _, err := c.Digest(context.Background(), Ref{strings.TrimPrefix(bad.URL, "https://"), "a/b", "1"}); err == nil {
		t.Fatal("token bez https ma być odrzucony")
	}
}
