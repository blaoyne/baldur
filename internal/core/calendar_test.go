package core

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/blaoyne/baldur/internal/config"
)

func TestSchedulePrev(t *testing.T) {
	now := time.Date(2026, 12, 26, 15, 0, 0, 0, time.UTC) // sobota
	for s, want := range map[string]string{
		"01:01": "2026-12-26 01:01", "23:00": "2026-12-25 23:00", "daily": "2026-12-26 00:00", "weekly": "2026-12-21 00:00", "monthly": "2026-12-01 00:00",
		"sun 03:30": "2026-12-20 03:30", "mon..fri 02:00": "2026-12-25 02:00", "fri..mon 02:00:00": "2026-12-26 02:00", "*-*-01 04:00": "2026-12-01 04:00",
		"tue *-*-1..7,15..21 07:05": "2026-12-15 07:05", "sat *-1..20 02:00": "2026-12-19 02:00", "mon *-*-1..7 07:00": "2026-12-07 07:00",
	} {
		c, ok := parseSchedule(s)
		if got := c.prev(now).Format("2006-01-02 15:04"); !ok || got != want {
			t.Fatalf("%q: %v %s, miało być %s", s, ok, got, want)
		}
	}
	for _, s := range []string{"", "*:0/15", "25:00", "02:00 02:00", "xyz 01:00", "*-*-32 01:00", "1/2:00"} {
		if _, ok := parseSchedule(s); ok {
			t.Fatalf("%q przeszło", s)
		}
	}
}

func TestLateProblems(t *testing.T) {
	now := time.Date(2026, 12, 26, 15, 0, 0, 0, localTZ())
	at := func(d, h int) int64 { return time.Date(2026, 12, d, h, 5, 0, 0, localTZ()).Unix() }
	jobs := []map[string]any{{"id": "a", "enabled": 1.0, "schedule": "01:01", "vmid": "101,102,103,104"}, {"id": "b", "enabled": 1.0, "schedule": "tue *-*-1..7,15..21 07:05", "vmid": "105"},
		{"id": "c", "enabled": 0.0, "schedule": "01:01", "vmid": "106"}, {"id": "d", "schedule": "02:00", "all": 1.0, "exclude": "101,102,103,104,105,106,107"}}
	var res []map[string]any
	for _, id := range []float64{101, 102, 103, 104, 105, 106, 107, 108} {
		res = append(res, map[string]any{"vmid": id, "name": "m" + time.Duration(id).String()})
	}
	last := map[string]int64{"101": at(26, 1), "102": at(25, 1), "103": at(25, 20), "105": at(15, 7), "106": at(1, 1), "107": at(1, 1), "108": at(24, 2)}
	var got []string
	for _, p := range lateProblems(jobs, res, last, now) {
		got = append(got, strings.Split(p.Key, ":")[1])
	}
	// 102 przegapiła noc, 108 też; 103 ma ręczną z wieczora, 104 nie ma żadnej, 105 co dwa tygodnie, 106 zadanie wyłączone, 107 w żadnym
	if !slices.Equal(got, []string{"102", "108"}) {
		t.Fatal(got)
	}
	if l := lateProblems(jobs, res, last, time.Date(2026, 12, 26, 9, 0, 0, 0, localTZ())); len(l) != 1 { // rano nocna kopia może jeszcze trwać
		t.Fatalf("%+v", l)
	}
	t.Setenv("BALDUR_HOME", t.TempDir())
	a := New(config.Defaults(), false, &scriptRunner{}, func() {})
	defer a.Close()
	a.noteProblems("pve", []Problem{{Key: "vz:102:5", Text: "kopia nieudana: m102"}})
	a.noteLate(jobs, res, last, now)
	a.mu.Lock()
	st := a.watchStateLocked(true)
	a.mu.Unlock()
	if st["pve"] != 2 { // 102 raz (nieudana), 108 spóźniona
		t.Fatalf("%+v", st)
	}
}

func TestPbsSchedule(t *testing.T) {
	t.Setenv("BALDUR_HOME", t.TempDir())
	cfg := config.Defaults()
	cfg.Pbs = "root@pbs"
	run := &scriptRunner{}
	a := New(cfg, false, run, func() {})
	defer a.Close()
	for _, x := range [][4]string{
		{"verify", "v-1a2b", "sat *-*-1..7 02:00", "proxmox-backup-manager verify-job update v-1a2b --schedule "},
		{"sync", "s-1a2b", "", "proxmox-backup-manager sync-job update s-1a2b --delete schedule"},
		{"gc", "nas", "daily", "proxmox-backup-manager datastore update nas --gc-schedule daily"},
		{"gc", "nas", "", "proxmox-backup-manager datastore update nas --delete gc-schedule"},
	} {
		if err := a.PbsSchedule(x[0], x[1], x[2]); err != nil || !strings.Contains(run.cmds[len(run.cmds)-1], x[3]) {
			t.Fatal(x, err, run.cmds)
		}
	}
	for _, x := range [][3]string{{"verify", "v;id", "daily"}, {"verify", "v-1a2b", "daily; id"}, {"inne", "v-1a2b", "daily"}, {"gc", "../x", "daily"}} {
		if a.PbsSchedule(x[0], x[1], x[2]) == nil {
			t.Fatal("przeszło", x)
		}
	}
}

func TestParseRestarts(t *testing.T) {
	p := newParser("root@pve", "PVE", Events{})
	for _, l := range []string{"@# ct101 web", "@p libc6|1|2|sec", "@= willboot jądro", "@= willboot system", "@n nginx", "@n ssh", "@done"} {
		p.feed(l)
	}
	if m := p.res[0]; m.WillBoot != "jądro" || !slices.Equal(m.Restarts, []string{"nginx", "ssh"}) {
		t.Fatalf("%+v", m)
	}
	s := parseStatus("root@pve", "PVE", []string{"@snap 101 baldur202612261320", "@snap 101 baldur202612251320", "@snap 101 reczna", "@end 0"})
	if len(s.Snaps["101"]) != 2 {
		t.Fatalf("%+v", s.Snaps)
	}
}
