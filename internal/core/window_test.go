package core

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func winWait(t *testing.T, a *App) {
	t.Helper()
	for i := 0; i < 600; i++ {
		a.mu.Lock()
		done := a.win.Phase == "" && !a.win.active && (a.job == nil || !a.job.Running)
		a.mu.Unlock()
		if done {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("okno serwisowe się nie skończyło")
}

func winKeys(t *testing.T, a *App) (ct, host []string) {
	t.Helper()
	if err := a.Check(); err != nil {
		t.Fatal(err)
	}
	waitJob(t, a)
	for _, m := range a.Machines() {
		switch m.Kind {
		case "CT":
			ct = append(ct, m.Key)
		case "HOST":
			host = append(host, m.Key)
		}
	}
	if len(ct) < 2 || len(host) == 0 {
		t.Fatalf("za mało maszyn: %v %v", ct, host)
	}
	return ct, host
}

func TestWindowSave(t *testing.T) {
	a, _ := newTestApp(t)
	ok := WinCfg{On: true, Schedule: "sun  03:00", Until: "5:00", Report: "07:00", Keys: []string{"CT|root@pve|101", "CT|root@pve|101"}}
	for name, mod := range map[string]func(c *WinCfg){
		"host PVE":       func(c *WinCfg) { c.Keys = append(c.Keys, "PVE|root@pve|") },
		"PBS":            func(c *WinCfg) { c.Keys = []string{"PBS|root@pbs|"} },
		"zły termin":     func(c *WinCfg) { c.Schedule = "kiedyś" },
		"zła godzina":    func(c *WinCfg) { c.Until = "25:00" },
		"zły raport":     func(c *WinCfg) { c.Report = "" },
		"bez maszyn, on": func(c *WinCfg) { c.Keys = nil },
	} {
		c := ok
		c.Keys = append([]string{}, ok.Keys...)
		if mod(&c); a.WinSave(c) == nil {
			t.Fatalf("przeszło: %s", name)
		}
	}
	if err := a.WinSave(ok); err != nil {
		t.Fatal(err)
	}
	if c := a.win.WinCfg; c.Schedule != "sun 03:00" || c.Until != "05:00" || len(c.Keys) != 1 {
		t.Fatalf("%+v", c)
	}
	if a.win.Last == 0 { // termin sprzed zapisu nie może ruszyć od razu
		t.Fatal("brak znacznika ostatniego terminu")
	}
	if a.WinTick(time.Now()) != nil || a.win.Phase != "" {
		t.Fatal("ruszyło od razu po włączeniu")
	}
	b, _ := os.ReadFile(winFile())
	var w winBox
	if json.Unmarshal(b, &w) != nil || !w.On || w.Last != a.win.Last {
		t.Fatalf("zapis: %s", b)
	}
}

func TestWindowRun(t *testing.T) {
	a, r := newTestApp(t)
	defer func(d time.Duration) { winPoll = d }(winPoll)
	winPoll = 20 * time.Millisecond
	ct, host := winKeys(t, a)
	now := time.Now()
	if err := a.WinSave(WinCfg{On: true, Schedule: now.Format("15:04"), Until: now.Add(2 * time.Hour).Format("15:04"), Report: now.Add(3 * time.Hour).Format("15:04"), Keys: append(ct, host...)}); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	a.win.Last -= 86400 // jakby zapisano wczoraj
	pve := a.cfg.Pve
	a.mu.Unlock()
	if r := a.WinTick(time.Now()); r != nil {
		t.Fatalf("raport przed czasem: %+v", r)
	}
	if a.WinRun() == nil {
		t.Fatal("drugi przebieg naraz")
	}
	winWait(t, a)
	waitIdle(a)
	a.mu.Lock()
	rep, j := a.win.Rep, a.job
	a.mu.Unlock()
	if rep == nil || !j.Win || j.Kind != "upgrade" || !strings.Contains(rep.Title, "zaktualizowano") || rep.Body == "" {
		t.Fatalf("%+v %+v", rep, j)
	}
	for _, q := range j.Queue {
		if q.Kind != "CT" && q.Kind != "HOST" {
			t.Fatalf("ruszono %s %s", q.Kind, q.Name)
		}
	}
	for _, m := range a.Machines() { // host PVE z aktualizacjami zostaje nietknięty
		if m.Kind == "PVE" && m.Count == 0 {
			t.Fatal("host PVE zaktualizowany")
		}
	}
	if a.WinTick(time.Now()) != nil {
		t.Fatal("raport poszedł od razu, a miał rano")
	}
	got := a.WinTick(time.Unix(rep.Due+1, 0))
	if got == nil || got.Body != rep.Body || a.WinTick(time.Unix(rep.Due+30, 0)) != nil {
		t.Fatalf("raport rano: %+v", got)
	}
	_ = pve
	_ = r
}

func TestWindowLate(t *testing.T) {
	a, _ := newTestApp(t)
	defer func(d time.Duration) { winPoll = d }(winPoll)
	winPoll = 20 * time.Millisecond
	ct, _ := winKeys(t, a)
	if err := a.WinSave(WinCfg{On: true, Schedule: "03:00", Until: "05:00", Report: "07:00", Keys: ct}); err != nil {
		t.Fatal(err)
	}
	d := time.Date(2030, 1, 10, 6, 0, 0, 0, time.Local) // Baldur wstał o 6:00, po oknie
	if a.WinTick(d) != nil || a.win.Phase != "" || a.win.Rep == nil || !a.win.Rep.Bad || !strings.Contains(a.win.Rep.Body, "okno minęło") {
		t.Fatalf("%+v", a.win.Rep)
	}
	if n := a.win.Rep; a.WinTick(d.Add(time.Minute)) == nil && a.win.Rep != n {
		t.Fatal("ten sam termin drugi raz")
	}
	// granica mija w trakcie: kolejka nie zaczyna następnej maszyny
	a.mu.Lock()
	a.win.Phase, a.win.active, a.win.Start, a.win.End = "upgrade", true, time.Now().Unix()-60, time.Now().Unix()-1
	var pick []*Machine
	for _, m := range a.last {
		if m.Kind == "CT" && m.Count > 0 {
			pick = append(pick, m)
		}
	}
	a.mu.Unlock()
	if len(pick) == 0 {
		t.Skip("brak maszyn z aktualizacjami")
	}
	if err := a.upgradeMachines(pick, true); err != nil {
		t.Fatal(err)
	}
	winWait(t, a)
	if !strings.Contains(a.win.Rep.Body, "okno się skończyło") || strings.Contains(a.win.Rep.Title, "zaktualizowano") {
		t.Fatalf("%+v", a.win.Rep)
	}
}

func TestWindowInterrupted(t *testing.T) {
	a, _ := newTestApp(t)
	a.mu.Lock()
	a.win.load()
	a.win.Phase, a.win.Start, a.win.End = "upgrade", time.Now().Unix()-600, time.Now().Unix()+600
	a.mu.Unlock()
	a.WinTick(time.Now())
	if a.win.Phase != "" || a.win.Rep == nil || !strings.Contains(a.win.Rep.Body, "przerwany restartem") {
		t.Fatalf("%+v", a.win.Rep)
	}
}

func TestWinReport(t *testing.T) {
	j := &Job{Queue: []*QItem{{Key: "a", Name: "media", State: "ok", Plan: 5}, {Key: "b", Name: "git", State: "err", Note: "dpkg"}, {Key: "c", Name: "web", State: "ok", Plan: 1, Broken: []string{"https://www.example.com"}}}}
	last := []*Machine{{Key: "a", Kind: "CT", Name: "media", Reboot: "pakiety"}, {Key: "d", Kind: "CT", Name: "db", Count: 3, Removes: []Pkg{{Name: "libx"}}}, {Key: "e", Kind: "CT", Name: "cicha"}, {Key: "f", Kind: "PVE", Name: "pve1", Count: 9}, {Key: "g", Kind: "CT", Name: "obca", Count: 2}}
	r := winReport(j, last, []string{"a", "b", "c", "d", "e", "f"}, "")
	for _, w := range []string{"media: 5 pakietów", "web: 1 pakiet", "błąd: git – dpkg", "nie odpowiada po aktualizacji: https://www.example.com", "pominięte: db – aktualizacja usunęłaby", "libx", "bez zmian: cicha", "czeka na restart: media"} {
		if !strings.Contains(r.Body, w) {
			t.Fatalf("brak %q w:\n%s", w, r.Body)
		}
	}
	if !r.Bad || strings.Contains(r.Body, "pve1") || strings.Contains(r.Body, "obca") || r.Title != "Baldur: okno serwisowe – zaktualizowano 2 maszyny, są błędy" {
		t.Fatalf("%+v", r)
	}
}
