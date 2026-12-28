package core

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

func TestAppsScript(t *testing.T) {
	out, err := exec.Command("sh", "-c", appsCmd).CombinedOutput()
	if err != nil || !strings.HasSuffix(strings.TrimSpace(string(out)), "@end") {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestParseApps(t *testing.T) {
	id := strings.Repeat("ab", 32)
	r, err := parseApps([]string{"@docker ok",
		"C|" + id + "|/kuma|running|0|2026-12-20T10:00:00.5Z|0001-01-01T00:00:00Z|healthy|0.0.0.0#3001,::#3001,127.0.0.1#9,",
		"C|" + strings.Repeat("cd", 32) + "|/stary|exited|137|2026-12-20T10:00:00Z|2026-12-21T10:00:00Z||",
		"U|running|nginx.service loaded active running A high performance web server", "U|running|ssh.service loaded active running OpenBSD",
		"U|running|docker.service loaded active running Docker", "U|failed|dump.service loaded failed failed Nightly dump",
		"P|0.0.0.0:80|nginx.service", "P|[::]:80|nginx.service", "P|127.0.0.1:631|nginx.service", "P|*:8123|docker-" + id, "P|0.0.0.0:3001|docker.service", "@end"})
	if err != nil {
		t.Fatal(err)
	}
	if c := r.Cts; len(c) != 2 || c[0].Name != "stary" || c[0].Code != 137 || c[0].Since == 0 || len(c[1].Ports) != 2 || c[1].Ports[0] != 3001 || c[1].Ports[1] != 8123 {
		t.Fatalf("kontenery: %+v", c)
	}
	if u := r.Units; len(u) != 4 || !u[0].Failed || u[1].Name != "docker" || !u[1].Sys || len(u[1].Ports) != 0 || u[2].Name != "nginx" || u[2].Sys || len(u[2].Ports) != 1 || !u[3].Sys {
		t.Fatalf("usługi: %+v", u)
	}
	b, _ := json.Marshal(viewApps(r))
	if strings.Contains(string(b), "ports") || strings.Contains(string(b), "desc") {
		t.Fatalf("podgląd widzi porty: %s", b)
	}
	if _, err := parseApps([]string{"nic"}); err == nil {
		t.Fatal("urwana odpowiedź to błąd")
	}
}

func TestDestPort(t *testing.T) {
	for d, want := range map[string]int{"http://media:8096": 8096, "http://web": 80, "https://10.0.0.5/x": 443, "media": 0, "media:3000": 3000, "http://[fd00::1]:81": 81, "": 0} {
		if got := destPort(d); got != want {
			t.Fatalf("%q: %d, miało być %d", d, got, want)
		}
	}
}
