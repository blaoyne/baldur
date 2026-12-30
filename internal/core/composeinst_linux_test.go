package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// instalacja docker compose: 2.x z repozytorium, stare 1.x pominięte, a gdy już jest – nic do roboty
func TestComposeWork(t *testing.T) {
	script, _ := filepath.Abs("../remote/baldur.sh")
	run := func(cand, have string) (string, string) {
		dir := t.TempDir()
		put := func(n, s string) {
			if err := os.WriteFile(filepath.Join(dir, n), []byte("#!/bin/bash\n"+s), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		put("docker", `[ "$1" = compose ] && { [ -n "`+have+`" ] || [ -e "`+dir+`/ok" ]; exit; }; exit 0`)
		put("apt-cache", `for c in `+cand+`; do [ "${c%%=*}" = "$2" ] && echo "  Candidate: ${c#*=}"; done; exit 0`)
		put("apt-get", `case " $* " in *" -s "*) for a; do :; done; echo "Inst $a (2.40 repo [amd64])" ;; *" install "*) echo "$*" >>"`+dir+`/log"; touch "`+dir+`/ok" ;; esac; exit 0`)
		put("sudo", `[ "$1" = -n ] && shift; exec "$(basename "$1")" "${@:2}"`)
		put("curl", "exit 22")
		put("wget", "exit 1")
		c := exec.Command("bash", script, "work", "tool")
		c.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "TOOL=compose", "BALDUR_JOBDIR="+dir)
		b, _ := c.CombinedOutput()
		l, _ := os.ReadFile(filepath.Join(dir, "log"))
		return string(b), string(l)
	}
	if out, l := run("docker-compose=1.29.2-3 docker-compose-v2=2.40.3", ""); !strings.Contains(l, "docker-compose-v2") || !strings.Contains(out, "zainstalowane: docker-compose-v2") {
		t.Fatalf("v2: %s\n%s", out, l)
	}
	if out, l := run("docker-compose=1.29.2-3", ""); l != "" || !strings.Contains(out, "@! ") {
		t.Fatalf("1.x nie może się zainstalować: %s\n%s", out, l)
	}
	if out, l := run("docker-compose-v2=2.40.3", "1"); l != "" || !strings.Contains(out, "już jest") {
		t.Fatalf("już jest: %s\n%s", out, l)
	}
}
