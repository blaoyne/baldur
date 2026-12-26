package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blaoyne/baldur/internal/remote"
)

func TestParsePools(t *testing.T) {
	l := parsePools(strings.Split(`szum powłoki
##lvs
  pve|data|twi-aotz--|1000|50.00|1.50|
  pve|vm-101-disk-0|Vwi-aotz--|800|25.00||data
  pve|vm-101-disk-1|Vwi-aotz--|100|10.00||data
  pve|vm-1001-disk-0|Vwi-aotz--|400|50.00||data
  pve|vm-77-disk-0|Vwi---tz--|100|40.00||data
  pve|snap_vm-101-disk-0_a|Vri---tz-k|800|20.00||data
  pve|root|-wi-ao----|500|||
##sto
local-lvm|thinpool|data
local-lvm|vgname|pve
##vm
/etc/pve/lxc/101.conf|media
/etc/pve/qemu-server/1001.conf|haos
##end`, "\n"))
	if len(l) != 1 {
		t.Fatalf("%+v", l)
	}
	p := l[0]
	if p.Name != "local-lvm" || p.Dev != "pve/data" || p.Used != 500 || p.NSnap != 1 || p.Snaps != 500-200-10-200-40 || len(p.VMs) != 3 {
		t.Fatalf("%+v", p)
	}
	if a := p.VMs[0]; a.ID != "101" || a.Used != 210 || a.Size != 900 || len(a.Vols) != 2 || a.Kind != "CT" || a.Name != "media" {
		t.Fatalf("%+v", a)
	}
	if o := p.VMs[2]; o.Kind != "" || o.Name != "vm-77-disk-0" {
		t.Fatalf("dysk bez maszyny: %+v", o)
	}
	if got := parsePools(nil); got == nil || len(got) != 0 {
		t.Fatal("bez LVM ma być pusta lista")
	}
}

// trim na udawanym hoście: plik .raw z dziurą, którą robi udawany „pct fstrim”
func TestTrimScript(t *testing.T) {
	dir := t.TempDir()
	raw := filepath.Join(dir, "vm-101-disk-0.raw")
	put := func(name, s string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	put("pct", `#!/bin/bash
case "$1" in
config) echo "hostname: media"; echo "rootfs: pve-store:101/vm-101-disk-0.raw,size=4T"; echo "mp0: /mnt/x,mp=/x"; echo "mp1: zfs:subvol-1,mp=/z,size=1G";;
status) echo "status: ${ST:-running}";;
exec) echo "Filesystem 1024-blocks Used Available Capacity Mounted on"; echo "/dev/loop0 4000000 1000000 3000000 25% /";;
fstrim) [ -n "$BAD" ] && { echo "fstrim: Operation not permitted" >&2; exit 5; }; echo po > "`+dir+`/stan"; echo "/var/lib/lxc/101/rootfs/: 3 GiB (3 bytes) trimmed";;
esac`)
	put("pvesm", `#!/bin/bash
[ "$2" = zfs:subvol-1 ] && echo /tank/subvol-1 || echo `+raw)
	put("stat", `#!/bin/bash
[ -f "`+dir+`/stan" ] && echo "2050000 512" || echo "20000000 512"`)
	put("sync", "#!/bin/bash\n")
	put("vm-101-disk-0.raw", "x")
	put("b.sh", string(remote.Script))
	run := func(mode string, env ...string) string {
		c := exec.CommandContext(context.Background(), "bash", filepath.Join(dir, "b.sh"), "run", mode, "ct:101")
		c.Env = append(append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "TOOL=trim", "BALDUR_TRIM_WAIT=0", "BALDUR_PVE_ETC="+dir, "BALDUR_JOBDIR="+dir), env...)
		b, _ := c.CombinedOutput()
		return string(b)
	}
	has := func(out string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(out, w) {
				t.Fatalf("brak %q w:\n%s", w, out)
			}
		}
	}
	out := run("toolplan")
	has(out, "@= free 9216000000", "@: /: w kontenerze 1.0 GB, na hoście 10 GB")
	if strings.Contains(out, "fstrim") {
		t.Fatal("plan uruchomił fstrim")
	}
	has(run("tool", "BAD=1"), "@! fstrim się nie udał (kod 5)", "Operation not permitted")
	has(run("tool", "ST=stopped"), "@= skipped zatrzymany")
	has(run("tool"), "@= trimmed 9190400000", "@= note gotowe – odzyskane 9.2 GB", "@end 0")
	has(run("toolplan"), "@= free 0")
}
