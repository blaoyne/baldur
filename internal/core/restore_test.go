package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const fakePve = `#!/bin/bash
n=$(basename "$0"); echo "$n $*" >> "$FD/log"; e=$BALDUR_PVE_ETC/lxc
case "$n" in
systemd-run) for x; do last=$x; done; touch "$FD/active"; ( sh "$last"; rm -f "$FD/active" ) >/dev/null 2>&1 & exit 0 ;;
systemctl) [ -e "$FD/active" ]; exit ;;
vzdump) [ ! -e "$FD/novz" ] && echo "INFO: ok"; exit ;;
pvesh) case "$*" in *nextid*) echo '"120"' ;; *) echo '[{"storage":"lvm","type":"lvmthin"},{"storage":"dir","type":"dir"}]' ;; esac ;;
pvesm) [ -e "$FD/noarch" ] && { echo "error: archive not found" >&2; exit 2; }; cat "$FD/bk.conf" ;;
pct) case "$1" in
  status) echo "status: $(cat "$FD/$2.st" 2>/dev/null || echo stopped)" ;;
  shutdown) echo stopped > "$FD/$2.st" ;;
  start) echo running > "$FD/$2.st" ;;
  config) cat "$e/$2.conf" ;;
  set) id=$2; k=${3#--}; if [ "$k" = delete ]; then sed -i "/^$4: /d" "$e/$id.conf"; else sed -i "/^$k: /d" "$e/$id.conf"; echo "$k: $4" >> "$e/$id.conf"; fi ;;
  destroy) [ -e "$FD/bad" ] && { echo "lvremove failed"; exit 5; }; echo "  Logical volume removed"; rm -f "$e/$2.conf" ;;
  restore) [ -e "$FD/bad" ] && { echo "unable to restore: broken archive"; exit 25; }; sleep 0.3; echo "extracting..."; sleep "${SLOW:-0}"; cp "$FD/bk.conf" "$e/$2.conf"; echo "Total bytes read" ;;
  esac ;;
esac
`

const bkConf = "#opis: x\narch: amd64\nhostname: git\nmp0: /mnt/nas,mp=/dane\nmp1: lvm:vm-105-disk-1,mp=/cache,size=5G\nnet0: name=eth0,bridge=vmbr0,hwaddr=BC:24:11:00:00:01,ip=192.0.2.5/24,type=veth\nrootfs: lvm:vm-105-disk-0,size=8G\nlxc.mount.entry: /a b none bind 0 0\n"

const vol105 = "pbs:backup/ct/105/2026-12-28T00:01:29Z"

type cutRun struct {
	localRun
	cuts int
}

func (r *cutRun) Run(ctx context.Context, spec, cmd string, in []byte, on func(string)) (int, error) {
	if r.cuts > 0 && strings.Contains(string(in), `n=$2`) && strings.Contains(string(in), "wc -l") {
		r.cuts--
		return -1, errors.New("ssh: connection lost")
	}
	return r.localRun.Run(ctx, spec, cmd, in, on)
}

func restoreEnv(t *testing.T) (*App, *cutRun, string) {
	d := t.TempDir()
	for _, n := range []string{"systemd-run", "systemctl", "vzdump", "pvesh", "pvesm", "pct"} {
		_ = os.WriteFile(filepath.Join(d, n), []byte(fakePve), 0o755)
	}
	_ = os.MkdirAll(filepath.Join(d, "etc", "lxc"), 0o755)
	_ = os.WriteFile(filepath.Join(d, "bk.conf"), []byte(bkConf), 0o644)
	_ = os.WriteFile(filepath.Join(d, "105.st"), []byte("running\n"), 0o644)
	_ = os.WriteFile(filepath.Join(d, "etc", "lxc", "105.conf"), []byte("hostname: git\nmp0: /mnt/nas,mp=/dane\nnet0: name=eth0,ip=192.0.2.5/24\nrootfs: lvm:vm-105-disk-0,size=8G\n\n[snap1]\nhostname: stary\n"), 0o644)
	r := &cutRun{}
	r.env = []string{"FD=" + d, "BALDUR_PVE_ETC=" + d + "/etc", "BALDUR_RUN=" + d, "PATH=" + d + ":" + os.Getenv("PATH")}
	old := restoreRetry
	restoreRetry = 50 * time.Millisecond
	t.Cleanup(func() { restoreRetry = old })
	return testApp(t, r), r, d
}

func (r *cutRun) calls(d string) string {
	b, _ := os.ReadFile(filepath.Join(d, "log"))
	return string(b)
}

func doneJob(t *testing.T, a *App) *Job {
	t.Helper()
	for i := 0; i < 400; i++ {
		a.mu.Lock()
		j := a.job
		run := j == nil || j.Running
		a.mu.Unlock()
		if !run {
			return j
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("zadanie się nie kończy")
	return nil
}

func TestRestoreInfo(t *testing.T) {
	a, _, d := restoreEnv(t)
	r, err := a.RestoreInfo(105, vol105)
	if err != nil {
		t.Fatal(err)
	}
	if r.NextID != 120 || r.Name != "git" || r.Disk != "8G" || r.Storage != "lvm" || !r.Running || r.Snaps != 1 || r.Deny != "" ||
		strings.Join(r.Binds, "") != "/mnt/nas → /dane" || strings.Join(r.Skipped, "") != "/cache" || len(r.Storages) != 2 {
		t.Fatalf("%+v", r)
	}
	// dysk, którego nie ma w kopii: Proxmox by go skasował
	for _, x := range []string{"mp1: lvm:vm-105-disk-1,mp=/cache,size=5G", "mp5: lvm:vm-105-disk-9,mp=/nowe,size=5G", "protection: 1", "lock: backup", "template: 1"} {
		_ = os.WriteFile(filepath.Join(d, "etc", "lxc", "105.conf"), []byte("hostname: git\nrootfs: lvm:vm-105-disk-0\n"+x+"\n"), 0o644)
		if r, err := a.RestoreInfo(105, vol105); err != nil || r.Deny == "" {
			t.Fatal(x, r, err)
		}
		if err := a.Restore(RestoreReq{ID: 105, Volid: vol105, Replace: true, Confirm: "git"}); err == nil {
			t.Fatal("poszło mimo:", x)
		}
	}
	t.Setenv("BALDUR_SELF", "git")
	_ = os.WriteFile(filepath.Join(d, "etc", "lxc", "105.conf"), []byte("hostname: git\nrootfs: lvm:vm-105-disk-0\n"), 0o644)
	if r, _ := a.RestoreInfo(105, vol105); r == nil || !strings.Contains(r.Deny, "Baldur") {
		t.Fatal("własny kontener")
	}
	_ = os.Remove(filepath.Join(d, "etc", "lxc", "105.conf"))
	if r, _ := a.RestoreInfo(105, vol105); r == nil || r.Exists || r.Deny == "" {
		t.Fatal("skasowany kontener")
	}
	for _, v := range []string{"pbs:backup/ct/106/2026-12-28T00:01:29Z", "pbs:backup/vm/105/2026-12-28T00:01:29Z", "pbs:backup/ct/105/../../x", "x; id", ""} {
		if _, err := a.RestoreInfo(105, v); err == nil {
			t.Fatal(v)
		}
	}
	_ = os.WriteFile(filepath.Join(d, "noarch"), nil, 0o644)
	if _, err := a.RestoreInfo(105, vol105); err == nil || !strings.Contains(err.Error(), "archive not found") {
		t.Fatal(err)
	}
}

func TestRestoreNew(t *testing.T) {
	a, r, d := restoreEnv(t)
	for _, p := range []RestoreReq{{NewID: 105, Name: "x", Storage: "lvm"}, {NewID: 50, Name: "x", Storage: "lvm"}, {NewID: 120, Name: "a b", Storage: "lvm"}, {NewID: 120, Name: "x", Storage: "inny"}} {
		p.ID, p.Volid = 105, vol105
		if a.Restore(p) == nil {
			t.Fatal(p)
		}
	}
	r.cuts = 3 // zerwane SSH w trakcie: przywracanie idzie dalej, Baldur wraca do przebiegu
	if err := a.Restore(RestoreReq{ID: 105, Volid: vol105, NewID: 120, Name: "git-kopia", Storage: "dir"}); err != nil {
		t.Fatal(err)
	}
	j := doneJob(t, a)
	b, _ := os.ReadFile(filepath.Join(d, "etc", "lxc", "120.conf"))
	c := string(b)
	if !j.Ok || !strings.Contains(c, "link_down=1") || strings.Contains(c, "/mnt/nas") || strings.Contains(c, "lxc.mount") || !strings.Contains(c, "mp1: ") {
		t.Fatal(j.Result, c, j.Queue[0].Log)
	}
	l := r.calls(d)
	if !strings.Contains(l, "pct restore 120 "+vol105+" --storage dir --unique 1 --hostname git-kopia --onboot 0") || strings.Contains(l, "--force") || strings.Contains(l, "pct shutdown") || strings.Contains(l, "vzdump") || strings.Contains(l, "pct start") {
		t.Fatal(l)
	}
	if n := j.Queue[0].Steps; len(n) != 2 || n[1].State != "ok" {
		t.Fatal(n)
	}
	if _, err := os.Stat(filepath.Join(d, "baldur-przywroc-120")); err == nil {
		t.Fatal("zostały pliki po przywracaniu")
	}
	// karta: ten sam adres ma działający oryginał
	if err := a.NetLink(120, 0); err == nil || !strings.Contains(err.Error(), "192.0.2.5") {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(d, "105.st"), []byte("stopped\n"), 0o644)
	if err := a.NetLink(120, 0); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(d, "etc", "lxc", "120.conf")); strings.Contains(string(b), "link_down") || !strings.Contains(string(b), "ip=192.0.2.5/24") {
		t.Fatal(string(b))
	}
}

func TestRestoreReplace(t *testing.T) {
	a, r, d := restoreEnv(t)
	p := RestoreReq{ID: 105, Volid: vol105, Replace: true, Backup: true, Confirm: "inny"}
	if a.Restore(p) == nil {
		t.Fatal("bez potwierdzenia")
	}
	p.Confirm = "git"
	_ = os.WriteFile(filepath.Join(d, "novz"), nil, 0o644)
	if err := a.Restore(p); err != nil {
		t.Fatal(err)
	}
	if j := doneJob(t, a); j.Ok || strings.Contains(r.calls(d), "pct restore") || strings.Contains(r.calls(d), "pct shutdown") {
		t.Fatal("ruszyło mimo nieudanej kopii", j.Result)
	}
	_ = os.Remove(filepath.Join(d, "novz"))
	if err := a.Restore(p); err != nil {
		t.Fatal(err)
	}
	j := doneJob(t, a)
	l := r.calls(d)
	i1, i2, i3, i4 := strings.LastIndex(l, "vzdump 105 --storage pbs"), strings.Index(l, "pct shutdown 105"), strings.Index(l, "pct restore 105 "+vol105+" --force 1 --storage lvm"), strings.Index(l, "pct start 105")
	if !j.Ok || i1 < 0 || i1 > i2 || i2 > i3 || i3 > i4 {
		t.Fatal(j.Result, l)
	}
	_ = os.WriteFile(filepath.Join(d, "bad"), nil, 0o644)
	_ = os.WriteFile(filepath.Join(d, "etc", "lxc", "105.conf"), []byte("hostname: git\nrootfs: lvm:vm-105-disk-0\n"), 0o644)
	if err := a.Restore(p); err != nil {
		t.Fatal(err)
	}
	if j := doneJob(t, a); j.Ok || !strings.Contains(j.Result, "nieudane") || !strings.Contains(strings.Join(j.Queue[0].Log, "\n"), "broken archive") {
		t.Fatal(j.Result, j.Queue[0].Log)
	}
}

// systemd milczy przez całe przywracanie (np. jego własna aktualizacja): przebieg trwa, wynik jest prawdziwy
func TestRestoreSystemdOutage(t *testing.T) {
	a, r, d := restoreEnv(t)
	_ = os.WriteFile(filepath.Join(d, "systemctl"), []byte("#!/bin/sh\nexit 1\n"), 0o755)
	r.env = append(r.env, "SLOW=7")
	if err := a.Restore(RestoreReq{ID: 105, Volid: vol105, NewID: 120, Name: "git-kopia", Storage: "dir"}); err != nil {
		t.Fatal(err)
	}
	j := doneJob(t, a)
	if !j.Ok || strings.Contains(strings.Join(j.Lines, "\n"), "przerwane na hoście") {
		t.Fatal(j.Result, j.Lines)
	}
}

func TestDestroy(t *testing.T) {
	a, r, d := restoreEnv(t)
	_ = os.WriteFile(filepath.Join(d, "etc", "jobs.cfg"), []byte("vzdump: backup-a\n\tvmid 101,105,107\n\nvzdump: backup-b\n\tvmid 1050\n"), 0o644)
	i, err := a.DestroyInfo(105)
	if err != nil || i.Deny != "najpierw wyłącz kontener" || i.Jobs != 1 || i.Snaps != 1 || strings.Join(i.Disks, "|") != "/ · 8G" || strings.Join(i.Binds, "|") != "/mnt/nas" {
		t.Fatalf("%+v %v", i, err)
	}
	if err := a.Destroy(105, "git", false); err == nil {
		t.Fatal("usunięty w trakcie działania")
	}
	_ = os.WriteFile(filepath.Join(d, "105.st"), []byte("stopped\n"), 0o644)
	if err := a.Destroy(105, "gti", false); err == nil {
		t.Fatal("zła nazwa")
	}
	t.Setenv("BALDUR_SELF", "git")
	if err := a.Destroy(105, "git", false); err == nil {
		t.Fatal("Baldur usunął sam siebie")
	}
	t.Setenv("BALDUR_SELF", "inny")
	// nieudana kopia: kontener zostaje
	_ = os.WriteFile(filepath.Join(d, "novz"), nil, 0o644)
	if err := a.Destroy(105, "git", true); err != nil {
		t.Fatal(err)
	}
	if j := doneJob(t, a); j.Ok || strings.Contains(r.calls(d), "pct destroy") {
		t.Fatal(j.Result, r.calls(d))
	}
	_ = os.Remove(filepath.Join(d, "novz"))
	// Proxmox odmówił
	_ = os.WriteFile(filepath.Join(d, "bad"), nil, 0o644)
	_ = a.Destroy(105, "git", false)
	if j := doneJob(t, a); j.Ok {
		t.Fatal(j.Result)
	}
	_ = os.Remove(filepath.Join(d, "bad"))
	k := MachineKey("CT", a.Config().Pve, "105")
	a.mu.Lock()
	a.last = []*Machine{{Key: k, Kind: "CT", ID: "105"}, {Key: "inna"}}
	a.mu.Unlock()
	if err := a.Destroy(105, " Git ", true); err != nil {
		t.Fatal(err)
	}
	if j := doneJob(t, a); !j.Ok || !strings.Contains(r.calls(d), "pct destroy 105 --purge 1") {
		t.Fatal(j.Result, r.calls(d))
	}
	for _, m := range a.Machines() {
		if m.Key == k {
			t.Fatal("usunięty kontener został na liście")
		}
	}
	if _, err := a.DestroyInfo(105); err == nil {
		t.Fatal("dalej jest")
	}
}
