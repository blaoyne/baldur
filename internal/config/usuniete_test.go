package config

import (
	"os"
	"strings"
	"testing"
)

// pole usunięte w 4.13.1: po wczytaniu nie zostaje w pliku, a reszta ustawień się nie zmienia
func TestRemovedFieldGone(t *testing.T) {
	t.Setenv("BALDUR_HOME", t.TempDir())
	if err := os.WriteFile(File(), []byte(`{"Pve":"root@pve1","Birthday":"01.02","NotifyMode":"zawsze"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	c, _, err := Load()
	if err != nil || c.Pve != "root@pve1" {
		t.Fatal(c.Pve, err)
	}
	b, _ := os.ReadFile(File())
	if strings.Contains(string(b), "Birthday") || !strings.Contains(string(b), "root@pve1") || !strings.Contains(string(b), "zawsze") {
		t.Fatal(string(b))
	}
}
