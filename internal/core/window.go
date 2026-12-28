package core

// Okno serwisowe: w wybranych godzinach Baldur sam sprawdza i aktualizuje wskazane kontenery i inne hosty, a rano wysyła
// raport. Hosta Proxmox VE i serwera kopii nie rusza nigdy i niczego nie restartuje – to pilnowane jest tutaj, nie w interfejsie.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/blaoyne/baldur/internal/config"
)

// WinCfg – ustawienia okna serwisowego
type WinCfg struct {
	On       bool            `json:"on"`
	Schedule string          `json:"schedule"`          // zapis jak w Proxmoxie, np. „sun 03:00”
	Until    string          `json:"until"`             // po tej godzinie nie zaczyna się kolejna maszyna
	Report   string          `json:"report"`            // o której wysłać raport
	Keys     []string        `json:"keys"`              // klucze maszyn
	Docker   bool            `json:"docker"`            // także obrazy Dockera
	DockSet  map[string]bool `json:"dockSet,omitempty"` // „klucz nazwa” → wybór inny niż domyślny
}

// WinReport – raport z ostatniego przebiegu
type WinReport struct {
	Start int64  `json:"start"`
	End   int64  `json:"end"`
	Title string `json:"title"`
	Body  string `json:"body"`
	Bad   bool   `json:"bad"`
	Due   int64  `json:"due"` // kiedy wysłać; 0 = wysłany
}

// winBox – to, co leży w okno-serwisowe.json
type winBox struct {
	WinCfg
	Last  int64      `json:"last"`            // termin, który już obsłużono
	Phase string     `json:"phase,omitempty"` // „check” | „upgrade”: przebieg w toku
	Start int64      `json:"start,omitempty"`
	End   int64      `json:"end,omitempty"` // granica przebiegu; 0 = bez granicy (uruchomione ręcznie)
	Rep   *WinReport `json:"report1,omitempty"`

	loaded bool
	active bool // przebieg pilnuje gorutyna w tym procesie
	pkg    *Job // kolejka pakietów i kolejka obrazów z tego przebiegu
	dock   *Job
}

func winFile() string { return filepath.Join(config.Dir(), "okno-serwisowe.json") }

func (w *winBox) load() {
	if w.loaded {
		return
	}
	w.WinCfg = WinCfg{Schedule: "sun 03:00", Until: "05:00", Report: "07:00", Keys: []string{}}
	if b, err := os.ReadFile(winFile()); err == nil {
		_ = json.Unmarshal(b, w)
	}
	if w.Keys == nil {
		w.Keys = []string{}
	}
	w.loaded = true
}

func (w *winBox) save() error {
	b, err := json.Marshal(w)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(config.Dir(), 0o755); err != nil {
		return err
	}
	tmp := winFile() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, winFile())
}

// winKind – co wolno aktualizować w oknie serwisowym
func winKind(kind string) bool { return kind == "CT" || kind == "HOST" }

func (a *App) winStateLocked() map[string]any {
	w := &a.win
	w.load()
	rep := w.Rep
	return map[string]any{"cfg": w.WinCfg, "running": w.Phase != "", "report": rep}
}

// after – najbliższa godzina hh:mm po t
func clockAfter(t time.Time, hhmm string) time.Time {
	h, m, _ := config.ParseHHMM(hhmm)
	x := time.Date(t.Year(), t.Month(), t.Day(), h, m, 0, 0, t.Location())
	if !x.After(t) {
		x = time.Date(t.Year(), t.Month(), t.Day()+1, h, m, 0, 0, t.Location())
	}
	return x
}

// WinSave – zapis ustawień okna. Termin, który dziś już minął, nie jest nadrabiany.
func (a *App) WinSave(c WinCfg) error {
	c.Schedule = strings.Join(strings.Fields(c.Schedule), " ")
	s, ok := parseSchedule(c.Schedule)
	if !ok {
		return errors.New("harmonogram: np. 01:30, sun 03:30, mon..fri 02:00 albo *-*-01 04:00")
	}
	for _, x := range []*string{&c.Until, &c.Report} {
		h, m, ok := config.ParseHHMM(*x)
		if !ok {
			return errors.New("godziny okna serwisowego mają wyglądać tak: 05:00")
		}
		*x = fmt.Sprintf("%02d:%02d", h, m)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	keys := []string{}
	for _, k := range c.Keys {
		kind, _, _ := strings.Cut(k, "|")
		if !winKind(kind) {
			return errors.New("okno serwisowe nie obejmuje hosta Proxmox VE ani serwera kopii")
		}
		if len(k) < 300 && !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	c.Keys = keys
	for k := range c.DockSet {
		if len(k) > 600 || len(c.DockSet) > 500 {
			return errors.New("złe polecenie")
		}
	}
	if c.On && len(keys) == 0 {
		return errors.New("okno serwisowe: wybierz przynajmniej jedną maszynę")
	}
	w := &a.win
	w.load()
	if !w.On || w.Schedule != c.Schedule {
		w.Last = s.prev(time.Now()).Unix()
	}
	w.WinCfg = c
	err := w.save()
	go a.changed()
	return err
}

// WinRun – przebieg od ręki, bez granicy czasu; raport zaraz po zakończeniu
func (a *App) WinRun() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	w := &a.win
	w.load()
	switch {
	case w.Phase != "" || (a.job != nil && a.job.Running):
		return ErrBusy
	case len(w.Keys) == 0:
		return errors.New("okno serwisowe: wybierz przynajmniej jedną maszynę")
	}
	w.Phase, w.Start, w.End = "check", time.Now().Unix(), 0
	if err := w.save(); err != nil {
		w.Phase = ""
		return err
	}
	w.active = true
	go a.winRun()
	return nil
}

// WinTick – wołane co kilkanaście sekund: zaczyna przebieg o czasie, wraca do przerwanego i oddaje raport do wysłania
func (a *App) WinTick(now time.Time) *WinReport {
	a.mu.Lock()
	defer a.mu.Unlock()
	w := &a.win
	w.load()
	busy := a.job != nil && a.job.Running
	if w.Phase != "" && !w.active && !busy { // Baldur zniknął w trakcie
		if w.Phase == "check" && (w.End == 0 || now.Unix() < w.End) {
			w.active = true
			go a.winRun()
		} else {
			a.winFinishLocked(nil, "przebieg przerwany restartem Baldura")
		}
		return nil
	}
	if r := w.Rep; r != nil && r.Due > 0 && now.Unix() >= r.Due && w.Phase == "" {
		r.Due = 0
		_ = w.save()
		cp := *r
		return &cp
	}
	if !w.On || w.Phase != "" || busy {
		return nil
	}
	s, ok := parseSchedule(w.Schedule)
	if !ok {
		return nil
	}
	slot := s.prev(now)
	if slot.IsZero() || slot.Unix() <= w.Last {
		return nil
	}
	end := clockAfter(slot, w.Until)
	if !now.Before(end) { // Baldur nie działał albo coś innego zajęło całe okno
		w.Last, w.Start, w.End = slot.Unix(), slot.Unix(), end.Unix()
		a.winFinishLocked(nil, "okno minęło, zanim dało się zacząć (trwało inne zadanie albo Baldur nie działał)")
		return nil
	}
	w.Last, w.Phase, w.Start, w.End = slot.Unix(), "check", now.Unix(), end.Unix()
	if err := w.save(); err != nil {
		log.Printf("service window: %v", err)
	}
	w.active = true
	go a.winRun()
	return nil
}

// winRun – czeka na koniec kopii, sprawdza aktualizacje i uruchamia kolejkę; resztę domyka winJobDone
func (a *App) winRun() {
	fail := func(why string) {
		a.mu.Lock()
		a.winFinishLocked(nil, why)
		a.mu.Unlock()
		a.changed()
	}
	a.mu.Lock()
	end, keys := a.win.End, slices.Clone(a.win.Keys)
	a.mu.Unlock()
	over := func() bool { return end > 0 && time.Now().Unix() >= end }
	for a.backupRunning() { // migawka i kopia tej samej maszyny naraz się wykluczają
		if over() {
			fail("przez całe okno trwała kopia zapasowa")
			return
		}
		select {
		case <-a.ctx.Done():
			return
		case <-time.After(winPoll):
		}
	}
	j, err := a.startCheck(false, true)
	for errors.Is(err, ErrBusy) {
		if over() {
			fail("przez całe okno trwało inne zadanie")
			return
		}
		select {
		case <-a.ctx.Done():
			return
		case <-time.After(winPoll):
		}
		j, err = a.startCheck(false, true)
	}
	if err != nil {
		fail(err.Error())
		return
	}
	a.changed()
	a.doCheck(j)
	if a.ctx.Err() != nil {
		return
	}
	a.mu.Lock()
	var pick []*Machine
	for _, m := range a.last {
		if slices.Contains(keys, m.Key) && winKind(m.Kind) && !m.Failed && m.Skipped == "" && m.Count > 0 && len(m.Removes) == 0 {
			pick = append(pick, m)
		}
	}
	if len(pick) == 0 {
		a.winNextLocked(nil)
		a.mu.Unlock()
		a.changed()
		return
	}
	a.win.Phase = "upgrade"
	_ = a.win.save()
	a.mu.Unlock()
	for {
		err = a.upgradeMachines(pick, true)
		if !errors.Is(err, ErrBusy) || over() {
			break
		}
		select {
		case <-a.ctx.Done():
			return
		case <-time.After(winPoll):
		}
	}
	if err != nil {
		fail(err.Error())
	}
}

// winPoll – co ile sprawdzać, czy można już zacząć
var winPoll = 30 * time.Second

// backupRunning – czy na hoście trwa vzdump (bez API: nie wiadomo, więc nie)
func (a *App) backupRunning() bool {
	c := a.api()
	if c == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	raw, err := c.Get(ctx, c.NodePath()+"/tasks?typefilter=vzdump&limit=10&source=active")
	if err != nil {
		return false
	}
	var l []struct {
		Endtime int64 `json:"endtime"`
	}
	if json.Unmarshal(raw, &l) != nil {
		return false
	}
	return slices.ContainsFunc(l, func(t struct {
		Endtime int64 `json:"endtime"`
	}) bool {
		return t.Endtime == 0
	})
}

// winLateLocked – czy granica okna minęła (wtedy kolejka nie zaczyna następnej maszyny)
func (a *App) winLateLocked() bool {
	a.win.load()
	return a.win.End > 0 && time.Now().Unix() >= a.win.End
}

// winJobDone – kolejka okna serwisowego się skończyła
func (a *App) winJobDone(j *Job) {
	a.mu.Lock()
	a.winNextLocked(j)
	a.mu.Unlock()
	a.changed()
}

// winFinishLocked – składa raport i zamyka przebieg. j == nil: niczego nie aktualizowano (powód w why albo nic do zrobienia)
func (a *App) winFinishLocked(j *Job, why string) {
	w := &a.win
	w.load()
	r := winReport(j, a.last, w.Keys, why)
	if w.dock != nil {
		r.addDocker(j, w.dock)
	}
	w.pkg, w.dock = nil, nil
	r.Start, r.End = w.Start, time.Now().Unix()
	r.Due = r.End
	if w.End > 0 {
		if d := clockAfter(time.Unix(w.Start, 0), w.Report).Unix(); d > r.Due {
			r.Due = d
		}
	}
	w.Rep, w.Phase, w.active = r, "", false
	if err := w.save(); err != nil {
		log.Printf("service window: %v", err)
	}
	log.Printf("service window: finished")
}

// winReport – treść raportu; wiersze w tych samych postaciach, co inne powiadomienia (tłumaczone są po jednym)
func winReport(j *Job, last []*Machine, keys []string, why string) *WinReport {
	r := &WinReport{}
	var up, same, skip, bad, rb []string
	inJob := map[string]bool{}
	ok := 0
	if j != nil {
		for _, q := range j.Queue {
			inJob[q.Key] = true
			switch q.State {
			case "ok":
				ok++
				up = append(up, q.Name+": "+pakiety(max(0, winCount(q))))
			case "skip":
				skip = append(skip, "pominięte: "+q.Name+" – "+q.Note)
			default:
				bad = append(bad, "błąd: "+q.Name+" – "+strings.TrimSpace(q.Note))
			}
		}
		for _, u := range j.Broken() {
			bad = append(bad, "nie odpowiada po aktualizacji: "+u)
		}
	}
	seen := map[string]bool{}
	for _, m := range last {
		if !slices.Contains(keys, m.Key) || !winKind(m.Kind) {
			continue
		}
		seen[m.Key] = true
		if m.Reboot != "" {
			rb = append(rb, m.Name)
		}
		if inJob[m.Key] || why != "" {
			continue
		}
		switch {
		case m.Failed:
			e := ""
			if len(m.Errors) > 0 {
				e = m.Errors[0]
			}
			bad = append(bad, "błąd: "+m.Name+" – "+e)
		case m.Skipped != "":
			skip = append(skip, "pominięte: "+m.Name+" – "+m.Skipped)
		case len(m.Removes) > 0:
			names := []string{}
			for _, p := range m.Removes {
				names = append(names, p.Name)
			}
			skip = append(skip, "pominięte: "+m.Name+" – aktualizacja usunęłaby pakiety, zrób ją ręcznie")
			skip = append(skip, "   "+strings.Join(names, ", "))
		case m.Count > 0:
			skip = append(skip, "pominięte: "+m.Name+" – kolejka nie ruszyła")
		default:
			same = append(same, m.Name)
		}
	}
	lines := append([]string{}, up...)
	if why != "" {
		bad = append(bad, "błąd: "+why)
	}
	lines = append(append(lines, bad...), skip...)
	if len(same) > 0 {
		lines = append(lines, "bez zmian: "+strings.Join(same, ", "))
	}
	if len(rb) > 0 {
		lines = append(lines, "czeka na restart: "+strings.Join(rb, ", "))
	}
	r.Bad = len(bad) > 0
	r.Title = winTitle(ok, r.Bad)
	r.Body = strings.Join(lines, "\n")
	return r
}

func winTitle(ok int, bad bool) string {
	switch {
	case ok > 0 && !bad:
		return fmt.Sprintf("Baldur: okno serwisowe – zaktualizowano %d %s ✓", ok, plMaszyn(ok))
	case ok > 0:
		return fmt.Sprintf("Baldur: okno serwisowe – zaktualizowano %d %s, są błędy", ok, plMaszyn(ok))
	case bad:
		return "Baldur: okno serwisowe – nie udało się"
	}
	return "Baldur: okno serwisowe – nic do aktualizacji ✓"
}

// addDocker – dopisuje do raportu obrazy Dockera; maszyna z pakietami i obrazami liczy się raz
func (r *WinReport) addDocker(pkg, dock *Job) {
	done := map[string]bool{}
	if pkg != nil {
		for _, q := range pkg.Queue {
			if q.State == "ok" {
				done[q.Key] = true
			}
		}
	}
	var l []string
	for _, q := range dock.Queue {
		switch q.State {
		case "ok":
			done[q.Key] = true
			l = append(l, "obrazy na "+q.Name+": "+q.Note)
		case "skip":
			l = append(l, "pominięte: "+q.Name+" – "+q.Note)
		default:
			r.Bad = true
			l = append(l, "błąd: "+q.Name+" – "+q.Note)
		}
	}
	r.Title = winTitle(len(done), r.Bad)
	r.Body = strings.TrimSpace(strings.Join(l, "\n") + "\n" + r.Body)
}

// winCount – ile pakietów poszło na tej maszynie (Count w kolejce po zakończeniu bywa zerem)
func winCount(q *QItem) int {
	if q.Plan > 0 {
		return q.Plan
	}
	return q.Count
}
