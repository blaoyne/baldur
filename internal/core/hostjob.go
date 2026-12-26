package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/blaoyne/baldur/internal/config"
)

// Kolejka aktualizacji przeżywa restart Baldura: każda maszyna to osobne zadanie na hoście (jednostka systemd
// uruchomiona przez baldur.sh), a tu, na dysku, leży kolejka – co już zrobione, która maszyna jest w toku i jakie
// ID ma jej zadanie. Po starcie Baldur podpina się do tego zadania, odtwarza cały przebieg z logu na hoście
// i jedzie dalej z resztą kolejki.

type jobSave struct {
	Kind    string            `json:"kind"`
	Title   string            `json:"title"`
	Mode    string            `json:"mode"`
	Sched   bool              `json:"sched,omitempty"`
	Win     bool              `json:"win,omitempty"`
	Stop    bool              `json:"stop,omitempty"`
	Started int64             `json:"started"`
	Saved   int64             `json:"saved"`
	Pick    []*Machine        `json:"pick"`
	Lists   map[string]string `json:"lists,omitempty"`
	Queue   []*QItem          `json:"queue"`
	Done    []*Machine        `json:"done,omitempty"`
	Index   int               `json:"index"`
	Remote  string            `json:"remote,omitempty"` // ID zadania na hoście dla pozycji Index ("" = jeszcze nie zgłoszone)
	P10K    string            `json:"p10k,omitempty"`
}

func jobFile() string { return filepath.Join(config.Dir(), "zadanie.json") }

// writeJobLocked – wywoływane z a.mu
func (a *App) writeJobLocked() {
	if a.js == nil {
		_ = os.Remove(jobFile())
		return
	}
	a.js.Saved = time.Now().Unix()
	b, err := json.Marshal(a.js)
	if err != nil {
		return
	}
	_ = os.MkdirAll(config.Dir(), 0o755)
	tmp := jobFile() + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, jobFile())
	}
}

func (a *App) saveJob(j *Job, pick []*Machine, mode string, lists map[string]string, index int, done []*Machine, remote string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	q := make([]*QItem, len(j.Queue))
	for i, x := range j.Queue {
		cp := *x
		cp.Log = nil // przebieg wraca z logu na hoście
		q[i] = &cp
	}
	a.js = &jobSave{Kind: j.Kind, Title: j.Title, Mode: mode, Sched: j.Sched, Win: j.Win, Stop: j.Stop, Started: j.Started,
		Pick: pick, Lists: lists, Queue: q, Done: done, Index: index, Remote: remote, P10K: a.p10k}
	a.writeJobLocked()
}

func (a *App) clearJob() {
	a.mu.Lock()
	a.js = nil
	a.writeJobLocked()
	a.mu.Unlock()
}

// noteRemote – host zgłosił ID zadania dla bieżącej maszyny
func (a *App) noteRemote(id string) {
	a.mu.Lock()
	if a.js != nil && a.js.Remote != id {
		a.js.Remote = id
		a.writeJobLocked()
	}
	a.mu.Unlock()
}

// remoteRunning – ID zadania, które właśnie trwa na tej maszynie ("" = żadne)
func (a *App) remoteRunning(host, arg string) string {
	cmd, stdin := a.remoteCmd("running " + shq(arg))
	id := ""
	_, _ = a.run.Run(a.ctx, host, cmd, stdin, func(l string) {
		if v, ok := strings.CutPrefix(l, "@= job "); ok {
			if f := strings.Fields(v); len(f) > 0 {
				id = f[0]
			}
		}
	})
	return id
}

// resumeMaxAge – po tak długiej przerwie reszta kolejki już nie rusza sama (dokańczamy tylko maszynę w toku)
const resumeMaxAge = 12 * time.Hour

// ResumeJob – po starcie Baldura: jeśli przed zamknięciem trwała kolejka, podepnij się do zadania na hoście
// i dokończ ją. Zwraca true, gdy było co wznawiać.
func (a *App) ResumeJob() bool {
	b, err := os.ReadFile(jobFile())
	if err != nil {
		return false
	}
	var s jobSave
	if json.Unmarshal(b, &s) != nil || len(s.Pick) == 0 || s.Index < 0 || s.Index >= len(s.Pick) {
		_ = os.Remove(jobFile())
		return false
	}
	a.mu.Lock()
	if a.job != nil && a.job.Running {
		a.mu.Unlock()
		return false
	}
	a.jobs++
	j := &Job{ID: a.jobs, Kind: s.Kind, Title: s.Title, Running: true, Started: s.Started, Queue: s.Queue, Lines: []string{}, Sched: s.Sched, Win: s.Win, Stop: s.Stop}
	old := time.Since(time.Unix(s.Saved, 0)) > resumeMaxAge
	cur := s.Pick[s.Index].Key
	for _, q := range j.Queue {
		if q.Steps == nil {
			q.Steps = []Step{}
		}
		q.Log = []string{}
		switch {
		case q.Key == cur:
			q.State, q.Note, q.Steps, q.Finished = "wait", "", []Step{}, 0
		case q.State == "run":
			q.State = "wait"
		}
	}
	pick := s.Pick
	if old {
		// stara kolejka: dokańczamy tylko to, co było w toku
		for _, m := range pick[s.Index+1:] {
			if q := j.item(m.Key); q != nil && q.State == "wait" {
				q.State, q.Note = "skip", "kolejka przerwana restartem Baldura"
			}
		}
		pick = pick[:s.Index+1]
	}
	j.LogFile = a.log.Start(s.Kind)
	a.job = j
	a.p10k = s.P10K
	a.js = &s
	a.mu.Unlock()
	a.jobLine(j, "Baldur wystartował ponownie – wracam do przerwanej kolejki ("+s.Pick[s.Index].Label()+")")
	go a.runQueue(j, pick, s.Mode, s.Lists, s.Index, s.Done, s.Remote, s.Remote == "")
	a.changed()
	return true
}
