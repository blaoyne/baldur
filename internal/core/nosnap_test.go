package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/blaoyne/baldur/internal/remote"
)

// kontener na magazynie bez migawek: żadnej próby i żadnego ostrzeżenia; na LVM-thin próba jest
func TestNoSnapStorage(t *testing.T) {
	dir := t.TempDir()
	put := func(name, s string) {
		_ = os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	put("storage.cfg", "dir: dane\n\tpath /mnt/dane\n\tcontent rootdir\n\nlvmthin: cienki\n\tthinpool data\n\tvgname pve\n")
	put("lxc/101.conf", "arch: amd64\nmp0: /mnt/x,mp=/x\nrootfs: dane:101/vm-101-disk-0.raw,size=8G\n")
	put("lxc/102.conf", "mp0: /mnt/x,mp=/x\nrootfs: cienki:vm-102-disk-0,size=8G\n\n[stara]\nrootfs: dane:102/a.raw\n")
	put("pct", "#!/bin/bash\n[ \"$1\" = snapshot ] && echo PROBA\nexit 1\n")
	src, _, ok := strings.Cut(string(remote.Script), "\ncase \"$1\" in\n")
	if !ok {
		src = string(remote.Script)
	}
	put("f.sh", src+"\nct_snapshot \"$ID\"\n")
	for id, want := range map[string]string{"101": "bez migawki: dysk leży na magazynie dane", "102": "@w migawka się nie udała"} {
		c := exec.Command("bash", filepath.Join(dir, "f.sh"))
		c.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "BALDUR_PVE_ETC="+dir, "ID="+id)
		b, _ := c.CombinedOutput()
		if s := string(b); !strings.Contains(s, want) || strings.Contains(s, "PROBA") != (id == "102") {
			t.Fatalf("CT %s:\n%s", id, s)
		}
	}
}
