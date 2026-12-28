package core

import (
	"os/exec"
	"strings"
	"testing"
)

func TestProgCheckScript(t *testing.T) {
	out, err := exec.Command("sh", "-c", progCheck()).CombinedOutput() // sam odczyt, więc można go uruchomić tu, gdzie test
	if err != nil || !strings.Contains(string(out), "@noapt") && (!strings.Contains(string(out), "@virt ") || !strings.HasSuffix(strings.TrimSpace(string(out)), "@end")) {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestParseProgs(t *testing.T) {
	get := func(l ...string) []Prog {
		r, err := parseProgs(l, false)
		if err != nil {
			t.Fatal(err)
		}
		p, _ := r["list"].([]Prog)
		return p
	}
	if l := get("@virt lxc", "@have curl", "@none ripgrep", "@end"); len(l) != 10 || !l[5].Have || !l[9].None || l[0].Have {
		t.Fatalf("kontener: %+v", l)
	}
	if l := get("@virt none", "@end"); len(l) != 20 {
		t.Fatalf("fizyczna maszyna ma też programy do sprzętu: %d", len(l))
	}
	if r, err := parseProgs([]string{"@noapt"}, false); err != nil || r["apt"] != false {
		t.Fatalf("bez apt: %v %v", r, err)
	}
	if _, err := parseProgs([]string{"sh: 1: nic"}, false); err == nil {
		t.Fatal("urwana odpowiedź to błąd")
	}
}

func TestProgsInstallOnlyList(t *testing.T) {
	a, _ := newTestApp(t)
	pve := a.Config().Pve
	if a.ProgsInstall("host:"+pve, []string{"vim; reboot", "nginx"}) == nil {
		t.Fatal("tylko programy z listy")
	}
	if a.ProgsInstall("host:root@obcy", []string{"btop"}) == nil {
		t.Fatal("tylko znane maszyny")
	}
	env, _ := a.remoteCmdPkgs("run tool self", "TOOL=progs|btop ncdu")
	if !strings.Contains(env, "PKGS='btop ncdu' TOOL=progs ") {
		t.Fatalf("polecenie: %s", env)
	}
}

func TestPbsStopOnlySafe(t *testing.T) {
	a, _ := newTestApp(t)
	cfg := a.Config()
	cfg.Pbs = "root@pbs"
	a.cfg = cfg
	for _, u := range []string{"UPID:pbs:1:2:3:6B2F94C5:backup:nas:root@pam:", "UPID:pbs:1:2:3:6B2F94C5:reader:nas:root@pam:", "x; reboot", "UPID:pbs"} {
		if a.PbsStop(u) == nil {
			t.Fatalf("tego nie wolno przerwać: %s", u)
		}
	}
}

func TestLastJobSurvives(t *testing.T) {
	a, _ := newTestApp(t)
	j, err := a.startJob("check", "Sprawdzanie aktualizacji")
	if err != nil {
		t.Fatal(err)
	}
	j.Lines = append(j.Lines, "12:00:00  coś")
	a.endJob(j, true, "gotowe")
	b := New(a.Config(), false, nil, nil)
	defer b.Close()
	if b.job == nil || !b.job.Old || b.job.Running || len(b.job.Lines) != 1 || b.job.Result != "gotowe" {
		t.Fatalf("po ponownym uruchomieniu: %+v", b.job)
	}
}
