package core

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/blaoyne/baldur/internal/remote"
)

// aliveEnv – host, na którym systemd nie odpowiada (jak w chwili podmiany pakietu systemd); zadanie to zwykły proces
func aliveEnv(t *testing.T) (dir string, run func(args ...string) *exec.Cmd, job func(sec int) *exec.Cmd) {
	t.Helper()
	dir = t.TempDir()
	bin, jobs := filepath.Join(dir, "bin"), filepath.Join(dir, "jobs")
	for _, d := range []string{bin, filepath.Join(jobs, ".lock-self")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	put := func(p, s string) {
		if err := os.WriteFile(p, []byte(s), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	put(filepath.Join(bin, "systemctl"), "#!/bin/sh\necho 'Failed to connect to bus' >&2\nexit 1\n")
	put(filepath.Join(dir, "baldur.sh"), string(remote.Script))
	// bez roota skrypt woła sudo, a prawdziwe sudo (np. na GitHubie, bez hasła) ominęłoby podstawiony apt-get
	put(filepath.Join(bin, "sudo"), "#!/bin/sh\nwhile [ \"${1#-}\" != \"$1\" ]; do shift; done\nc=\"$(dirname \"$0\")/$(basename \"$1\")\"; shift\n[ -x \"$c\" ] || exit 1\nexec \"$c\" \"$@\"\n")
	// w środku zadania: „apt-get” trwa tyle, ile ma trwać
	put(filepath.Join(bin, "apt-get"), "#!/bin/sh\nsleep \"${JOBSEC:-0}\"\nexit 0\n")
	put(filepath.Join(jobs, "z1.meta"), fmt.Sprintf("mode=upgrade\ntargets=self\nstart=%d\nhow=unit:baldur-self\n", time.Now().Unix()-60))
	put(filepath.Join(jobs, "z1.log"), "")
	put(filepath.Join(jobs, ".lock-self", "id"), "z1\n")
	env := append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "HOME="+dir, "BALDUR_JOBDIR="+jobs)
	run = func(args ...string) *exec.Cmd {
		c := exec.Command("bash", append([]string{filepath.Join(dir, "baldur.sh")}, args...)...)
		c.Env = env
		return c
	}
	job = func(sec int) *exec.Cmd {
		c := run("job", "z1", "tool", "self")
		c.Env = append(c.Env, "JOBSEC="+fmt.Sprint(sec), "TOOL=clean")
		c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = syscall.Kill(-c.Process.Pid, syscall.SIGKILL) })
		go func() { _ = c.Wait() }()
		time.Sleep(300 * time.Millisecond)
		return c
	}
	return dir, run, job
}

func TestJobSurvivesSystemdOutage(t *testing.T) {
	dir, run, job := aliveEnv(t)
	job(10)
	out, _ := run("running", "self").CombinedOutput()
	if !strings.Contains(string(out), "@= job z1") {
		t.Fatalf("żywe zadanie nie blokuje następnego: %s", out)
	}
	// zadanie zaczęte starszym Baldurem nie ma zapisanego PID-u – też musi się znaleźć
	mf := filepath.Join(dir, "jobs", "z1.meta")
	meta, _ := os.ReadFile(mf)
	i := strings.Index(string(meta), "proc=")
	if i < 0 {
		t.Fatalf("brak PID-u w opisie zadania: %s", meta)
	}
	_ = os.WriteFile(mf, meta[:i], 0o644)
	if out, _ = run("running", "self").CombinedOutput(); !strings.Contains(string(out), "@= job z1") {
		t.Fatalf("zadanie bez PID-u uznane za martwe: %s", out)
	}
	// PID zajęty przez inny proces nie udaje zadania, a samo zadanie dalej się liczy
	_ = os.WriteFile(mf, append(meta[:i:i], []byte(fmt.Sprintf("proc=%d 1\n", os.Getpid()))...), 0o644)
	t0 := time.Now()
	out, _ = run("attach", "z1", "1").CombinedOutput()
	rc, _ := os.ReadFile(filepath.Join(dir, "jobs", "z1.rc"))
	if strings.Contains(string(out), "zostało przerwane") || strings.TrimSpace(string(rc)) == "137" || strings.TrimSpace(string(rc)) == "" || strings.Count(string(out), "@end") != 1 {
		t.Fatalf("po %v, rc=%s:\n%s", time.Since(t0), rc, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "jobs", ".lock-self")); err == nil {
		t.Fatal("po końcu zadania blokada została")
	}
}

func TestJobKilledIsReported(t *testing.T) {
	dir, run, job := aliveEnv(t)
	c := job(60)
	_ = syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
	// po zadaniu zostaje sam PID, a dostał go już ktoś inny
	f, _ := os.OpenFile(filepath.Join(dir, "jobs", "z1.meta"), os.O_APPEND|os.O_WRONLY, 0)
	_, _ = fmt.Fprintf(f, "proc=%d 1\n", os.Getpid())
	_ = f.Close()
	out, _ := run("attach", "z1", "1").CombinedOutput()
	rc, _ := os.ReadFile(filepath.Join(dir, "jobs", "z1.rc"))
	if !strings.Contains(string(out), "zostało przerwane") || strings.TrimSpace(string(rc)) != "137" {
		t.Fatalf("rc=%s:\n%s", rc, out)
	}
	if out, _ = run("running", "self").CombinedOutput(); strings.Contains(string(out), "@= job") {
		t.Fatalf("zabite zadanie dalej blokuje: %s", out)
	}
}
