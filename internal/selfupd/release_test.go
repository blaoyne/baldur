package selfupd

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
)

func TestRelease(t *testing.T) {
	setup(t)
	pkg := pack(t, "baldur-server-9.9.9/baldur", "#!/bin/sh\necho Baldur 9.9.9\n").Bytes()
	name := "baldur-server-9.9.9-linux-" + runtime.GOARCH + ".tar.gz"
	sum := sha256.Sum256(pkg)
	good, tag := hex.EncodeToString(sum[:]), "v9.9.9"
	var s *httptest.Server
	s = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/repos/"):
			fmt.Fprintf(w, `{"tag_name":%q,"published_at":"2026-12-25T10:00:00Z","body":"- first\r\n- second","assets":[{"name":%q,"browser_download_url":"%s/r/releases/download/x/%s"},{"name":"SHA256SUMS","browser_download_url":"%s/r/releases/download/x/SHA256SUMS"}]}`, tag, name, s.URL, name, s.URL)
		case strings.HasSuffix(r.URL.Path, "SHA256SUMS"):
			fmt.Fprintf(w, "%s  %s\n", good, name)
		default:
			w.Write(pkg)
		}
	}))
	defer s.Close()
	old := apiBase
	apiBase = s.URL
	defer func() { apiBase = old }()
	repo := s.URL + "/r"
	r, err := Latest(repo, "4.1.0")
	if err != nil || !r.Newer || r.Version != "9.9.9" || len(r.Items) != 2 {
		t.Fatalf("%+v %v", r, err)
	}
	i, err := Fetch(repo, "4.1.0")
	if err != nil || i.Version != "9.9.9" || !strings.Contains(strings.Join(i.Checks, " "), "SHA-256") {
		t.Fatalf("%+v %v", i, err)
	}
	if _, err := Fetch(repo, "9.9.9"); err == nil {
		t.Fatal("ta sama wersja nie jest aktualizacją")
	}
	good = strings.Repeat("0", 64)
	if _, err := Fetch(repo, "4.1.0"); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("zła suma przeszła: %v", err)
	}
}
