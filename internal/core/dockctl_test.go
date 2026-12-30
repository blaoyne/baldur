package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDockCtlScript(t *testing.T) {
	dir := t.TempDir()
	fake := `#!/bin/sh
echo "$*" >>` + dir + `/log
case "$1" in
inspect) [ "$6" = brak ] && { echo "Error: No such container: brak" >&2; exit 1; }; case "$5" in *ExitCode*) cat ` + dir + `/after ;; *) cat ` + dir + `/before ;; esac ;;
logs) echo "ostatnia linia" ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "docker"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "sleep"), []byte("#!/bin/sh\n"), 0o755)
	for _, c := range []struct{ name, act, before, after, want, called string }{
		{"kuma", "start", "exited", "running 0", "@st running 0", "start kuma"},
		{"kuma", "start", "paused", "running 0", "@st running 0", "unpause kuma"},
		{"kuma", "start", "exited", "exited 1", "@log ostatnia linia", "start kuma"},
		{"kuma", "stop", "running", "exited 0", "@st exited 0", "stop kuma"},
		{"kuma", "rm", "exited", "", "@st gone", "rm kuma"},
		{"kuma", "rm", "running", "", "@err kontener działa – najpierw go zatrzymaj", ""},
		{"brak", "start", "", "", "@err Error: No such container: brak", ""},
	} {
		os.Remove(dir + "/log")
		_ = os.WriteFile(dir+"/before", []byte(c.before), 0o644)
		_ = os.WriteFile(dir+"/after", []byte(c.after), 0o644)
		cmd := exec.Command("sh", "-c", dockCtlCmd(c.name, c.act))
		cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"))
		out, err := cmd.CombinedOutput()
		called, _ := os.ReadFile(dir + "/log")
		if err != nil || !strings.Contains(string(out), c.want) || c.called != "" && !strings.Contains("\n"+string(called), "\n"+c.called+"\n") {
			t.Fatalf("%+v: %v\n%s\nwywołania:\n%s", c, err, out, called)
		}
	}
}

func TestDockCtlArgs(t *testing.T) {
	a := &App{}
	for _, n := range []string{"", "-f", "a b", "a;reboot", "$(x)", "../x"} {
		if _, err := a.DockCtl("ct:101", n, "start"); err == nil {
			t.Fatalf("przyjęta nazwa %q", n)
		}
	}
	if _, err := a.DockCtl("ct:101", "kuma", "exec"); err == nil {
		t.Fatal("przyjęte nieznane działanie")
	}
}
