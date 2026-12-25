package i18n

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestFiles(t *testing.T) {
	seen := map[string]bool{}
	fs, _ := filepath.Glob("*.txt")
	for _, f := range fs {
		b, _ := os.ReadFile(f)
		for i, l := range strings.Split(string(b), "\n") {
			if l == "" || strings.HasPrefix(l, "# ") && !strings.Contains(l, sep+"#") {
				continue
			}
			c := strings.Split(l, sep)
			if len(c) != 4 {
				t.Errorf("%s:%d: %d kolumn zamiast 4: %s", f, i+1, len(c), l)
				continue
			}
			if seen[c[0]] {
				t.Errorf("%s:%d: powtórzone: %s", f, i+1, c[0])
			}
			seen[c[0]] = true
			n := len(reHole.FindAllString(c[0], -1))
			for k, m := range reHole.FindAllStringSubmatch(c[0], -1) {
				if int(m[1][0]-'0') != k {
					t.Errorf("%s:%d: miejsca {n} mają iść po kolei: %s", f, i+1, c[0])
				}
			}
			for _, x := range c[1:] {
				if strings.TrimSpace(x) == "" {
					t.Errorf("%s:%d: puste tłumaczenie", f, i+1)
				}
				for _, m := range reHole.FindAllStringSubmatch(x, -1) {
					if int(m[1][0]-'0') >= n {
						t.Errorf("%s:%d: {%s} spoza oryginału: %s", f, i+1, m[1], x)
					}
				}
				if regexp.MustCompile(`[ąćęłńśźż]`).MatchString(x) && !strings.Contains(x, "przed-baldurem") {
					t.Errorf("%s:%d: polskie litery w tłumaczeniu: %s", f, i+1, x)
				}
			}
		}
	}
}

func TestT(t *testing.T) {
	for _, c := range [][3]string{
		{"en", "Baldur: 3 maszyny do aktualizacji · 12 bezp.", "Baldur: 3 machines to update · 12 security"},
		{"de", "media: 5 pakietów (2 bezp.)", "media: 5 Pakete (2 Sicherheit)"},
		{"es", "czeka na restart: pve1, web", "pendiente de reinicio: pve1, web"},
		{"en", "▸ Odświeżanie list pakietów (apt-get update)", "▸ Refreshing package lists (apt-get update)"},
		{"en", "błąd: nas1 – złe hasło", "error: nas1 – wrong password"},
		{"en", "Get:2 http://deb.debian.org/debian trixie", "Get:2 http://deb.debian.org/debian trixie"},
		{"en", "paczka baldur-server-9.9.9-linux-amd64.tar.gz · 6.2 MB", "package baldur-server-9.9.9-linux-amd64.tar.gz · 6.2 MB"},
		{"de", "RTT 31.2 ms · 81 min temu", "RTT 31.2 ms · vor 81 min"},
		{"pl", "Pakiety", "Pakiety"},
	} {
		if r := T(c[0], c[1]); r != c[2] {
			t.Errorf("%s %q: %q, miało być %q", c[0], c[1], r, c[2])
		}
	}
	if l := FromHeader("fr-FR,de-DE;q=0.8,en;q=0.5"); l != "de" {
		t.Error("nagłówek:", l)
	}
	if l := FromHeader("fr"); l != "en" {
		t.Error("domyślny:", l)
	}
}
