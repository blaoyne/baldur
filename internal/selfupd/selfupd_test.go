package selfupd

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func pack(t *testing.T, name, body string, extra ...string) *bytes.Buffer {
	t.Helper()
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	files := []struct{ n, b string }{{"baldur-server-9.9.9/README-LXC.md", "x"}, {name, body}}
	for i := 0; i+1 < len(extra); i += 2 {
		files = append(files, struct{ n, b string }{extra[i], extra[i+1]})
	}
	for _, f := range files {
		tw.WriteHeader(&tar.Header{Name: f.n, Mode: 0o755, Size: int64(len(f.b)), Typeflag: tar.TypeReg})
		tw.Write([]byte(f.b))
	}
	tw.Close()
	gz.Close()
	return &b
}

func setup(t *testing.T) string {
	dir := t.TempDir()
	p := filepath.Join(dir, "baldur")
	os.WriteFile(p, []byte("#!/bin/sh\necho Baldur 3.1.0\n"), 0o755)
	old := exe
	exe = func() (string, error) { return p, nil }
	t.Cleanup(func() { exe = old })
	return dir
}

func TestStageApplyRollback(t *testing.T) {
	dir := setup(t)
	if _, err := Stage(bytes.NewBufferString("nie gzip"), "x.tar.gz", "3.1.0"); err == nil {
		t.Fatal("śmieci przeszły")
	}
	if _, err := Stage(pack(t, "baldur-server-9.9.9/inny", "x"), "x.tar.gz", "3.1.0"); err == nil {
		t.Fatal("paczka bez programu przeszła")
	}
	if _, err := Stage(pack(t, "baldur-server-9.9.9/baldur", "#!/bin/sh\necho Odin 1\n"), "x.tar.gz", "3.1.0"); err == nil {
		t.Fatal("nie-Baldur przeszedł")
	}
	info, err := Stage(pack(t, "baldur-server-9.9.9/baldur", "#!/bin/sh\necho Baldur 3.2.0\n"), "baldur-server-3.2.0.tar.gz", "3.1.0")
	if err != nil {
		t.Fatal(err)
	}
	if info.Version != "3.2.0" || !info.Newer || len(info.Checks) != 3 {
		t.Fatalf("%+v", info)
	}
	if err := Apply(); err != nil {
		t.Fatal(err)
	}
	cur, _ := os.ReadFile(filepath.Join(dir, "baldur"))
	prev, _ := os.ReadFile(filepath.Join(dir, "baldur.prev"))
	if !strings.Contains(string(cur), "3.2.0") || !strings.Contains(string(prev), "3.1.0") {
		t.Fatalf("podmiana: %q / %q", cur, prev)
	}

	// nowa wersja „nie wstaje”: guard.sh przy 4. starcie przywraca poprzednią
	g, _ := os.ReadFile("../../deploy/lxc/guard.sh")
	os.WriteFile(filepath.Join(dir, "guard.sh"), g, 0o755)
	for i := 1; i <= 4; i++ {
		if out, err := exec.Command("sh", filepath.Join(dir, "guard.sh")).CombinedOutput(); err != nil {
			t.Fatalf("guard: %v %s", err, out)
		}
	}
	cur, _ = os.ReadFile(filepath.Join(dir, "baldur"))
	if !strings.Contains(string(cur), "3.1.0") {
		t.Fatalf("po wycofaniu: %q", cur)
	}
	if note := Startup(time.Millisecond); !strings.Contains(note, "wrócił do poprzedniej") {
		t.Fatalf("komunikat: %q", note)
	}
}

func TestStartupAccepts(t *testing.T) {
	dir := setup(t)
	if _, err := Stage(pack(t, "baldur", "#!/bin/sh\necho Baldur 3.1.1\n"), "p.tar.gz", "3.1.0"); err != nil {
		t.Fatal(err)
	}
	if err := Apply(); err != nil {
		t.Fatal(err)
	}
	if note := Startup(10 * time.Millisecond); note != "" {
		t.Fatal(note)
	}
	time.Sleep(100 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(dir, pendingName)); err == nil {
		t.Fatal("znacznik po udanym starcie powinien zniknąć")
	}
}

func TestCompare(t *testing.T) {
	for _, c := range []struct {
		a, b string
		w    int
	}{{"3.1.0", "3.0.2", 1}, {"3.0.10", "3.0.9", 1}, {"3.1", "3.1.0", 0}, {"2.9.9", "3.0.0", -1}} {
		if g := Compare(c.a, c.b); g != c.w {
			t.Fatalf("%s vs %s = %d", c.a, c.b, g)
		}
	}
}

func TestChangesFromPackage(t *testing.T) {
	setup(t)
	md := "## 3.2.1 · 1.01.2027\n- jeszcze nowsza\n\n## 3.2.0 · 24.12.2026\n- nowość A\n- nowość B\n\n## 3.1.0 · 22.12.2026\n- stara\n"
	info, err := Stage(pack(t, "baldur-server-3.2.0/baldur", "#!/bin/sh\necho Baldur 3.2.0\n", "baldur-server-3.2.0/ZMIANY.md", md), "p.tar.gz", "3.1.0")
	if err != nil {
		t.Fatal(err)
	}
	if len(info.Changes) != 1 || info.Changes[0].Version != "3.2.0" || len(info.Changes[0].Items) != 2 || info.Changes[0].Date != "24.12.2026" {
		t.Fatalf("%+v", info.Changes)
	}
	// bez ZMIANY.md w paczce – pyta nowy program („baldur zmiany”)
	prog := "#!/bin/sh\nif [ \"$1\" = zmiany ]; then printf '## 3.2.0 · x\\n- z programu\\n'; else echo Baldur 3.2.0; fi\n"
	info, err = Stage(pack(t, "baldur", prog), "p.tar.gz", "3.1.0")
	if err != nil {
		t.Fatal(err)
	}
	if len(info.Changes) != 1 || info.Changes[0].Items[0] != "z programu" {
		t.Fatalf("z programu: %+v", info.Changes)
	}
}

func TestParseChangesGroups(t *testing.T) {
	c := ParseChanges("# X\n\n## 2.0.0 · d\n### New and changed\n- a\n\n### Fixes\n- b\n\n## 1.0.0 · d\n### Fixes\n- c\n", "1.0.0", "2.0.0")
	if len(c) != 1 || strings.Join(c[0].Items, "|") != "### New and changed|a|### Fixes|b" {
		t.Fatalf("%+v", c)
	}
}
