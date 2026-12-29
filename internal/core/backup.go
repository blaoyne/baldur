package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Ekran „Kopie”: zadania kopii z Proxmoxa (Centrum danych → Kopia zapasowa), ostatnia kopia każdej maszyny
// i ostatnie przebiegi. Baldur zmienia, tworzy i usuwa zadania.

// pola, które idą do przeglądarki (zadania mają też np. adresy e-mail powiadomień – te zostają na serwerze)
var (
	bkJobKeys  = []string{"id", "enabled", "schedule", "next-run", "storage", "all", "vmid", "exclude", "pool", "prune-backups", "mode", "compress", "comment", "notes-template"}
	bkTaskKeys = []string{"type", "id", "status", "starttime", "endtime", "upid"} // upid tylko dla administratora – zawiera nazwę użytkownika
	bkStoKeys  = []string{"storage", "type", "active", "used", "total"}
	bkResKeys  = []string{"vmid", "name", "type", "status", "template"}
)

func pickList(raw json.RawMessage, keys []string) []map[string]any {
	var l []map[string]any
	if json.Unmarshal(raw, &l) != nil {
		return []map[string]any{}
	}
	out := make([]map[string]any, 0, len(l))
	for _, x := range l {
		m := map[string]any{}
		for _, k := range keys {
			if v, ok := x[k]; ok {
				m[k] = v
			}
		}
		out = append(out, m)
	}
	return out
}

func anyInt(v any) int64 {
	switch x := v.(type) {
	case float64:
		return int64(x)
	case string:
		n, _ := strconv.ParseInt(x, 10, 64)
		return n
	}
	return 0
}

// BackupInfo – part "plan": zadania, magazyny, maszyny i przebiegi (szybkie); "copies": ostatnia kopia każdej maszyny
// (lista z PBS bywa wolna, więc ekran na nią nie czeka)
func (a *App) BackupInfo(part string) (map[string]any, error) {
	c := a.api()
	if c == nil {
		return nil, errors.New("brak API Proxmoxa – wpisz adres i token w Ustawieniach")
	}
	n := c.NodePath()
	ctx, cancel := context.WithTimeout(a.ctx, 40*time.Second)
	defer cancel()
	stos, err := c.Get(ctx, n+"/storage?content=backup")
	if err != nil {
		return nil, err
	}
	sto := pickList(stos, bkStoKeys)
	if part != "copies" {
		m, err := gather(ctx, c, [][3]string{
			{"jobs", "/cluster/backup", ""},
			{"notbacked", "/cluster/backup-info/not-backed-up", "opt"},
			{"tasks", n + "/tasks?typefilter=vzdump&limit=30&source=all", "opt"},
			{"res", "/cluster/resources?type=vm", "opt"},
		})
		if err != nil {
			return nil, err
		}
		raw := func(k string) json.RawMessage { r, _ := m[k].(json.RawMessage); return r }
		soft, _ := m["errors"].(map[string]string)
		plan := map[string]any{"jobs": pickList(raw("jobs"), bkJobKeys), "notbacked": pickList(raw("notbacked"), []string{"vmid", "name", "type"}),
			"tasks": pickList(raw("tasks"), bkTaskKeys), "res": pickList(raw("res"), bkResKeys), "storage": sto, "errors": soft, "at": time.Now().Unix()}
		a.noteProblems("pve", pveProblems(plan, time.Now()))
		return plan, nil
	}
	type copyItem struct {
		Volid     string `json:"volid"`
		Ctime     int64  `json:"ctime"`
		Size      int64  `json:"size"`
		Notes     string `json:"notes,omitempty"`
		Protected bool   `json:"protected,omitempty"`
		Verified  string `json:"verified,omitempty"`
	}
	type copyInfo struct {
		Last     int64      `json:"last"`
		Size     int64      `json:"size"`
		Count    int        `json:"count"`
		Verified string     `json:"verified"`
		Storage  string     `json:"storage"`
		List     []copyItem `json:"list"` // od najnowszej
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	copies, failed := map[string]*copyInfo{}, []string{}
	for _, s := range sto {
		name, _ := s["storage"].(string)
		if name == "" || anyInt(s["active"]) == 0 {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			raw, err := c.Get(ctx, n+"/storage/"+url.PathEscape(name)+"/content?content=backup")
			var l []struct {
				Vmid         any                    `json:"vmid"`
				Volid        string                 `json:"volid"`
				Notes        string                 `json:"notes"`
				Protected    any                    `json:"protected"`
				Ctime        int64                  `json:"ctime"`
				Size         int64                  `json:"size"`
				Verification struct{ State string } `json:"verification"`
			}
			mu.Lock()
			defer mu.Unlock()
			if err != nil || json.Unmarshal(raw, &l) != nil {
				failed = append(failed, name)
				return
			}
			for _, b := range l {
				id := strconv.FormatInt(anyInt(b.Vmid), 10)
				if id == "0" || b.Size <= 0 { // bez rozmiaru: kopia właśnie trwa albo została przerwana
					continue
				}
				ci := copies[id]
				if ci == nil {
					ci = &copyInfo{}
					copies[id] = ci
				}
				ci.Count++
				prot, _ := b.Protected.(bool)
				ci.List = append(ci.List, copyItem{Volid: b.Volid, Ctime: b.Ctime, Size: b.Size, Notes: b.Notes, Protected: prot || anyInt(b.Protected) != 0, Verified: b.Verification.State})
				if b.Ctime > ci.Last {
					ci.Last, ci.Size, ci.Verified, ci.Storage = b.Ctime, b.Size, b.Verification.State, name
				}
			}
		}()
	}
	wg.Wait()
	sort.Strings(failed)
	for _, ci := range copies {
		sort.SliceStable(ci.List, func(i, k int) bool { return ci.List[i].Ctime > ci.List[k].Ctime })
	}
	if len(failed) == 0 { // bez pełnej listy kopii nie wiadomo, czy któraś jest spóźniona
		if m, err := gather(ctx, c, [][3]string{{"jobs", "/cluster/backup", ""}, {"res", "/cluster/resources?type=vm", ""}}); err == nil {
			raw := func(k string) json.RawMessage { r, _ := m[k].(json.RawMessage); return r }
			last := map[string]int64{}
			for id, ci := range copies {
				last[id] = ci.Last
			}
			a.noteLate(pickList(raw("jobs"), bkJobKeys), pickList(raw("res"), bkResKeys), last, time.Now())
		}
	}
	return map[string]any{"copies": copies, "failed": failed, "at": time.Now().Unix()}, nil
}

// BackupJob – zmiany w zadaniu; nil = bez zmiany
type BackupJob struct {
	ID       string            `json:"id"`
	Enabled  *bool             `json:"enabled"`
	Schedule *string           `json:"schedule"`
	Sel      string            `json:"sel"` // "" bez zmiany | pick | all | except
	Vmids    []int             `json:"vmids"`
	Storage  *string           `json:"storage"`
	Mode     *string           `json:"mode"`
	Compress *string           `json:"compress"`
	Prune    map[string]string `json:"prune"` // nil bez zmiany; komplet reguł keep-*
}

var (
	reSchedule = regexp.MustCompile(`^[A-Za-z0-9*][A-Za-z0-9 ,*/:.~-]{0,99}$`)
	reStorage  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{0,60}$`)
	pruneKeys  = []string{"keep-all", "keep-last", "keep-hourly", "keep-daily", "keep-weekly", "keep-monthly", "keep-yearly"}
)

// backupForm – sprawdzone zmiany jako parametry API (i lista pól do usunięcia)
func backupForm(j BackupJob) (url.Values, error) { return backupFields(j, false) }

// backupFields – create: nowe zadanie (komplet pól, bez „delete”); inaczej zmiany w istniejącym
func backupFields(j BackupJob, create bool) (url.Values, error) {
	if create {
		if j.ID != "" || j.Schedule == nil || j.Storage == nil || j.Sel == "" {
			return nil, errors.New("nowe zadanie: podaj harmonogram, maszyny i magazyn")
		}
	} else if !reJobID.MatchString(j.ID) {
		return nil, errors.New("nieprawidłowe zadanie")
	}
	f, del := url.Values{}, []string{}
	if j.Enabled != nil {
		f.Set("enabled", map[bool]string{true: "1", false: "0"}[*j.Enabled])
	}
	if j.Schedule != nil {
		s := strings.Join(strings.Fields(*j.Schedule), " ")
		if !reSchedule.MatchString(s) {
			return nil, errors.New("harmonogram: np. 01:30, sun 03:30, mon..fri 02:00 albo *-*-01 04:00")
		}
		f.Set("schedule", s)
	}
	ids := []string{}
	for _, v := range j.Vmids {
		if v < 100 || v > 999999999 {
			return nil, errors.New("nieprawidłowy numer maszyny")
		}
		if s := strconv.Itoa(v); !slices.Contains(ids, s) {
			ids = append(ids, s)
		}
	}
	switch j.Sel {
	case "":
	case "pick":
		if len(ids) == 0 {
			return nil, errors.New("wybierz co najmniej jedną maszynę")
		}
		f.Set("all", "0")
		f.Set("vmid", strings.Join(ids, ","))
		del = append(del, "exclude", "pool")
	case "all":
		f.Set("all", "1")
		del = append(del, "vmid", "exclude", "pool")
	case "except":
		if len(ids) == 0 {
			return nil, errors.New("wybierz maszyny do pominięcia albo „Wszystkie”")
		}
		f.Set("all", "1")
		f.Set("exclude", strings.Join(ids, ","))
		del = append(del, "vmid", "pool")
	default:
		return nil, errors.New("nieprawidłowy wybór maszyn")
	}
	if j.Storage != nil {
		if !reStorage.MatchString(*j.Storage) {
			return nil, errors.New("nieprawidłowy magazyn")
		}
		f.Set("storage", *j.Storage)
	}
	if j.Mode != nil {
		if !slices.Contains([]string{"snapshot", "suspend", "stop"}, *j.Mode) {
			return nil, errors.New("nieprawidłowy tryb")
		}
		f.Set("mode", *j.Mode)
	}
	if j.Compress != nil {
		if !slices.Contains([]string{"0", "gzip", "lzo", "zstd"}, *j.Compress) {
			return nil, errors.New("nieprawidłowa kompresja")
		}
		f.Set("compress", *j.Compress)
	}
	if j.Prune != nil {
		var p []string
		for _, k := range pruneKeys {
			v := strings.TrimSpace(j.Prune[k])
			if v == "" || v == "0" {
				continue
			}
			if n, err := strconv.Atoi(v); err != nil || n < 1 || n > 9999 {
				return nil, errors.New("ile trzymać: liczby od 1 do 9999 albo puste")
			}
			p = append(p, k+"="+v)
		}
		for k := range j.Prune {
			if !slices.Contains(pruneKeys, k) {
				return nil, errors.New("nieznana reguła przechowywania")
			}
		}
		if len(p) == 0 {
			del = append(del, "prune-backups")
		} else {
			f.Set("prune-backups", strings.Join(p, ","))
		}
	}
	if create {
		if f.Get("all") == "0" {
			f.Del("all")
		}
		if f.Get("enabled") == "" {
			f.Set("enabled", "1")
		}
		if f.Get("mode") == "" {
			f.Set("mode", "snapshot")
		}
		return f, nil
	}
	if len(f) == 0 && len(del) == 0 {
		return nil, errors.New("bez zmian")
	}
	if len(del) > 0 {
		f.Set("delete", strings.Join(del, ","))
	}
	return f, nil
}

// pveCall – wywołanie API, a gdy token nie ma do tego praw – to samo przez pvesh na hoście (Baldur ma tam SSH)
func (a *App) pveCall(ctx context.Context, method, path string, f url.Values) (json.RawMessage, error) {
	c := a.api()
	if c == nil {
		return nil, errors.New("brak API Proxmoxa – wpisz adres i token w Ustawieniach")
	}
	raw, err := c.Call(ctx, method, path, f)
	if err == nil || FakeAPI != nil || a.Config().Pve == "" {
		return raw, err
	}
	verb := map[string]string{http.MethodPut: "set", http.MethodPost: "create", http.MethodDelete: "delete"}[method]
	if verb == "" {
		return raw, err
	}
	cmd := "pvesh " + verb + " " + shq(path)
	keys := make([]string, 0, len(f))
	for k := range f {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		cmd += " --" + k + " " + shq(f.Get(k))
	}
	var last string
	code, rerr := a.run.Run(ctx, a.Config().Pve, cmd+" 2>&1", nil, func(l string) {
		// po błędzie pvesh dopisuje swoją składnię; ważna jest linia przed nią
		if l = strings.TrimSpace(l); l != "" && !(last != "" && strings.HasPrefix(l, "pvesh ")) {
			last = l
		}
	})
	switch {
	case rerr == nil && code == 0:
		return nil, nil
	case last != "" && rerr == nil:
		return nil, errors.New(last)
	}
	return nil, err
}

// bkNote – opis każdej kopii: nazwa i numer maszyny. Bez niego kopie w Proxmoxie i na serwerze kopii są bezimienne
const bkNote = "{{guestname}} {{vmid}}"

// BackupNames – dopisuje nazwę maszyny do kopii ze wszystkich zadań, które jej nie mają; zwraca liczbę poprawionych zadań
func (a *App) BackupNames() (int, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(a.ctx), 60*time.Second)
	defer cancel()
	c := a.api()
	if c == nil {
		return 0, errors.New("brak API Proxmoxa – wpisz adres i token w Ustawieniach")
	}
	raw, err := c.Get(ctx, "/cluster/backup")
	if err != nil {
		return 0, err
	}
	n := 0
	for _, j := range pickList(raw, []string{"id", "storage", "notes-template"}) {
		id, _ := j["id"].(string)
		if t, _ := j["notes-template"].(string); t != "" || !reJobID.MatchString(id) {
			continue
		}
		f := url.Values{"notes-template": {bkNote}}
		if sto, _ := j["storage"].(string); sto != "" { // Proxmox przyjmuje notes-template tylko razem z magazynem
			f.Set("storage", sto)
		}
		if _, err := a.pveCall(ctx, http.MethodPut, "/cluster/backup/"+url.PathEscape(id), f); err != nil {
			log.Printf("backup job %s: notes failed: %v", id, err)
			return n, err
		}
		log.Printf("backup job %s: guest name added to notes", id)
		n++
	}
	return n, nil
}

// BackupCreate – nowe zadanie kopii w Proxmoxie (numer nadaje Proxmox)
func (a *App) BackupCreate(j BackupJob) error {
	f, err := backupFields(j, true)
	if err != nil {
		return err
	}
	f.Set("notes-template", bkNote)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(a.ctx), 40*time.Second)
	defer cancel()
	if _, err = a.pveCall(ctx, http.MethodPost, "/cluster/backup", f); err != nil {
		log.Printf("backup job: create failed: %v", err)
		return err
	}
	log.Printf("backup job: created (%s)", f.Get("schedule"))
	return nil
}

// BackupDelete – usuwa zadanie; kopie, które już zrobiło, zostają
func (a *App) BackupDelete(id string) error {
	if !reJobID.MatchString(id) {
		return errors.New("nieprawidłowe zadanie")
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(a.ctx), 40*time.Second)
	defer cancel()
	if _, err := a.pveCall(ctx, http.MethodDelete, "/cluster/backup/"+url.PathEscape(id), nil); err != nil {
		log.Printf("backup job %s: delete failed: %v", id, err)
		return err
	}
	log.Printf("backup job %s: deleted", id)
	return nil
}

// BackupSave – zapis zmian w istniejącym zadaniu: przez API, a gdy token nie ma do tego praw – przez pvesh na hoście
func (a *App) BackupSave(j BackupJob) error {
	f, err := backupForm(j)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(a.ctx), 40*time.Second)
	defer cancel()
	_, err = a.pveCall(ctx, http.MethodPut, "/cluster/backup/"+url.PathEscape(j.ID), f)
	if err != nil {
		log.Printf("backup job %s: save failed: %v", j.ID, err)
		return err
	}
	log.Printf("backup job %s: saved (%s)", j.ID, strings.Join(slices.Sorted(func(yield func(string) bool) {
		for k := range f {
			if !yield(k) {
				return
			}
		}
	}), ", "))
	return nil
}

// parametry zadania, które idą do jednorazowego uruchomienia (jak „Uruchom teraz” w Proxmoxie)
var bkRunKeys = []string{"all", "vmid", "exclude", "pool", "storage", "mode", "compress", "prune-backups", "notes-template", "protected", "pigz", "zstd",
	"bwlimit", "ionice", "fleecing", "performance", "notification-mode", "mailto", "mailnotification", "exclude-path", "stdexcludes", "lockwait", "stopwait"}

// BackupRun – uruchamia zadanie od razu; zwraca numer zadania Proxmoxa (UPID) i ewentualną uwagę dla człowieka
func (a *App) BackupRun(id string) (upid, note string, err error) {
	c := a.api()
	if c == nil {
		return "", "", errors.New("brak API Proxmoxa – wpisz adres i token w Ustawieniach")
	}
	if !reJobID.MatchString(id) {
		return "", "", errors.New("nieprawidłowe zadanie")
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(a.ctx), 30*time.Second)
	defer cancel()
	raw, err := c.Get(ctx, "/cluster/backup/"+url.PathEscape(id))
	if err != nil {
		return "", "", err
	}
	var job map[string]any
	if json.Unmarshal(raw, &job) != nil {
		return "", "", errors.New("Proxmox nie podał zadania")
	}
	form := url.Values{}
	for _, k := range bkRunKeys {
		switch v := job[k].(type) {
		case string:
			form.Set(k, v)
		case float64:
			form.Set(k, strconv.FormatFloat(v, 'f', -1, 64))
		case bool:
			form.Set(k, map[bool]string{true: "1", false: "0"}[v])
		case map[string]any: // nowsze wersje podają reguły przechowywania jako obiekt
			var p []string
			for _, pk := range pruneKeys {
				if x, ok := v[pk]; ok {
					p = append(p, pk+"="+strings.Trim(fmt.Sprint(x), `"`))
				}
			}
			if len(p) > 0 {
				form.Set(k, strings.Join(p, ","))
			}
		}
	}
	if form.Get("notes-template") == "" {
		form.Set("notes-template", bkNote)
	}
	if form.Get("all") == "0" {
		form.Del("all")
	}
	if form.Get("vmid") == "" && form.Get("all") == "" && form.Get("pool") == "" {
		return "", "", errors.New("zadanie nie ma maszyn")
	}
	raw, err = c.Call(ctx, http.MethodPost, c.NodePath()+"/vzdump", form)
	// Reguły przechowywania w poleceniu wymagają prawa Datastore.Allocate na magazynie. Bez niego kopia rusza
	// bez sprzątania starych – zrobi je najbliższy przebieg z harmonogramu.
	if err != nil && form.Get("prune-backups") != "" && strings.Contains(err.Error(), "Datastore.Allocate") {
		form.Del("prune-backups")
		if raw, err = c.Call(ctx, http.MethodPost, c.NodePath()+"/vzdump", form); err == nil {
			note = "Kopia uruchomiona bez usuwania starych kopii – token nie ma prawa Datastore.Allocate na magazynie. Stare kopie usunie najbliższy przebieg z harmonogramu."
		}
	}
	if err == nil && json.Unmarshal(raw, &upid) != nil {
		err = errors.New("Proxmox nie podał numeru zadania – sprawdź listę zadań")
	}
	if err != nil {
		log.Printf("backup job %s: run failed: %v", id, err)
		return "", "", err
	}
	log.Printf("backup job %s: started (%s)", id, upid)
	return upid, note, nil
}
