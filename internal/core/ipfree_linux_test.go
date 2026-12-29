package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestFreeID(t *testing.T) {
	if n := freeID(104, map[string]string{"105": "x", "107": "y"}, map[int]bool{104: true, 106: true}); n != 108 {
		t.Fatalf("freeID = %d", n)
	}
	if n := freeID(120, nil, nil); n != 120 {
		t.Fatalf("freeID = %d", n)
	}
}

func TestIPCands(t *testing.T) {
	l, err := ipCands("10.0.0.170/24")
	if err != nil || l[0] != "10.0.0.170" || l[84] != "10.0.0.254" || l[85] != "10.0.0.2" || len(l) != 253 {
		t.Fatalf("%v %v", err, l)
	}
	if l, _ = ipCands("10.0.0.18/28"); l[len(l)-1] != "10.0.0.17" || l[12] != "10.0.0.30" || len(l) != 14 {
		t.Fatalf("/28: %v", l)
	}
	if _, err = ipCands("10.0.0.1"); err == nil {
		t.Fatal("bez maski ma być błąd")
	}
}

// polecenia z hosta na zastępczych pvesh, ping i ip
func TestHostFreeCommands(t *testing.T) {
	d := t.TempDir()
	put := func(n, s string) {
		if err := os.WriteFile(filepath.Join(d, n), []byte(s), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	put("ping", "#!/bin/sh\ncase $3 in *.172) exit 0 ;; esac\nexit 1\n")
	put("ip", "#!/bin/sh\ncase $3 in *.171) echo \"$3 dev vmbr0 lladdr aa:bb STALE\" ;; esac\n")
	put("101.conf", "net0: name=eth0,bridge=vmbr0,ip=10.0.0.170/24,type=veth\n")
	put("pvesh", `#!/bin/sh
case "$*" in
*"--content backup"*/content*|*/content*"--content backup"*) echo '[{"content":"backup","vmid":105,"volid":"pbs:backup/ct/105/x","verification":{"state":"ok"}},{"vmid":"117","ctime":17}, {"ctime":5, "vmid" : 105}]' ;;
*"--content backup"*) echo '[{"active":1,"storage":"pbs","type":"pbs"}]' ;;
*) echo '[]' ;;
esac
`)
	run := func(cmd string) string {
		c := exec.Command("sh", "-c", strings.ReplaceAll(cmd, "/etc/pve/lxc", d))
		c.Env = append(os.Environ(), "PATH="+d+":"+os.Getenv("PATH"))
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return string(out)
	}
	if o := run("LIST='10.0.0.170 10.0.0.171 10.0.0.172 10.0.0.173'\n" + ipFreeCmd); strings.TrimSpace(o) != "@free 10.0.0.173" {
		t.Fatalf("wolny adres: %q", o)
	}
	if o := run("LIST='10.0.0.170 10.0.0.171'\n" + ipFreeCmd); strings.TrimSpace(o) != "@none" {
		t.Fatalf("brak wolnego: %q", o)
	}
	o := run(createInfoCmd)
	if strings.Count(o, "@bak 105") != 1 || !strings.Contains(o, "@bak 117") {
		t.Fatalf("stare kopie: %q", o)
	}
}
