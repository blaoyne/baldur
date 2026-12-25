package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Notatka z „\n” i opis karty z „\n” muszą przejść przez każdą powłokę bez zmian, a zapytania iść równolegle.
func TestPveshCmdShells(t *testing.T) {
	dir := t.TempDir()
	fake := `#!/bin/sh
sleep 0.4
case "$2" in
*/config) printf '%s\n' '{"hostname":"web","description":"docker\n\ndruga \"linia\"\n","memory":512,"net0":"name=eth0,bridge=vmbr1,ip=dhcp","rootfs":"a:b,size=8G"}';;
*/status/current) printf '%s\n' '{"status":"running"}';;
*/network) printf '%s\n' '[{"iface":"eno1","type":"eth"},{"iface":"vmbr1","type":"bridge","comments":"eth1\n"},{"iface":"vmbr0","type":"bridge"}]';;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "pvesh"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	ran := 0
	for _, sh := range []string{"sh", "dash", "bash", "zsh"} {
		p, err := exec.LookPath(sh)
		if err != nil {
			continue
		}
		ran++
		c := exec.Command(p, "-c", pveshCmd(ctParts(101)[:3]))
		c.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"))
		t0 := time.Now()
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v %s", sh, err, out)
		}
		if d := time.Since(t0); d > 1100*time.Millisecond {
			t.Errorf("%s: %v – zapytania nie idą równolegle", sh, d)
		}
		o, err := parseCtOpts(101, strings.Split(string(out), "\n"))
		if err != nil {
			t.Fatalf("%s: %v", sh, err)
		}
		if o.Desc != "docker\n\ndruga \"linia\"" || !o.Running || o.HostCPUs < 1 || strings.Join(o.Bridges, ",") != "vmbr0,vmbr1" {
			t.Errorf("%s: %+v", sh, o)
		}
	}
	if ran == 0 {
		t.Skip("brak powłoki")
	}
}
