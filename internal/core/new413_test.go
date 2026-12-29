package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// localRun – wykonuje polecenia na tej maszynie; „pct exec N -- ” znika
type localRun struct {
	localRunner
	env []string
	log []string
	pct func(string) (int, string)
}

func (r *localRun) Run(ctx context.Context, spec, cmd string, in []byte, on func(string)) (int, error) {
	r.mu.Lock()
	r.log = append(r.log, cmd)
	r.mu.Unlock()
	if r.pct != nil {
		if c, o := r.pct(cmd); c >= 0 {
			for _, l := range strings.Split(o, "\n") {
				on(l)
			}
			return c, nil
		}
	}
	if strings.HasPrefix(cmd, "pct exec ") {
		_, cmd, _ = strings.Cut(cmd, " -- ")
	}
	c := exec.CommandContext(ctx, "bash", "-c", cmd)
	c.Env = append(os.Environ(), r.env...)
	c.Stdin = strings.NewReader(string(in))
	b, err := c.CombinedOutput()
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		if on != nil {
			on(l)
		}
	}
	if x, ok := err.(*exec.ExitError); ok {
		return x.ExitCode(), nil
	}
	return 0, err
}

func TestPut(t *testing.T) {
	a := testApp(t, &localRun{})
	d := t.TempDir()
	up := func(name, body string, over bool, mode string) (map[string]any, error) {
		r, err := a.PutStart("ct:101", d, name, int64(len(body)), over, mode, "")
		if err != nil || r["exists"] != nil {
			return r, err
		}
		id := r["id"].(string)
		for i := 0; i < len(body); i += 5 {
			if err := a.PutChunk(id, int64(i), []byte(body[i:min(len(body), i+5)])); err != nil {
				return nil, err
			}
		}
		return r, a.PutEnd(id, false)
	}
	name := "plik 'x' $(id).txt"
	if _, err := up(name, "ala ma kota\n\x00\xff", false, "755"); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(d, name)
	if b, _ := os.ReadFile(f); string(b) != "ala ma kota\n\x00\xff" {
		t.Fatalf("%q", b)
	}
	if s, _ := os.Stat(f); s.Mode().Perm() != 0o755 {
		t.Fatal(s.Mode())
	}
	if r, err := up(name, "b", false, ""); err != nil || r["exists"] != true {
		t.Fatal(r, err)
	}
	if _, err := up(name, "nowe", true, ""); err != nil {
		t.Fatal(err)
	}
	if s, _ := os.Stat(f); s.Mode().Perm() != 0o755 { // nadpisany zachowuje prawa
		t.Fatal(s.Mode())
	}
	if _, err := up("pusty", "", false, ""); err != nil {
		t.Fatal(err)
	}
	r, err := a.PutStart("ct:101", d, "z", 10, false, "", "")
	if err != nil {
		t.Fatal(err)
	}
	id := r["id"].(string)
	if a.PutChunk(id, 0, []byte("12345")) != nil || a.PutChunk(id, 0, []byte("12345")) == nil || a.PutChunk(id, 5, []byte("1234567")) == nil {
		t.Fatal("kolejność albo rozmiar")
	}
	if a.PutEnd(id, true) != nil {
		t.Fatal("przerwanie")
	}
	if l, _ := os.ReadDir(d); len(l) != 2 {
		t.Fatal("zostały śmieci", l)
	}
	for _, x := range [][3]string{{"../a", d, ""}, {"a", "root", ""}, {"a", d + "/brak", ""}, {"", d, ""}, {"a", d, "x;id"}, {"a", d, "nikogotuniema"}} {
		if _, err := a.PutStart("ct:101", x[1], x[0], 1, false, "", x[2]); err == nil {
			t.Fatal(x)
		}
	}
	if _, err := a.PutStart("ct:101", d, "a", 1<<60, false, "", ""); err == nil {
		t.Fatal("miejsce")
	}
	if _, err := a.PutStart("host:obcy", d, "a", 1, false, "", ""); err == nil {
		t.Fatal("obca maszyna")
	}
}

const fakeDocker = `#!/bin/bash
echo "$*" >> "$FD/log"
case "$1 $2" in "compose version") exit 0 ;; esac
if [ "$1" = compose ]; then
  while [ $# -gt 0 ]; do case "$1" in ps) shift; [ "$1" = -aq ] && shift; [ $# -gt 0 ] || set -- web db vpn klient; for s in "$@"; do cat "$FD/$s.id"; done; exit ;; pull) [ ! -e "$FD/nopull" ]; exit ;; up) shift 3; for s in "$@"; do [ "$s" = --force-recreate ] || echo "$s-new" > "$FD/$s.id"; done; exit ;; logs) echo "log: padło"; exit ;; esac; shift; done
fi
if [ "$1" = inspect ]; then
  i=$4; s=${i%-*}
  case "$3" in *NetworkMode*) [ "$s" = klient ] && echo "container:vpn-old" || echo siec ;; *service*) echo "$s" ;; *State*) if [ -e "$FD/bad" ]; then echo "restarting "; else echo "running healthy"; fi ;; *Image*) echo "img-$i" ;; esac
fi
`

func TestDockUp(t *testing.T) {
	d := t.TempDir()
	_ = os.WriteFile(filepath.Join(d, "docker"), []byte(fakeDocker), 0o755)
	for _, s := range []string{"web", "db", "vpn", "klient"} {
		_ = os.WriteFile(filepath.Join(d, s+".id"), []byte(s+"-old\n"), 0o644)
	}
	run := &localRun{env: []string{"FD=" + d, "BALDUR_TRIES=8", "BALDUR_WAIT=0"}}
	run.pct = func(c string) (int, string) {
		if strings.HasPrefix(c, "pct snapshot") {
			return 1, "snapshot feature is not available"
		}
		if strings.HasPrefix(c, "vzdump") {
			return 0, "INFO: ok"
		}
		return -1, ""
	}
	a := testApp(t, run)
	a.cfg.BackupSto = "pbs"
	old := dockPath
	dockPath = d + ":"
	defer func() { dockPath = old }()
	key := "CT|x|101"
	a.last = []*Machine{{Key: key, Kind: "CT", ID: "101", Name: "media"}}
	img := func(n string) DockImg {
		return DockImg{Name: n, Svc: n, State: "new", Up: true, Proj: "p", Dir: d, Files: d + "/docker-compose.yml"}
	}
	a.img.loaded = true
	set := func() { a.img.By = map[string][]DockImg{key: {img("web"), img("vpn"), img("db")}} }
	wait := func() *Job {
		for i := 0; i < 400 && a.Busy(); i++ {
			time.Sleep(25 * time.Millisecond)
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.job
	}
	set()
	if err := a.DockUp(map[string][]string{key: {"web", "vpn"}}, true); err != nil {
		t.Fatal(err)
	}
	j := wait()
	b, _ := os.ReadFile(filepath.Join(d, "log"))
	if !j.Ok || j.Queue[0].State != "ok" || !strings.Contains(string(b), "pull web vpn\n") || !strings.Contains(string(b), "--force-recreate klient") || strings.Contains(string(b), "pull web vpn db") || !strings.Contains(string(b), "image rm img-web-old") {
		t.Fatalf("%+v\n%+v\n%s", j, j.Queue[0], b)
	}
	if st := a.img.By[key]; st[0].State != "ok" || st[2].State != "new" {
		t.Fatal(st)
	}
	set()
	_ = os.WriteFile(filepath.Join(d, "bad"), nil, 0o644)
	_ = a.DockUp(map[string][]string{key: {"web"}}, false)
	if j = wait(); j.Ok || !strings.Contains(j.Queue[0].Note, "nie wstało po aktualizacji: web") {
		t.Fatalf("%+v", j.Queue[0])
	}
	_ = os.WriteFile(filepath.Join(d, "nopull"), nil, 0o644)
	_ = a.DockUp(map[string][]string{key: {"web"}}, false)
	if j = wait(); j.Ok || !strings.Contains(j.Queue[0].Note, "nic nie zostało zmienione") {
		t.Fatalf("%+v", j.Queue[0])
	}
	// okno serwisowe: bazy tylko na wyraźne życzenie
	set()
	a.img.By[key][2].Keep = true
	a.win.load()
	a.win.Docker, a.win.Keys = true, []string{key}
	a.win.DockSet = map[string]bool{key + " vpn": false}
	if s := a.winDockSelLocked(); len(s[key]) != 1 || s[key][0] != "web" {
		t.Fatal(s)
	}
}

func TestWinDockReport(t *testing.T) {
	r := winReport(nil, nil, nil, "")
	r.addDocker(nil, &Job{Queue: []*QItem{{Key: "a", Name: "media", State: "ok", Note: "web"}, {Key: "b", Name: "git", State: "err", Note: "x"}}})
	if !r.Bad || !strings.Contains(r.Title, "zaktualizowano 1") || !strings.Contains(r.Body, "obrazy na media: web") {
		t.Fatalf("%+v", r)
	}
}

func TestParseImagesCompose(t *testing.T) {
	l, _ := parseImages([]string{"C|/web|nginx:1|sha256:1|/opt/a|a|web|/opt/a/docker-compose.yml|", "C|/luzny|nginx:1|sha256:1||||||", "C|/stos|postgres:17|sha256:1|/data/compose/3|stos|db|/data/compose/3/docker-compose.yml|", "F|/opt/a/docker-compose.yml"})
	if len(l) != 3 || !l[0].Up || l[1].Up || l[2].Up || !l[2].Keep || l[0].Keep {
		t.Fatalf("%+v", l)
	}
}

func TestSmartParse(t *testing.T) {
	r, err := parseSmart([]string{"@d sda 1000215216 0 Samsung SSD 860",
		`@j {"model_name":"Samsung SSD 860 EVO","serial_number":"S1","smart_status":{"passed":true},"temperature":{"current":31},"power_on_time":{"hours":100},"ata_smart_attributes":{"table":[{"id":5,"name":"Reallocated_Sector_Ct","value":100,"raw":{"value":0,"string":"0"}},{"id":177,"name":"Wear_Leveling_Count","value":93,"raw":{"value":90,"string":"90"}},{"id":241,"name":"Total_LBAs_Written","value":99,"raw":{"value":2000000000,"string":"2000000000"}}]}}`,
		"@d sdb 7814037168 1 WDC", `@j {"smart_status":{"passed":true},"ata_smart_attributes":{"table":[{"id":197,"name":"Current_Pending_Sector","value":200,"raw":{"value":8,"string":"8"}}]}}`,
		"@d nvme0n1 976773168 0 X", `@j {"smart_status":{"passed":false},"nvme_smart_health_information_log":{"critical_warning":4,"available_spare":3,"available_spare_threshold":10,"percentage_used":101,"data_units_written":1000,"media_errors":2}}`,
		"@d sdc 7814037168 1 Spi", `@j {"smartctl":{"messages":[{"string":"Device is in STANDBY mode, exit(2)"}],"exit_status":2}}`,
		"@d mmcblk0 122142720 0 BIWIN", "@life 0x02 0x01 0x01", "@end"})
	if err != nil || len(r.Disks) != 5 {
		t.Fatal(r, err)
	}
	d := r.Disks
	if d[0].State != "ok" || d[0].Wear != 7 || d[0].Written != 1024000000000 || d[1].State != "warn" || d[1].Kind != "HDD" || d[2].State != "bad" || d[3].State != "sleep" || d[4].Wear != 20 || d[4].State != "ok" {
		t.Fatalf("%+v", d)
	}
	if _, err := parseSmart([]string{"@d sda 1 0"}); err == nil {
		t.Fatal("ucięty wynik")
	}
	if c := exec.Command("bash", "-n", "-c", smartCmd).Run(); c != nil {
		t.Fatal(c)
	}
}

func TestTags(t *testing.T) {
	var cmds []string
	run := &localRun{pct: func(c string) (int, string) {
		if strings.Contains(c, "@end") {
			return 0, "@style shape=circle,color-map=prod:ff0000;web:00ff00:000000,ordering=config\n@t lxc:101 prod;web\n@t qemu:200 prod\n@t lxc:102 web\n@end"
		}
		cmds = append(cmds, c)
		return 0, ""
	}}
	a := testApp(t, run)
	if l, err := a.Tags(); err != nil || len(l) != 2 || l[0].Name != "prod" || l[0].Bg != "ff0000" || len(l[0].On) != 2 {
		t.Fatal(l, err)
	}
	if err := a.TagSave("prod", "glowny", "#112233", ""); err != nil {
		t.Fatal(err)
	}
	c := cmds[0]
	for _, w := range []string{"pct set 101 --tags 'glowny;web'", "qm set 200 --tags 'glowny'", "shape=circle,ordering=config,color-map=web:00ff00:000000;glowny:112233"} {
		if !strings.Contains(strings.ReplaceAll(c, "'\\''", ""), w) {
			t.Fatalf("%s\nbrak %s", c, w)
		}
	}
	if strings.Contains(c, "pct set 102") || a.TagSave("prod", "zły tag", "", "") == nil || a.TagSave("prod", "x;id", "", "") == nil || a.TagSave("prod", "x", "zzz", "") == nil {
		t.Fatal(c)
	}
	cmds = nil
	if a.TagPut("lxc", 102, "web", false) != nil || !strings.Contains(cmds[0], "pct set 102 --delete tags") {
		t.Fatal(cmds)
	}
}

func testApp(t *testing.T, r Runner) *App {
	t.Helper()
	a, _ := newTestApp(t)
	a.run, a.cfg.Pve = r, "root@pve"
	return a
}
