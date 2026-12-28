package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Serwer kopii (Proxmox Backup Server) – tylko odczyt, przez SSH, które Baldur i tak ma do aktualizacji.
// Jedno połączenie pyta o wszystko naraz; każda część może się nie udać osobno (starsze wersje nie znają niektórych ścieżek).

// pola, które idą do przeglądarki
var (
	pbsJobKeys   = []string{"id", "store", "ns", "remote", "remote-store", "schedule", "sync-direction", "comment", "next-run", "last-run-state", "last-run-endtime", "last-run-upid"}
	pbsStoreKeys = []string{"store", "total", "used", "avail", "estimated-full-date", "error"}
	pbsTaskKeys  = []string{"upid", "worker_type", "worker_id", "starttime", "endtime", "status"}
	pbsCertKeys  = []string{"filename", "subject", "notafter", "notbefore"}
)

// rePbsUPID – numery zadań PBS mają w nazwach ukośniki wsteczne (\x3a zamiast dwukropka)
var rePbsUPID = regexp.MustCompile(`^UPID:[A-Za-z0-9:._@!\\-]{10,400}$`)

const pbsScript = `g() { echo "@@$1"; shift; proxmox-backup-debug api get "$@" --output-format json 2>/dev/null || echo "@@ERR"; echo; }
g stores /status/datastore-usage
echo "@@sync"; { proxmox-backup-debug api get /admin/sync --sync-direction all --output-format json 2>/dev/null || proxmox-backup-debug api get /admin/sync --output-format json 2>/dev/null || echo "@@ERR"; }; echo
g verify /admin/verify
g prune /admin/prune
g gc /admin/gc
g tasks /nodes/localhost/tasks --limit 40
g cert /nodes/localhost/certificates/info
echo "@@end"`

// parseSections – wynik skryptu: @@nazwa, a pod nią JSON (albo @@ERR)
func parseSections(out []string) map[string]json.RawMessage {
	res := map[string]json.RawMessage{}
	name, buf := "", []string{}
	flush := func() {
		if name != "" && name != "end" {
			s := strings.TrimSpace(strings.Join(buf, "\n"))
			if s != "" && !strings.Contains(s, "@@ERR") && json.Valid([]byte(s)) {
				res[name] = json.RawMessage(s)
			}
		}
		buf = buf[:0]
	}
	for _, l := range out {
		if strings.HasPrefix(l, "@@") && l != "@@ERR" {
			flush()
			name = strings.TrimPrefix(l, "@@")
			continue
		}
		buf = append(buf, l)
	}
	flush()
	return res
}

// PbsInfo – stan serwera kopii: magazyny, zadania (synchronizacja, weryfikacja, usuwanie starych, zwalnianie miejsca),
// ostatnie zadania i certyfikat. full=false (konto podglądu): bez numerów zadań, czyli bez logów.
func (a *App) PbsInfo(full bool) (map[string]any, error) {
	spec := a.Config().Pbs
	if spec == "" {
		return nil, errors.New("brak serwera kopii – wpisz adres PBS w Ustawieniach")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 40*time.Second)
	defer cancel()
	var out []string
	code, err := a.run.Run(ctx, spec, "sh -c "+shq(pbsScript), nil, func(l string) { out = append(out, strings.TrimRight(l, "\r")) })
	if err != nil {
		return nil, err
	}
	sec := parseSections(out)
	if code != 0 && len(sec) == 0 || len(sec) == 0 {
		return nil, errors.New("serwer kopii nie odpowiedział na pytanie o stan (potrzebny PBS 2.1 lub nowszy)")
	}
	jobs := []map[string]any{}
	for _, kind := range []string{"sync", "verify", "prune", "gc"} {
		keys := pbsJobKeys
		for _, j := range pickList(sec[kind], keys) {
			j["kind"] = kind
			if kind == "gc" && j["schedule"] == nil && anyInt(j["last-run-endtime"]) == 0 {
				continue // magazyn bez harmonogramu zwalniania miejsca i bez żadnego przebiegu
			}
			if !full {
				delete(j, "last-run-upid")
				delete(j, "comment")
				if s, _ := j["last-run-state"].(string); s != "" && !strings.HasPrefix(s, "OK") && !strings.HasPrefix(s, "WARN") {
					j["last-run-state"] = "error"
				}
			}
			jobs = append(jobs, j)
		}
	}
	tasks := pickList(sec["tasks"], pbsTaskKeys)
	sort.SliceStable(tasks, func(i, k int) bool { return anyInt(tasks[i]["starttime"]) > anyInt(tasks[k]["starttime"]) })
	a.mu.Lock()
	stale := pbsStale(tasks, a.pbsReloadAt)
	a.mu.Unlock()
	if !full {
		for _, t := range tasks {
			delete(t, "upid")
			if s, _ := t["status"].(string); s != "" && !strings.HasPrefix(s, "OK") && !strings.HasPrefix(s, "WARN") {
				t["status"] = "error"
			}
		}
	}
	var cert map[string]any
	for _, c := range pickList(sec["cert"], pbsCertKeys) {
		if f, _ := c["filename"].(string); cert == nil || f == "proxy.pem" {
			cert = c
		}
	}
	if cert != nil && !full {
		delete(cert, "subject")
	}
	missing := []string{}
	for _, k := range []string{"stores", "sync", "verify", "prune", "gc", "tasks", "cert"} {
		if _, ok := sec[k]; !ok {
			missing = append(missing, k)
		}
	}
	res := map[string]any{"stores": pickList(sec["stores"], pbsStoreKeys), "jobs": jobs, "tasks": tasks, "cert": cert, "missing": missing, "at": time.Now().Unix(), "stale": stale}
	a.noteProblems("pbs", pbsProblems(res, time.Now()))
	return res, nil
}

// PbsTask – stan i log jednego zadania PBS, w tym samym kształcie co zadanie Proxmoxa (okno „Log”)
func (a *App) PbsTask(upid string) (map[string]any, error) {
	spec := a.Config().Pbs
	if spec == "" {
		return nil, errors.New("brak serwera kopii – wpisz adres PBS w Ustawieniach")
	}
	if !rePbsUPID.MatchString(upid) {
		return nil, errors.New("nieprawidłowy numer zadania")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	defer cancel()
	p := "/nodes/localhost/tasks/" + upid
	cmd := `echo "@@status"; proxmox-backup-debug api get ` + shq(p+"/status") + ` --output-format json 2>/dev/null || echo "@@ERR"; echo; echo "@@log"; proxmox-backup-debug api get ` + shq(p+"/log") + ` --limit 3000 --output-format json 2>/dev/null || echo "@@ERR"; echo; echo "@@end"`
	var out []string
	if _, err := a.run.Run(ctx, spec, "sh -c "+shq(cmd), nil, func(l string) { out = append(out, strings.TrimRight(l, "\r")) }); err != nil {
		return nil, err
	}
	sec := parseSections(out)
	if sec["status"] == nil {
		return nil, errors.New("serwer kopii nie podał stanu zadania")
	}
	lg := sec["log"]
	if lg == nil {
		lg = json.RawMessage("[]")
	}
	return map[string]any{"status": sec["status"], "log": lg}, nil
}

// PbsStop – przerywa na serwerze kopii zadanie, które da się bezpiecznie przerwać: sprawdzanie, synchronizację, usuwanie
// starych kopii albo zwalnianie miejsca. Kopii, którą właśnie wysyła Proxmox, nie dotyka.
func (a *App) PbsStop(upid string) error {
	spec := a.Config().Pbs
	if spec == "" {
		return errors.New("brak serwera kopii – wpisz adres PBS w Ustawieniach")
	}
	if p := strings.Split(upid, ":"); !rePbsUPID.MatchString(upid) || len(p) < 7 || !rePbsStop.MatchString(p[6]) {
		return errors.New("tego zadania nie da się stąd przerwać")
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(a.ctx), 40*time.Second)
	defer cancel()
	last := ""
	code, err := a.run.Run(ctx, spec, "sh -c "+shq("proxmox-backup-manager task stop "+shq(upid)+" 2>&1"), nil, func(l string) {
		if l = strings.TrimSpace(l); l != "" {
			last = l
		}
	})
	if err != nil {
		return err
	}
	if code != 0 {
		return errors.New("serwer kopii nie przerwał zadania: " + last)
	}
	log.Printf("backup server: task stopped by user")
	return nil
}

var (
	rePbsStop  = regexp.MustCompile(`^(verif[a-z_]*|sync[a-z]*|prune[a-z]*|garbage_collection)$`)
	rePbsJob   = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{2,63}$`)
	rePbsStore = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{1,31}$`)
	rePbsFind  = regexp.MustCompile(`UPID:[A-Za-z0-9:._@!\\-]{10,400}`)
)

// PbsRun – uruchamia od ręki zadanie serwera kopii (to samo co „Wykonaj” w jego panelu) i zwraca numer zadania do logu.
// kind: sync | verify | prune – id to numer zadania; gc – id to magazyn. Serwer kopii robi je sam, Baldur nie czeka na koniec.
func (a *App) PbsRun(kind, id string) (string, error) {
	spec := a.Config().Pbs
	if spec == "" {
		return "", errors.New("brak serwera kopii – wpisz adres PBS w Ustawieniach")
	}
	var path string
	switch {
	case (kind == "sync" || kind == "verify" || kind == "prune") && rePbsJob.MatchString(id):
		path = "/admin/" + kind + "/" + id + "/run"
	case kind == "gc" && rePbsStore.MatchString(id):
		path = "/admin/datastore/" + id + "/gc"
	default:
		return "", errors.New("nieprawidłowe zadanie")
	}
	return a.pbsStart(spec, kind, "proxmox-backup-debug api create "+shq(path)+" --output-format json 2>&1")
}

// PbsSchedule – zmienia godziny zadania na serwerze kopii; pusty zapis = tylko ręcznie. Reszta zadania zostaje bez zmian.
func (a *App) PbsSchedule(kind, id, sch string) error {
	spec := a.Config().Pbs
	if spec == "" {
		return errors.New("brak serwera kopii – wpisz adres PBS w Ustawieniach")
	}
	sch = strings.Join(strings.Fields(sch), " ")
	if sch != "" && !reSchedule.MatchString(sch) {
		return errors.New("harmonogram: np. 01:30, sun 03:30, mon..fri 02:00 albo *-*-01 04:00")
	}
	opt := "schedule"
	var cmd string
	switch {
	case (kind == "sync" || kind == "verify" || kind == "prune") && rePbsJob.MatchString(id):
		cmd = "proxmox-backup-manager " + kind + "-job update " + shq(id)
	case kind == "gc" && rePbsStore.MatchString(id):
		cmd, opt = "proxmox-backup-manager datastore update "+shq(id), "gc-schedule"
	default:
		return errors.New("nieprawidłowe zadanie")
	}
	if sch == "" {
		cmd += " --delete " + opt
	} else {
		cmd += " --" + opt + " " + shq(sch)
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(a.ctx), 40*time.Second)
	defer cancel()
	last := ""
	code, err := a.run.Run(ctx, spec, "sh -c "+shq(cmd+" 2>&1"), nil, func(l string) {
		if l = strings.TrimSpace(l); l != "" {
			last = l
		}
	})
	if err != nil {
		return err
	}
	if code != 0 {
		if last == "" {
			last = fmt.Sprintf("kod %d", code)
		}
		return errors.New("serwer kopii nie przyjął zmiany: " + last)
	}
	log.Printf("backup server: %s schedule changed by user", kind)
	return nil
}

var reBkSnap = regexp.MustCompile(`^([A-Za-z0-9._-]{1,64}):backup/(ct|vm|host)/([A-Za-z0-9_][A-Za-z0-9._-]{0,63})/(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ)$`)

// BackupVerify – sprawdza na serwerze kopii jedną kopię maszyny (sumy kontrolne wszystkich jej części), także już
// zweryfikowaną. Nazwa magazynu na serwerze kopii bywa inna niż w Proxmoxie, więc bierze ją z definicji magazynu.
// all: zamiast jednej kopii wszystkie tej maszyny, które nie były jeszcze sprawdzone (volid wskazuje magazyn i maszynę).
func (a *App) BackupVerify(id int, volid string, all bool) (string, error) {
	m := reBkSnap.FindStringSubmatch(volid)
	if m == nil || m[3] != strconv.Itoa(id) {
		return "", errors.New("sprawdzić da się tylko kopię z serwera kopii (PBS)")
	}
	at, err := time.Parse(time.RFC3339, m[4])
	if err != nil {
		return "", errors.New("nieprawidłowa kopia")
	}
	cfg := a.Config()
	if cfg.Pbs == "" {
		return "", errors.New("brak serwera kopii – wpisz adres PBS w Ustawieniach")
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(a.ctx), 40*time.Second)
	defer cancel()
	var js strings.Builder
	if _, err := a.run.Run(ctx, cfg.Pve, "pvesh get /storage/"+shq(m[1])+" --output-format json 2>/dev/null", nil, func(l string) { js.WriteString(l) }); err != nil {
		return "", err
	}
	var st struct{ Type, Datastore, Namespace string }
	if json.Unmarshal([]byte(js.String()), &st) != nil || st.Type != "pbs" || !rePbsStore.MatchString(st.Datastore) {
		return "", errors.New("sprawdzić da się tylko kopię z serwera kopii (PBS)")
	}
	cmd := "proxmox-backup-debug api create " + shq("/admin/datastore/"+st.Datastore+"/verify") + " --backup-type " + m[2] + " --backup-id " + shq(m[3]) +
		" --ignore-verified " + strconv.FormatBool(all)
	if !all {
		cmd += " --backup-time " + strconv.FormatInt(at.Unix(), 10)
	}
	if st.Namespace != "" {
		cmd += " --ns " + shq(st.Namespace)
	}
	return a.pbsStart(cfg.Pbs, "verify", cmd+" --output-format json 2>&1")
}

// pbsStart – uruchamia zadanie na serwerze kopii i oddaje jego UPID
func (a *App) pbsStart(spec, kind, cmd string) (string, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(a.ctx), 40*time.Second)
	defer cancel()
	var out []string
	_, err := a.run.Run(ctx, spec, "sh -c "+shq(cmd), nil, func(l string) {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	})
	if err != nil {
		return "", err
	}
	if u := rePbsFind.FindString(strings.Join(out, "\n")); u != "" {
		log.Printf("backup server: %s job started by user", kind)
		return strings.ReplaceAll(u, `\\`, `\`), nil // odpowiedź to JSON: „\x3a” w numerze zadania przychodzi z podwójnym ukośnikiem
	}
	msg := "serwer kopii nie uruchomił zadania"
	if len(out) > 0 {
		msg += ": " + out[len(out)-1]
	}
	log.Printf("backup server: %s job did not start", kind)
	return "", errors.New(msg)
}

// pbsStale – czy ostatnia kopia przyjmowana przez serwer kopii padła na nieważnym uchwycie pliku blokady magazynu
// (ESTALE: magazyn leży na udziale sieciowym, a serwer plików unieważnił otwarty plik). Dopóki usługa kopii nie otworzy
// magazynu na nowo, każda kopia kończy się tak samo. since: kiedy Baldur ostatnio przeładował usługę.
func pbsStale(tasks []map[string]any, since int64) bool {
	for _, t := range tasks { // od najnowszego
		if wt, _ := t["worker_type"].(string); wt != "backup" || anyInt(t["endtime"]) == 0 {
			continue
		}
		st, _ := t["status"].(string)
		return anyInt(t["endtime"]) > since && (strings.Contains(st, "ESTALE") || strings.Contains(st, "Stale file handle"))
	}
	return false
}

// PbsReload – przeładowuje usługę kopii na serwerze kopii: nowy proces otwiera magazyny od zera, a zadania w toku
// kończą się w starym. To samo co „systemctl reload proxmox-backup-proxy”.
func (a *App) PbsReload() error {
	spec := a.Config().Pbs
	if spec == "" {
		return errors.New("brak serwera kopii – wpisz adres PBS w Ustawieniach")
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(a.ctx), 60*time.Second)
	defer cancel()
	var last string
	code, err := a.run.Run(ctx, spec, "systemctl reload proxmox-backup-proxy 2>&1", nil, func(l string) {
		if strings.TrimSpace(l) != "" {
			last = strings.TrimSpace(l)
		}
	})
	if err == nil && code != 0 {
		err = errors.New("serwer kopii nie przeładował usługi")
		if last != "" {
			err = errors.New("serwer kopii nie przeładował usługi: " + last)
		}
	}
	if err != nil {
		log.Printf("backup server: service reload failed: %v", err)
		return err
	}
	a.mu.Lock()
	a.pbsReloadAt = time.Now().Unix()
	a.mu.Unlock()
	log.Printf("backup server: service reloaded by user")
	return nil
}
