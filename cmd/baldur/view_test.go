package main

import (
	"errors"
	"os"
	"regexp"
	"testing"

	"github.com/blaoyne/baldur/internal/core"
	"github.com/blaoyne/baldur/internal/web"
)

// Każde polecenie z dispatch: konto tylko do podglądu dostaje odmowę, chyba że jest na tej liście.
// Nowe polecenie trafi do testu samo – z kodu źródłowego.
func TestViewerCommands(t *testing.T) {
	ok := map[string]bool{"getState": true, "apps": true, "smart": true, "diskTemps": true, "pbsHist": true, "i18n": true, "monitor": true, "guest": true, "history": true, "speedGet": true, "wanGet": true, "backupInfo": true, "backupLive": true, "pbsInfo": true}
	src, err := os.ReadFile("api.go")
	if err != nil {
		t.Fatal(err)
	}
	app := &core.App{}
	n := 0
	for _, l := range regexp.MustCompile(`(?m)^\tcase (".+"):`).FindAllStringSubmatch(string(src), -1) {
		for _, m := range regexp.MustCompile(`"(\w+)"`).FindAllStringSubmatch(l[1], -1) {
			n++
			if ok[m[1]] {
				continue
			}
			if _, err := dispatchView(app, m[1], []byte(`{}`)); !errors.Is(err, web.ErrNotAllowed) {
				t.Errorf("podgląd: %s → %v", m[1], err)
			}
		}
	}
	if n < 45 {
		t.Fatalf("znaleziono tylko %d poleceń", n)
	}
}
