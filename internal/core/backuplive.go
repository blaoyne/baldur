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
	"strconv"
	"strings"
	"time"
)

// Kopia na żywo: przebieg zadania vzdump w tym samym kształcie co zadanie Baldura (kolejka maszyn i ich linie),
// żeby okienko na dole ekranu było to samo co przy aktualizacji.

type LiveJob struct {
	ID       string   `json:"id"` // numer zadania Proxmoxa; konto podglądu dostaje "kopia"
	Kind     string   `json:"kind"`
	Title    string   `json:"title"`
	Running  bool     `json:"running"`
	Started  int64    `json:"started"`
	Finished int64    `json:"finished"`
	Queue    []*QItem `json:"queue"`
	Lines    []string `json:"lines"`
	Stop     bool     `json:"stop"`
	Result   string   `json:"result"`
	Ok       bool     `json:"ok"`
}

var (
	reVzJob   = regexp.MustCompile(`starting new backup job: vzdump (.*)$`)
	reVzStart = regexp.MustCompile(`Starting Backup of VM (\d+) \((\w+)\)`)
	reVzDone  = regexp.MustCompile(`Finished Backup of VM (\d+) \(([0-9:]+)\)`)
	reVzFail  = regexp.MustCompile(`Backup of VM (\d+) failed - (.*)$`)
)

func vzKind(t string) string {
	switch t {
	case "qemu":
		return "VM"
	case "lxc":
		return "CT"
	}
	return ""
}

// parseVzdump – kolejka maszyn z logu vzdump; running=false zamyka maszynę, która została „w trakcie”
func parseVzdump(lines []string, running bool) []*QItem {
	var q []*QItem
	by := map[string]*QItem{}
	add := func(id, kind string) *QItem {
		if it := by[id]; it != nil {
			if kind != "" {
				it.Kind = kind
			}
			return it
		}
		it := &QItem{Key: "bk" + id, Kind: kind, ID: id, State: "wait", Steps: []Step{}, Log: []string{}}
		by[id] = it
		q = append(q, it)
		return it
	}
	var cur *QItem
	for _, l := range lines {
		if m := reVzJob.FindStringSubmatch(l); m != nil && len(q) == 0 {
			for _, f := range strings.Fields(m[1]) {
				if strings.HasPrefix(f, "--") {
					break
				}
				if n, err := strconv.Atoi(f); err == nil && n >= 100 {
					add(f, "")
				}
			}
			continue
		}
		if m := reVzStart.FindStringSubmatch(l); m != nil {
			cur = add(m[1], vzKind(m[2]))
			cur.State = "run"
		}
		if cur != nil {
			cur.Log = append(cur.Log, l)
		}
		if m := reVzDone.FindStringSubmatch(l); m != nil {
			if it := by[m[1]]; it != nil {
				it.State, it.Note = "ok", m[2]
			}
			cur = nil
		} else if m := reVzFail.FindStringSubmatch(l); m != nil {
			it := add(m[1], "")
			it.State, it.Note = "err", m[2]
			if cur == nil {
				it.Log = append(it.Log, l)
			}
			cur = nil
		}
	}
	for _, it := range q {
		if it.State == "run" && !running {
			it.State, it.Note = "err", "przerwane"
		}
		if n := len(it.Log); n > 0 {
			st := map[string]string{"run": "run", "ok": "ok", "err": "err"}[it.State]
			it.Steps = []Step{{Text: strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(it.Log[n-1], "INFO: "), "ERROR: ")), State: st}}
		}
	}
	return q
}

// BackupLive – przebieg kopii; upid pusty = ta, która właśnie trwa (nil, gdy żadna). full=false: bez linii (konto podglądu).
func (a *App) BackupLive(upid string, full bool) (*LiveJob, error) {
	c := a.api()
	if c == nil {
		return nil, errors.New("brak API Proxmoxa")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	n := c.NodePath()
	if upid == "" {
		raw, err := c.Get(ctx, n+"/tasks?typefilter=vzdump&source=active&limit=10")
		if err != nil {
			return nil, err
		}
		var l []struct {
			UPID    string `json:"upid"`
			Endtime int64  `json:"endtime"`
			Status  string `json:"status"`
		}
		_ = json.Unmarshal(raw, &l)
		for _, t := range l {
			if t.Endtime == 0 && t.Status == "" && reUPID.MatchString(t.UPID) {
				upid = t.UPID
				break
			}
		}
		if upid == "" {
			return nil, nil
		}
	}
	if !reUPID.MatchString(upid) || !strings.Contains(upid, ":vzdump:") {
		return nil, errors.New("nieprawidłowy numer zadania")
	}
	t := n + "/tasks/" + url.PathEscape(upid)
	m, err := gather(ctx, c, [][3]string{{"status", t + "/status", ""}, {"log", t + "/log?start=0&limit=5000", "opt"}})
	if err != nil {
		return nil, err
	}
	var st struct {
		Status     string `json:"status"`
		Exitstatus string `json:"exitstatus"`
		Starttime  int64  `json:"starttime"`
	}
	raw, _ := m["status"].(json.RawMessage)
	_ = json.Unmarshal(raw, &st)
	var lg []struct {
		T string `json:"t"`
	}
	raw, _ = m["log"].(json.RawMessage)
	_ = json.Unmarshal(raw, &lg)
	lines := make([]string, 0, len(lg))
	for _, x := range lg {
		if x.T != "" && x.T != "no content" {
			lines = append(lines, x.T)
		}
	}
	j := &LiveJob{ID: upid, Kind: "backup", Running: st.Status != "stopped", Started: st.Starttime, Lines: lines}
	if j.Started == 0 { // numer zadania ma czas startu szesnastkowo w piątym polu
		if p := strings.Split(upid, ":"); len(p) > 4 {
			j.Started, _ = strconv.ParseInt(p[4], 16, 64)
		}
	}
	j.Queue = parseVzdump(lines, j.Running)
	if j.Queue == nil {
		j.Queue = []*QItem{}
	}
	if !j.Running {
		j.Ok = strings.HasPrefix(st.Exitstatus, "OK")
		j.Result = st.Exitstatus
		switch {
		case j.Ok:
			j.Result = "kopia gotowa ✓"
		case strings.Contains(st.Exitstatus, "interrupted"):
			j.Result = "kopia przerwana"
		case st.Exitstatus == "job errors":
			j.Result = "kopia nieudana"
		}
		j.Finished = time.Now().Unix()
		a.mu.Lock()
		if a.liveEnd == nil {
			a.liveEnd = map[string]int64{}
		}
		if e := a.liveEnd[upid]; e != 0 {
			j.Finished = e
		} else {
			a.liveEnd[upid] = j.Finished
		}
		a.mu.Unlock()
	}
	if !full {
		j.ID, j.Lines = "kopia", []string{}
		if !j.Running && !j.Ok {
			j.Result = viewErr
		}
		for _, it := range j.Queue {
			it.Log, it.Steps = []string{}, []Step{}
			if it.State == "err" {
				it.Note = ""
			}
		}
	}
	return j, nil
}

// BackupStop – przerywa trwającą kopię (jak „Zatrzymaj” przy zadaniu w Proxmoxie)
func (a *App) BackupStop(upid string) error {
	if !reUPID.MatchString(upid) || !strings.Contains(upid, ":vzdump:") {
		return errors.New("nieprawidłowy numer zadania")
	}
	c := a.api()
	if c == nil {
		return errors.New("brak API Proxmoxa – wpisz adres i token w Ustawieniach")
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(a.ctx), 30*time.Second)
	defer cancel()
	if _, err := a.pveCall(ctx, http.MethodDelete, c.NodePath()+"/tasks/"+upid, nil); err != nil {
		log.Printf("backup: stop failed: %v", err)
		return err
	}
	log.Printf("backup: stopped by user")
	return nil
}

var reBkVolid = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}:backup/[A-Za-z0-9._:/-]{5,200}$`)

// BackupRemove – usuwa jedną kopię maszyny z magazynu. Kopia musi należeć do tej maszyny;
// chronionej Proxmox sam nie pozwoli usunąć. Gdy token nie ma do tego praw – to samo przez pvesm na hoście.
func (a *App) BackupRemove(id int, volid string) error {
	if id < 100 || !reBkVolid.MatchString(volid) || strings.Contains(volid, "..") ||
		!(strings.Contains(volid, fmt.Sprintf("/%d/", id)) || strings.Contains(volid, fmt.Sprintf("-%d-", id))) {
		return errors.New("nieprawidłowa kopia")
	}
	c := a.api()
	if c == nil {
		return errors.New("brak API Proxmoxa – wpisz adres i token w Ustawieniach")
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(a.ctx), 60*time.Second)
	defer cancel()
	sto := volid[:strings.Index(volid, ":")]
	_, err := c.Call(ctx, http.MethodDelete, c.NodePath()+"/storage/"+url.PathEscape(sto)+"/content/"+url.PathEscape(volid), nil)
	if err != nil && FakeAPI == nil && a.Config().Pve != "" {
		var last string
		code, rerr := a.run.Run(ctx, a.Config().Pve, "pvesm free "+shq(volid)+" 2>&1", nil, func(l string) {
			if strings.TrimSpace(l) != "" {
				last = l
			}
		})
		switch {
		case rerr == nil && code == 0:
			err = nil
		case rerr == nil && last != "":
			err = errors.New(last)
		}
	}
	if err != nil {
		log.Printf("backup: removing a copy of %d failed: %v", id, err)
		return err
	}
	log.Printf("backup: a copy of %d removed by user", id)
	return nil
}

// bkOf – kopia maszyny o tym numerze (kontener albo maszyna wirtualna), w PBS albo w pliku
func bkOf(id int, volid string) bool {
	return id >= 100 && reBkVolid.MatchString(volid) && !strings.Contains(volid, "..") &&
		(strings.Contains(volid, fmt.Sprintf("/%d/", id)) || strings.Contains(volid, fmt.Sprintf("-%d-", id)))
}

// guestGone – czy maszyny o tym numerze na pewno już nie ma w całym klastrze. Pyta host, nie API: token z małymi
// prawami nie widzi wszystkich maszyn i istniejąca wyglądałaby na usuniętą.
func (a *App) guestGone(ctx context.Context, id int) error {
	pve := a.Config().Pve
	if pve == "" {
		return errors.New("brak hosta Proxmox VE w ustawieniach")
	}
	var b strings.Builder
	if _, err := a.run.Run(ctx, pve, "cat /etc/pve/.vmlist", nil, func(l string) { b.WriteString(l) }); err != nil {
		return err
	}
	var l struct {
		Ids map[string]json.RawMessage `json:"ids"`
	}
	if json.Unmarshal([]byte(b.String()), &l) != nil || l.Ids == nil {
		return errors.New("nie udało się sprawdzić listy maszyn na hoście")
	}
	if _, ok := l.Ids[strconv.Itoa(id)]; ok {
		return errors.New("ta maszyna dalej istnieje – jej kopie usuwa się pojedynczo")
	}
	return nil
}

// BackupPurge – usuwa podane kopie maszyny, której już nie ma. Zwraca, ile usunięto; staje na pierwszym błędzie.
func (a *App) BackupPurge(id int, volids []string) (map[string]any, error) {
	if len(volids) == 0 || len(volids) > 50 {
		return nil, errors.New("nieprawidłowa kopia")
	}
	for _, v := range volids {
		if !bkOf(id, v) {
			return nil, errors.New("nieprawidłowa kopia")
		}
	}
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	defer cancel()
	if err := a.guestGone(ctx, id); err != nil {
		return nil, err
	}
	n := 0
	for _, v := range volids {
		if err := a.BackupRemove(id, v); err != nil {
			return map[string]any{"n": n, "err": err.Error()}, nil
		}
		n++
	}
	return map[string]any{"n": n}, nil
}

// BackupProtect – ochrona kopii: chronionej nie usunie ani retencja, ani nikt ręcznie
func (a *App) BackupProtect(id int, volid string, on bool) error {
	if !bkOf(id, volid) {
		return errors.New("nieprawidłowa kopia")
	}
	c := a.api()
	if c == nil {
		return errors.New("brak API Proxmoxa – wpisz adres i token w Ustawieniach")
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(a.ctx), 60*time.Second)
	defer cancel()
	base := c.NodePath() + "/storage/" + volid[:strings.Index(volid, ":")] + "/content/"
	_, err := c.Call(ctx, http.MethodPut, base+url.PathEscape(volid), url.Values{"protected": {b01(on)}})
	if err != nil && FakeAPI == nil && a.Config().Pve != "" { // token bez praw do magazynu
		last := ""
		code, rerr := a.run.Run(ctx, a.Config().Pve, "pvesh set "+shq(base+volid)+" --protected "+b01(on)+" 2>&1", nil, func(l string) {
			if l = strings.TrimSpace(l); l != "" && !(last != "" && strings.HasPrefix(l, "pvesh ")) {
				last = l
			}
		})
		if rerr == nil && code == 0 {
			err = nil
		} else if rerr == nil && last != "" {
			err = errors.New(last)
		}
	}
	if err != nil {
		return err
	}
	log.Printf("backup: a copy of %d protected=%v", id, on)
	return nil
}
