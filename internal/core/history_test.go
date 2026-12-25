package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHistFromLogs(t *testing.T) {
	d := t.TempDir()
	b, err := os.ReadFile("testdata/baldur-20260115-120000-install.log")
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(d, "baldur-20260115-120000-install.log"), b, 0o600)
	h := histFromLogs(d)
	if len(h) != 2 || h[0].Name != "media" || h[0].MKind != "CT" || h[0].ID != "101" || len(h[0].Pkgs) != 1 ||
		h[1].Name != "nas1" || len(h[1].Pkgs) != 2 || h[1].Pkgs[0].Src != "Ubuntu:24.04/noble-security" || h[1].Kind != "install" || !h[1].OK {
		t.Fatalf("%+v", h)
	}
}
