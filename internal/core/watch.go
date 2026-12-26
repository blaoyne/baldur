package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/blaoyne/baldur/internal/config"
)

// Czujka kopii: kłopoty z kopiami maszyn i z serwerem kopii. Z niej bierze się licznik przy „Kopie” w menu
// i powiadomienia – także wtedy, gdy nikt na Baldura nie patrzy.

// Problem – jedna sprawa do załatwienia; Key rozróżnia zdarzenia (to samo nie jest wysyłane dwa razy)
type Problem struct {
	Key  string `json:"key,omitempty"`
	Text string `json:"text"`
	Src  string `json:"src"`          // pve | pbs – na której zakładce
	At   int64  `json:"at,omitempty"` // kiedy to się stało
}

type watchBox struct {
	by     map[string][]Problem // "pve" | "pbs"
	sent   map[string]int64     // klucz → kiedy poszło powiadomienie; „ok|klucz” → kiedy użytkownik uznał sprawę za widzianą
	loaded bool
}

// remindAfter – sprawa, która dalej trwa, jest przypominana po tylu godzinach
const remindAfter = 72 * time.Hour

func watchFile() string { return filepath.Join(config.Dir(), "czujka.json") }

func taskOK(s string) bool { return strings.HasPrefix(s, "OK") || strings.HasPrefix(s, "WARN") }

// pveProblems – nieudane kopie z ostatnich dwóch dni (jeśli później nie było udanej) i maszyny w żadnym zadaniu
func pveProblems(plan map[string]any, now time.Time) []Problem {
	var out []Problem
	names := map[string]string{}
	res, _ := plan["res"].([]map[string]any)
	for _, r := range res {
		if n, _ := r["name"].(string); n != "" {
			names[strconv.FormatInt(anyInt(r["vmid"]), 10)] = n
		}
	}
	tasks, _ := plan["tasks"].([]map[string]any)
	ts := append([]map[string]any{}, tasks...)
	sort.SliceStable(ts, func(i, k int) bool { return anyInt(ts[i]["starttime"]) > anyInt(ts[k]["starttime"]) })
	fixed := map[string]bool{}
	for _, t := range ts {
		end, st := anyInt(t["endtime"]), ""
		st, _ = t["status"].(string)
		id, _ := t["id"].(string)
		if strings.Contains(id, ",") {
			id = ""
		}
		if end == 0 {
			continue
		}
		if taskOK(st) {
			fixed[id] = true
			continue
		}
		if fixed[id] || now.Unix()-end > 48*3600 || strings.Contains(st, "interrupted") { // przerwana ręcznie to nie awaria
			continue
		}
		fixed[id] = true // starsze niepowodzenia tej samej maszyny to już ta sama sprawa
		what := "zadanie kopii"
		if id != "" {
			what = id
			if n := names[id]; n != "" {
				what = n
			}
		}
		out = append(out, Problem{Key: fmt.Sprintf("vz:%s:%d", id, anyInt(t["starttime"])), Text: "kopia nieudana: " + what, At: end})
	}
	nb, _ := plan["notbacked"].([]map[string]any)
	if len(nb) > 0 {
		var ids, ns []string
		for _, m := range nb {
			id := strconv.FormatInt(anyInt(m["vmid"]), 10)
			ids = append(ids, id)
			if n, _ := m["name"].(string); n != "" {
				ns = append(ns, n)
			} else {
				ns = append(ns, id)
			}
		}
		sort.Strings(ids)
		out = append(out, Problem{Key: "nb:" + strings.Join(ids, ","), Text: "maszyny w żadnym zadaniu kopii: " + strings.Join(ns, ", ")})
	}
	return out
}

var pbsKindName = map[string]string{"sync": "synchronizacja", "verify": "weryfikacja", "prune": "usuwanie starych kopii", "gc": "zwalnianie miejsca"}

// pbsProblems – zadania serwera kopii, które skończyły się błędem, kończący się certyfikat i kończące się miejsce
func pbsProblems(info map[string]any, now time.Time) []Problem {
	var out []Problem
	jobs, _ := info["jobs"].([]map[string]any)
	for _, j := range jobs {
		st, _ := j["last-run-state"].(string)
		if st == "" || taskOK(st) {
			continue
		}
		kind, _ := j["kind"].(string)
		store, _ := j["store"].(string)
		id, _ := j["id"].(string)
		out = append(out, Problem{Key: fmt.Sprintf("pbs:%s:%s:%s:%d", kind, id, store, anyInt(j["last-run-endtime"])), Text: "serwer kopii: " + pbsKindName[kind] + " – błąd · " + store, At: anyInt(j["last-run-endtime"])})
	}
	if st, _ := info["stale"].(bool); st {
		out = append(out, Problem{Key: "pbsstale", Text: "serwer kopii: magazyn stracił plik blokady – kopie nie przejdą, przeładuj usługę kopii"})
	}
	if c, _ := info["cert"].(map[string]any); c != nil {
		if end := anyInt(c["notafter"]); end > 0 {
			switch d := int((end - now.Unix()) / 86400); {
			case end < now.Unix():
				out = append(out, Problem{Key: fmt.Sprintf("pbscert:%d:x", end), Text: "certyfikat serwera kopii wygasł"})
			case d <= CertWarnDays:
				out = append(out, Problem{Key: fmt.Sprintf("pbscert:%d", end), Text: fmt.Sprintf("certyfikat serwera kopii – zostało dni: %d", d)})
			}
		}
	}
	stores, _ := info["stores"].([]map[string]any)
	for _, s := range stores {
		name, _ := s["store"].(string)
		total, used, full := anyInt(s["total"]), anyInt(s["used"]), anyInt(s["estimated-full-date"])
		if total > 0 && used*100/total >= 90 || full > now.Unix() && full-now.Unix() < 30*86400 {
			out = append(out, Problem{Key: "pbsfull:" + name, Text: "serwer kopii: kończy się miejsce · " + name})
		}
	}
	return out
}

// noteProblems – zapamiętuje bieżące kłopoty z jednego źródła; licznik w menu odświeża się, gdy się zmienił
func (a *App) noteProblems(src string, ps []Problem) {
	a.mu.Lock()
	if a.watch.by == nil {
		a.watch.by = map[string][]Problem{}
	}
	for i := range ps {
		ps[i].Src = src
	}
	changed := !slices.Equal(a.watch.by[src], ps)
	a.watch.by[src] = ps
	a.mu.Unlock()
	if changed {
		a.changed()
	}
}

// watchStateLocked – licznik przy „Kopie” i lista spraw, z których się bierze. Podgląd nie dostaje kluczy.
func (a *App) watchStateLocked(keys bool) map[string]any {
	a.watch.load()
	list, n := []Problem{}, map[string]int{}
	for _, src := range []string{"pve", "pbs"} {
		for _, p := range a.watch.by[src] {
			if a.watch.sent[seenPfx+p.Key] != 0 {
				continue
			}
			n[src]++
			if !keys {
				p.Key = ""
			}
			list = append(list, p)
		}
	}
	return map[string]any{"pve": n["pve"], "pbs": n["pbs"], "list": list}
}

const seenPfx = "ok|"

func (w *watchBox) load() {
	if w.loaded {
		return
	}
	w.loaded, w.sent = true, map[string]int64{}
	if b, err := os.ReadFile(watchFile()); err == nil {
		_ = json.Unmarshal(b, &w.sent)
	}
	if w.sent == nil {
		w.sent = map[string]int64{}
	}
}

func (w *watchBox) save() {
	if b, err := json.Marshal(w.sent); err == nil {
		_ = os.WriteFile(watchFile(), b, 0o600)
	}
}

// WatchSeen – „Widziałem”: ta jedna sprawa znika z licznika i nie przypomina się; następne niepowodzenie to nowa sprawa
func (a *App) WatchSeen(key string) error {
	a.mu.Lock()
	a.watch.load()
	ok := false
	for _, ps := range a.watch.by {
		ok = ok || slices.ContainsFunc(ps, func(p Problem) bool { return p.Key == key })
	}
	if ok {
		a.watch.sent[seenPfx+key] = time.Now().Unix()
		a.watch.save()
	}
	a.mu.Unlock()
	if !ok {
		return errors.New("tej sprawy już nie ma na liście")
	}
	a.changed()
	return nil
}

// Watch – sprawdza kopie i serwer kopii; zwraca sprawy, o których trzeba teraz powiadomić
// (nowe albo trwające dłużej niż remindAfter od ostatniego powiadomienia).
func (a *App) Watch() []Problem {
	c := a.Config()
	if a.api() != nil {
		_, _ = a.BackupInfo("plan") // sam zapisuje kłopoty
	}
	if c.Pbs != "" {
		_, _ = a.PbsInfo(true)
	}
	return a.dueProblems(time.Now())
}

// dueProblems – które z zapamiętanych spraw trzeba teraz zgłosić; zapisuje, co już poszło
func (a *App) dueProblems(now time.Time) []Problem {
	a.mu.Lock()
	defer a.mu.Unlock()
	w := &a.watch
	w.load()
	var due []Problem
	live := map[string]bool{}
	for _, src := range []string{"pve", "pbs"} {
		for _, p := range w.by[src] {
			live[p.Key] = true
			if w.sent[seenPfx+p.Key] != 0 {
				continue
			}
			if t := w.sent[p.Key]; t == 0 || now.Sub(time.Unix(t, 0)) >= remindAfter {
				w.sent[p.Key] = now.Unix()
				due = append(due, p)
			}
		}
	}
	dirty := len(due) > 0
	for k := range w.sent {
		if !live[strings.TrimPrefix(k, seenPfx)] {
			delete(w.sent, k)
			dirty = true
		}
	}
	if dirty {
		w.save()
	}
	return due
}
