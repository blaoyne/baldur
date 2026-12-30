// Package core – logika Baldura: sprawdzanie, aktualizacja, restarty, stan maszyn.
// Okno (ui) tylko woła metody App i dostaje cały stan po każdej zmianie.
package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/blaoyne/baldur/internal/applog"
	"github.com/blaoyne/baldur/internal/config"
	"github.com/blaoyne/baldur/internal/pveapi"
	"github.com/blaoyne/baldur/internal/remote"
	"github.com/blaoyne/baldur/internal/sshx"
)

const Version = "4.17.2"

// Repo – strona projektu (odnośniki „O programie” i zgłoszenie błędu)
const Repo = "https://github.com/blaoyne/baldur"

// Runner – to, czego App potrzebuje od SSH (w testach – udawane serwery).
type Runner interface {
	Run(ctx context.Context, spec, cmd string, stdin []byte, onLine func(string)) (int, error)
	RunWithPassword(ctx context.Context, spec, cmd, password string, onLine func(string)) (int, error)
	TestKey(spec string) error
	Forget(spec string)
	Rtt(spec string) (time.Duration, error)
}

// ---------------------------------------------------------------- zadanie na żywo

type Step struct {
	Text  string `json:"text"`
	State string `json:"state"` // run ok err
}

type QItem struct {
	Key      string   `json:"key"`
	Kind     string   `json:"kind"`
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	State    string   `json:"state"` // wait run ok err skip
	Note     string   `json:"note"`
	Steps    []Step   `json:"steps"`
	Log      []string `json:"log"` // linie apt z godziną (ostatnie logLines)
	Started  int64    `json:"started"`
	Finished int64    `json:"finished"`
	Count    int      `json:"count"`
	Plan     int      `json:"plan,omitempty"`   // ile pakietów miało pójść
	Pre      []string `json:"pre,omitempty"`    // adresy, które odpowiadały przed aktualizacją
	Broken   []string `json:"broken,omitempty"` // …a po niej już nie
	Bad      []string `json:"bad,omitempty"`    // stack: kontenery, które nie wstały
	Failed   bool     `json:"failed,omitempty"` // stack: zmiana weszła, ale nie działa
}

type Job struct {
	ID       int      `json:"id"`
	Kind     string   `json:"kind"` // check upgrade install reboot prepare key
	Title    string   `json:"title"`
	Running  bool     `json:"running"`
	Started  int64    `json:"started"`
	Finished int64    `json:"finished"`
	Queue    []*QItem `json:"queue"`
	Lines    []string `json:"lines"` // przebieg (bez linii apt)
	Stop     bool     `json:"stop"`
	Result   string   `json:"result"`
	Ok       bool     `json:"ok"`
	LogFile  string   `json:"logFile"`
	Recipe   string   `json:"recipe,omitempty"` // jest wynik przepisu do pokazania (nazwa usługi)
	Sched    bool     `json:"sched,omitempty"`  // uruchomione przez harmonogram
	Old      bool     `json:"old,omitempty"`    // sprzed ponownego uruchomienia Baldura: okienko tylko na życzenie (przycisk „Log”)
	Win      bool     `json:"win,omitempty"`    // kolejka okna serwisowego: po jego granicy nie zaczyna następnej maszyny
}

// Broken – adresy, które przestały odpowiadać po aktualizacji
func (j *Job) Broken() []string {
	var out []string
	seen := map[string]bool{}
	for _, q := range j.Queue {
		for _, u := range q.Broken {
			if !seen[u] {
				seen[u] = true
				out = append(out, u)
			}
		}
	}
	return out
}

func (j *Job) item(key string) *QItem {
	for _, q := range j.Queue {
		if q.Key == key {
			return q
		}
	}
	return nil
}

// ---------------------------------------------------------------- App

type App struct {
	hostNet     *HostNet
	sysMu       sync.Mutex
	sys         *syslogd
	smartRead   map[string]bool    // maszyny odczytane w ostatnim obiegu
	smart       map[string]*Smart  // stan dysków
	puts        map[string]*putJob // wgrywane pliki
	tagCol      map[string]string  // własne kolory znaczników z Proxmoxa
	tagAt       time.Time
	verAll      *VerAll         // zbiorcza weryfikacja kopii
	netC        json.RawMessage // sieć hosta przeczytana przez SSH, gdy token nie widzi mostów
	netAt       time.Time
	hist        []HistEntry // historia aktualizacji (nil = jeszcze nie wczytana)
	p10k        string      // wzór ~/.p10k.zsh (gzip+base64) dla narzędzia Oh My Zsh
	mu          sync.Mutex
	cfg         config.Config
	firstRun    bool
	run         Runner
	mon         *monitor // karta Monitoring
	terms       terms
	dlogs       dlogs
	disk        diskBox
	speed       speedBox
	svc         svcBox           // adresy usług
	liveEnd     map[string]int64 // kiedy Baldur pierwszy raz zobaczył koniec kopii (numer zadania → czas)
	wan         wanBox           // historia opóźnienia łącza
	dtemp       dtBox            // historia temperatury dysków
	recipeRes   *RecipeResult    // wynik ostatniego przepisu, z hasłem – tylko w pamięci
	NotifyTest  func() error     // próbne powiadomienie z bieżących ustawień
	pbsReloadAt int64            // kiedy Baldur przeładował usługę kopii (starsze błędy uchwytu już się nie liczą)
	win         winBox           // okno serwisowe
	img         imgBox           // nowsze obrazy Dockera
	watch       watchBox         // kłopoty z kopiami: licznik w menu i powiadomienia
	apiC        *pveapi.Client
	apiKey      string
	emit        func() // „stan się zmienił” – okno pobiera State()
	log         *applog.Log

	last     []*Machine
	vms      []VM
	lastTime int64
	status   map[string]*HostStatus
	stTime   int64
	refresh  bool
	busyT    map[string]bool // hosty, których stan właśnie się odświeża
	job      *Job
	jobs     int
	js       *jobSave          // trwająca kolejka zapisana na dysku (wznowienie po restarcie Baldura)
	keyOk    map[string]string // target → "ok" | komunikat
	ctx      context.Context
	cancel   context.CancelFunc

	// Mode – "window" (okno na Windows), "web" (serwer na LXC), "dev" (podgląd bez logowania)
	Mode string
	// OnJobDone – po każdym zakończonym zadaniu (powiadomienia); wołane w osobnej gorutynie
	OnJobDone func(Job)
	// Self – samoaktualizacja na serwerze: czy można, dlaczego nie, komunikat po wycofaniu
	Self struct {
		Can  bool   `json:"can"`
		Why  string `json:"why"`
		Note string `json:"note"`
	}
}

// snapshot – ostatnie sprawdzenie zapisane na dysku (serwer po restarcie dalej je pokazuje)
type snapshot struct {
	Last     []*Machine             `json:"last"`
	VMs      []VM                   `json:"vms"`
	LastTime int64                  `json:"lastTime"`
	Status   map[string]*HostStatus `json:"status,omitempty"` // stan maszyn – po restarcie Baldura widać go od razu
	StTime   int64                  `json:"stTime,omitempty"`
}

func snapFile() string { return filepath.Join(config.Dir(), "stan.json") }

func (a *App) loadSnap() {
	b, err := os.ReadFile(snapFile())
	if err != nil {
		return
	}
	var s snapshot
	if json.Unmarshal(b, &s) == nil {
		a.last, a.vms, a.lastTime = s.Last, s.VMs, s.LastTime
		for _, t := range a.cfg.Targets() {
			if st := s.Status[t]; st != nil && st.Err == "" {
				st.Stale, st.RttMs = true, 0 // stary stan, dopóki nie przyjdzie świeży
				a.status[t] = st
			}
		}
		a.stTime = s.StTime
	}
}

// saveSnapLocked – wywoływane z a.mu
func (a *App) saveSnapLocked() {
	st := map[string]*HostStatus{}
	for t, s := range a.status {
		if s.Err == "" && !s.Stale {
			st[t] = s
		}
	}
	b, err := json.Marshal(snapshot{Last: a.last, VMs: a.vms, LastTime: a.lastTime, Status: st, StTime: a.stTime})
	if err != nil {
		return
	}
	_ = os.MkdirAll(config.Dir(), 0o755)
	tmp := snapFile() + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, snapFile())
	}
}

func lastJobFile() string { return filepath.Join(config.Dir(), "ostatnie-zadanie.json") }

// saveJobLocked – ostatnie zadanie przeżywa ponowne uruchomienie Baldura (przycisk „Log” na pulpicie)
func (a *App) saveJobLocked() {
	if a.job == nil || a.job.Kind == "key" || a.job.Kind == "prepare" {
		return
	}
	b, err := json.Marshal(a.job)
	if err != nil {
		return
	}
	_ = os.MkdirAll(config.Dir(), 0o755)
	tmp := lastJobFile() + ".tmp"
	if os.WriteFile(tmp, b, 0o600) == nil {
		_ = os.Rename(tmp, lastJobFile())
	}
}

func (a *App) loadJob() {
	b, err := os.ReadFile(lastJobFile())
	if err != nil {
		return
	}
	var j Job
	if json.Unmarshal(b, &j) != nil || j.Kind == "" || j.Finished == 0 {
		return
	}
	a.jobs++
	j.ID, j.Running, j.Stop, j.Old, j.Recipe = a.jobs, false, false, true, "" // wynik przepisu był tylko w pamięci
	if j.Queue == nil {
		j.Queue = []*QItem{}
	}
	if j.Lines == nil {
		j.Lines = []string{}
	}
	a.job = &j
}

func New(cfg config.Config, firstRun bool, run Runner, emit func()) *App {
	ctx, cancel := context.WithCancel(context.Background())
	if emit == nil {
		emit = func() {}
	}
	a := &App{cfg: cfg, firstRun: firstRun, run: run, emit: emit, status: map[string]*HostStatus{},
		keyOk: map[string]string{}, ctx: ctx, cancel: cancel, log: applog.New(config.LogDir()), Mode: "window"}
	a.loadSnap()
	a.loadJob()
	a.loadSvc()
	return a
}

// fingerprinter – Runner, który zna odciski kluczy serwerów (sshx.Pool)
type fingerprinter interface{ Fingerprint(spec string) string }

func (a *App) Close() {
	a.cancel()
	a.syslogClose()
	a.mu.Lock()
	a.wan.save()
	a.dtemp.save()
	a.mu.Unlock()
	a.log.Close()
}

func (a *App) changed() { a.emit() }

// State – wszystko, czego potrzebuje okno (JSON).
func (a *App) State() json.RawMessage {
	a.mu.Lock()
	defer a.mu.Unlock()
	var sts []*HostStatus
	for _, t := range a.cfg.Targets() {
		if s := a.status[t]; s != nil {
			sts = append(sts, s)
		}
	}
	b, err := json.Marshal(map[string]any{
		"version":    Version,
		"cfg":        MaskSecrets(a.cfg),
		"cfgFile":    config.File(),
		"logDir":     config.LogDir(),
		"firstRun":   a.firstRun,
		"last":       a.last,
		"vms":        a.vms,
		"lastTime":   a.lastTime,
		"status":     sts,
		"statusTime": a.stTime,
		"refreshing": a.refresh,
		"busyT":      a.busyT,
		"terms":      a.Terms(),
		"shell":      ShellFunc != nil,
		"disk":       a.diskState(),
		"speed":      a.speedState(),
		"svc":        a.svcStateLocked(),
		"bkWarn":     a.watchStateLocked(true),
		"win":        a.winStateLocked(),
		"imgs":       a.imgStateLocked(),
		"job":        a.job,
		"keyOk":      a.keyOk,
		"targets":    a.cfg.Targets(),
		"hostTags":   a.hostTagsLocked(),
		"mode":       a.Mode,
		"selfHost":   selfHost(),
		"repo":       Repo,
		"sshDir":     sshx.SSHDir(),
		"pubKey":     pubKey(),
		"hostKeys":   a.hostKeysLocked(),
		"self":       a.Self,
		"selfStat":   a.selfStatLocked(),
		"demoAPI":    FakeAPI != nil,
		"apiURL":     DefaultAPIURL(a.cfg.Pve),
		"tz":         localTZ().String(), // "Local" = strefa systemu
		"serverTZ":   time.Now().Format("MST -07:00"),
		"serverTime": time.Now().Format("15:04"),
	})
	if err != nil {
		b, _ = json.Marshal(map[string]string{"error": err.Error()})
	}
	return b
}

// selfStatLocked – stan maszyny z Baldurem; tylko w wersji na serwerze (w oknie to Twój komputer)
func (a *App) selfStatLocked() *SelfStat {
	if a.Mode != "web" && a.Mode != "dev" {
		return nil
	}
	return selfStat()
}

func selfHost() string {
	h, _ := os.Hostname()
	if e := os.Getenv("BALDUR_SELF"); e != "" { // testy i pokaz
		h = e
	}
	if i := strings.Index(h, "."); i > 0 {
		h = h[:i]
	}
	return strings.ToLower(h)
}

func pubKey() string {
	_, k, err := sshx.PublicKey()
	if err != nil {
		return ""
	}
	return k
}

func (a *App) hostKeysLocked() map[string]string {
	out := map[string]string{}
	if f, ok := a.run.(fingerprinter); ok {
		for _, t := range a.cfg.Targets() {
			if fp := f.Fingerprint(t); fp != "" {
				out[t] = fp
			}
		}
	}
	return out
}

func (a *App) kindOf(target string) string {
	switch target {
	case a.cfg.Pve:
		return "PVE"
	case a.cfg.Pbs:
		return "PBS"
	}
	return "HOST"
}

// remoteCmd – wysyła skrypt (stdin) i od razu go uruchamia – jedna sesja w stałym połączeniu.
func (a *App) remoteCmd(args string) (string, []byte) { return a.remoteCmdPkgs(args, "") }

// remoteCmdPkgs – jak remoteCmd, z dodatkowymi zmiennymi: lista pakietów (PKGS) dla plan/install
// albo "TOOL=nazwa" dla narzędzi.
func (a *App) remoteCmdPkgs(args, pkgs string) (string, []byte) {
	// zapis do pliku tymczasowego i mv: działający bash (np. odłączona aktualizacja) czyta skrypt
	// kawałkami, więc nadpisanie w miejscu w trakcie (odświeżanie stanu) mogłoby go popsuć
	env := ""
	if t, ok := strings.CutPrefix(pkgs, "TOOL="); ok {
		t, list, more := strings.Cut(t, "|") // „TOOL=progs|btop ncdu” – narzędzie z listą pakietów
		if more {
			env = "PKGS=" + shq(list) + " "
		}
		env += "TOOL=" + shq(t) + " "
		if t == "ohmyzsh" {
			a.mu.Lock()
			if a.p10k != "" {
				env += "P10K=" + shq(a.p10k) + " "
			}
			a.mu.Unlock()
		}
	} else if pkgs != "" {
		env = "PKGS=" + shq(pkgs) + " "
	}
	return fmt.Sprintf("mkdir -p ~/.baldur && cat > ~/.baldur/baldur.sh.$$ && mv -f ~/.baldur/baldur.sh.$$ ~/.baldur/baldur.sh && SNAP=%s AUTOREMOVE=%s %sbash ~/.baldur/baldur.sh %s",
		shq(a.cfg.Snapshot), shq(a.cfg.Autoremove), env, args), remote.Script
}

// isProgress – postęp dpkg ("(Reading database ... 45%"), który apt wypisuje w kilkudziesięciu liniach
func isProgress(s string) bool {
	s = strings.TrimSpace(s)
	return strings.HasPrefix(s, "(Reading database") || strings.HasPrefix(s, "(Odczytywanie bazy") || rePullState.MatchString(s)
}

// cleanLine – z linii z powrotem karetki zostaje to, co widać na końcu
func cleanLine(s string) string {
	if i := strings.LastIndexByte(strings.TrimRight(s, "\r"), '\r'); i >= 0 {
		s = s[i+1:]
	}
	return strings.TrimRight(s, "\r")
}

// appendLine – dopisuje linię; kolejne linie postępu dpkg zastępują poprzednią
func appendLine(buf []string, line string, progress bool, max int) []string {
	if progress && len(buf) > 0 && isProgress(lineText(buf[len(buf)-1])) {
		buf[len(buf)-1] = line
	} else {
		buf = append(buf, line)
	}
	if len(buf) > max {
		buf = buf[len(buf)-max:]
	}
	return buf
}

// lineText – linia bez godziny z przodu ("15:04:05  ")
func lineText(s string) string {
	if len(s) > 10 && s[2] == ':' && s[5] == ':' {
		return s[10:]
	}
	return s
}

const logLines = 300

func shq(s string) string {
	if s == "" {
		return "''"
	}
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || strings.ContainsRune("-_.:/@", r)) {
			return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
		}
	}
	return s
}

// SnapClean – usuwa na hoście PVE migawki Baldura po terminie (ponad 5 dni albo ponad 3 na kontener)
func (a *App) SnapClean() {
	pve := a.Config().Pve
	if pve == "" || a.Busy() {
		return
	}
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Minute)
	defer cancel()
	cmd, stdin := a.remoteCmd("snapclean")
	n := 0
	_, err := a.run.Run(ctx, pve, cmd, stdin, func(l string) {
		if strings.HasPrefix(l, "@: ") {
			log.Printf("snapshots: %s", l[3:])
			n++
		}
	})
	if err != nil {
		log.Printf("snapshots: %v", err)
	}
	if n > 0 {
		a.Refresh()
	}
}

// invoke – baldur.sh na maszynie; zwraca maszyny, listę CT i VM.
func (a *App) invoke(target, kindSelf, args string, ev Events) ([]*Machine, []VM, []VM) {
	return a.invokePkgs(target, kindSelf, args, "", ev)
}

func (a *App) invokePkgs(target, kindSelf, args, pkgs string, ev Events) ([]*Machine, []VM, []VM) {
	return a.invokeJob(target, kindSelf, args, pkgs, ev, "")
}

// reconnectWait – przerwa przed ponownym podpięciem do zadania na hoście; reconnectTries – ile prób
var (
	reconnectWait  = 5 * time.Second
	reconnectTries = 120
)

// invokeJob – jak invokePkgs, ale rozumie zadania na hoście: baldur.sh zgłasza "@= job ID", a dalej idą linie z logu
// zadania. Gdy połączenie padnie, zadanie trwa na hoście – podpinamy się z powrotem od miejsca, w którym skończyliśmy.
// attach != "" – od razu podpięcie do zadania o tym ID (cały przebieg od początku), bez uruchamiania nowego.
func (a *App) invokeJob(target, kindSelf, args, pkgs string, ev Events, attach string) ([]*Machine, []VM, []VM) {
	cmd, stdin := a.remoteCmdPkgs(args, pkgs)
	what := args
	if attach != "" {
		cmd, stdin = a.remoteCmd("attach " + shq(attach) + " 1")
		what = "podpięcie do zadania " + attach
	}
	p := newParser(target, kindSelf, ev)
	// log tej maszyny zbierany osobno i zapisany w całości – przy sprawdzaniu równoległym się nie przeplata
	buf := []string{applog.Stamp(fmt.Sprintf("── %s  (%s)", target, what))}
	var mu sync.Mutex
	jobID, seen := attach, 0
	own := a.alias(target)
	onLine := func(l string) {
		if own != "" && strings.HasPrefix(l, "@# self ") {
			l = "@# self " + own
		}
		mu.Lock()
		defer mu.Unlock()
		if v, ok := strings.CutPrefix(l, "@= job "); ok && jobID == "" {
			if f := strings.Fields(v); len(f) > 0 {
				jobID, seen = f[0], 0
				a.noteRemote(jobID)
			}
		} else if jobID != "" {
			seen++
		}
		if h, ok := humanize(cleanLine(l)); ok {
			buf = appendLine(buf, applog.Stamp(h), isProgress(h), 1<<20)
		}
		p.feed(l)
	}
	code, err := a.run.Run(a.ctx, target, cmd, stdin, onLine)
	for try := 0; try < reconnectTries; try++ {
		mu.Lock()
		id, n, ended := jobID, seen, p.ended
		mu.Unlock()
		if id == "" || ended || a.ctx.Err() != nil {
			break
		}
		// zadanie trwa na hoście, a my straciliśmy połączenie (albo sesja skończyła się bez "@end")
		if try == 0 {
			why := "sesja zamknięta"
			if err != nil {
				why = err.Error()
			}
			buf = append(buf, applog.Stamp("… połączenie przerwane ("+why+") – zadanie "+id+" trwa na hoście, podpinam się ponownie"))
			if ev.Info != nil {
				ev.Info("reconnect", why)
			}
		}
		select {
		case <-a.ctx.Done():
		case <-time.After(reconnectWait):
		}
		if a.ctx.Err() != nil {
			break
		}
		a.run.Forget(target)
		c2, in2 := a.remoteCmd(fmt.Sprintf("attach %s %d", shq(id), n+1))
		code, err = a.run.Run(a.ctx, target, c2, in2, onLine)
	}
	if err != nil {
		buf = append(buf, applog.Stamp(fmt.Sprintf("✗ %s: %v", target, err)))
	}
	a.log.Block(buf)
	mu.Lock()
	defer mu.Unlock()
	return p.finish(err, code), p.cts, p.vms
}

// ---------------------------------------------------------------- zadania

var ErrBusy = errors.New("trwa inne zadanie – poczekaj, aż się skończy")

func (a *App) startJob(kind, title string) (*Job, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.job != nil && a.job.Running {
		return nil, ErrBusy
	}
	a.jobs++
	j := &Job{ID: a.jobs, Kind: kind, Title: title, Running: true, Started: time.Now().Unix(), Queue: []*QItem{}, Lines: []string{}}
	j.LogFile = a.log.Start(kind)
	a.job = j
	return j, nil
}

func (a *App) endJob(j *Job, ok bool, result string) {
	a.mu.Lock()
	j.Running = false
	j.Finished = time.Now().Unix()
	j.Ok = ok
	j.Result = result
	a.saveJobLocked()
	a.mu.Unlock()
	a.log.Printf("=== %s", result)
	a.log.End()
	a.changed()
	if f := a.OnJobDone; f != nil {
		a.mu.Lock()
		cp := *j
		a.mu.Unlock()
		go f(cp)
	}
}

func (a *App) jobLine(j *Job, s string) {
	a.mu.Lock()
	j.Lines = append(j.Lines, time.Now().Format("15:04:05")+"  "+s)
	if len(j.Lines) > 400 {
		j.Lines = j.Lines[len(j.Lines)-400:]
	}
	a.mu.Unlock()
	a.changed()
}

// liveEvents – zdarzenia parsera → kolejka zadania (widok C i podgląd w innych układach).
func (a *App) liveEvents(j *Job, target string, addUnknown bool) Events {
	get := func(m *Machine) *QItem {
		if m == nil {
			return nil
		}
		q := j.item(m.Key)
		if q == nil && addUnknown {
			q = &QItem{Key: m.Key, Kind: m.Kind, ID: m.ID, Name: m.Name, State: "wait", Steps: []Step{}, Log: []string{}, Count: -1}
			j.Queue = append(j.Queue, q)
		}
		return q
	}
	closeStep := func(q *QItem, st string) {
		if n := len(q.Steps); n > 0 && q.Steps[n-1].State == "run" {
			q.Steps[n-1].State = st
		}
	}
	return Events{
		Machine: func(m *Machine) {
			a.mu.Lock()
			if q := get(m); q != nil {
				q.State, q.Started = "run", time.Now().Unix()
				if q.Name == "" || q.Name == "?" {
					q.Name = m.Name
				}
			}
			a.mu.Unlock()
			a.jobLine(j, m.Label())
		},
		Step: func(m *Machine, s string) {
			a.mu.Lock()
			if q := get(m); q != nil {
				closeStep(q, "ok")
				q.Steps = append(q.Steps, Step{Text: s, State: "run"})
				q.Log = appendLine(q.Log, time.Now().Format("15:04:05")+"  ▸ "+s, false, logLines)
			}
			a.mu.Unlock()
			if j.Kind == "check" { // kilka maszyn naraz: sama nazwa wystarczy, krok i tak jest jeden
				a.changed()
				return
			}
			a.jobLine(j, "   "+s)
		},
		Line: func(m *Machine, s string) {
			s = cleanLine(s)
			a.mu.Lock()
			if q := get(m); q != nil {
				q.Log = appendLine(q.Log, time.Now().Format("15:04:05")+"  "+s, isProgress(s), logLines)
			}
			a.mu.Unlock()
			a.changed()
		},
		Warn: func(m *Machine, s string) {
			a.jobLine(j, "   ! "+s)
		},
		Error: func(m *Machine, s string) {
			a.mu.Lock()
			if q := get(m); q != nil {
				closeStep(q, "err")
				q.State = "err"
				q.Note = s
			}
			a.mu.Unlock()
			if j.Kind == "check" && m != nil {
				s = m.Name + ": " + s
			}
			a.jobLine(j, "   ✗ "+s)
		},
		Done: func(m *Machine) {
			a.mu.Lock()
			if q := get(m); q != nil {
				if m.Failed {
					closeStep(q, "err")
					q.State = "err"
					if len(m.Errors) > 0 {
						q.Note = m.Errors[0]
					}
				} else {
					closeStep(q, "ok")
					q.State = "ok"
					q.Note = shortState(m, j.Kind == "upgrade" || j.Kind == "install")
					if j.Kind == "tool" {
						q.Note = "✓ gotowe"
						if strings.HasPrefix(m.Note, "gotowe") || strings.Contains(m.Note, "✓") {
							q.Note = "✓ " + strings.TrimSpace(strings.ReplaceAll(m.Note, "✓", ""))
						}
					}
					if m.Skipped != "" {
						q.State = "skip"
					}
				}
				q.Finished = time.Now().Unix()
				q.Count = m.Count
			}
			a.mu.Unlock()
			a.changed()
		},
		Info: func(k, v string) {
			switch k {
			case "log":
				a.jobLine(j, "   log na serwerze: "+v)
			case "job":
				how := "proces odłączony od SSH"
				if f := strings.Fields(v); len(f) > 1 && strings.HasPrefix(f[1], "unit:") {
					how = "jednostka systemd " + strings.TrimPrefix(f[1], "unit:")
				}
				a.jobLine(j, "   zadanie na hoście: "+how+" – trwa dalej bez połączenia i bez Baldura")
			case "reconnect":
				a.jobLine(j, "   … połączenie przerwane ("+v+") – zadanie trwa na hoście, podpinam się ponownie")
			}
		},
	}
}

// pakiety – „1 pakiet”, „2 pakiety”, „5 pakietów”
func pakiety(n int) string {
	w := "pakietów"
	switch {
	case n == 1:
		w = "pakiet"
	case n%10 >= 2 && n%10 <= 4 && (n%100 < 10 || n%100 >= 20):
		w = "pakiety"
	}
	return strconv.Itoa(n) + " " + w
}

func shortState(m *Machine, upgraded bool) string {
	switch {
	case m.Failed:
		if len(m.Errors) > 0 {
			return "błąd: " + m.Errors[0]
		}
		return "błąd"
	case m.Skipped != "":
		return "pominięty (" + m.Skipped + ")"
	case upgraded:
		s := "✓ " + pakiety(max(0, m.Upgraded))
		if m.Reboot != "" {
			s += " · restart"
		}
		return s
	case m.Count < 0:
		return "?"
	case m.Count == 0:
		return "aktualny ✓"
	}
	s := "⬆ " + strconv.Itoa(m.Count)
	if m.Security > 0 {
		s += " · " + strconv.Itoa(m.Security) + " bezp."
	}
	return s
}

// ---------------------------------------------------------------- sprawdzanie

// Check – sprawdza wszystkie maszyny; równolegle po hostach (kontenery idą przez PVE po kolei).
func (a *App) Check() error { return a.check(false) }

// CheckScheduled – sprawdzenie z harmonogramu (po nim idzie powiadomienie)
func (a *App) CheckScheduled() error { return a.check(true) }

// LastTime – kiedy było ostatnie sprawdzenie (unix)
func (a *App) LastTime() int64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lastTime
}

// Machines – kopia wyników ostatniego sprawdzenia
func (a *App) Machines() []Machine {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]Machine, 0, len(a.last))
	for _, m := range a.last {
		out = append(out, *m)
	}
	return out
}

var errNoPve = errors.New("najpierw wpisz adres hosta Proxmox VE w Ustawieniach")

func (a *App) check(sched bool) error {
	j, err := a.startCheck(sched, false)
	if err != nil {
		return err
	}
	go a.doCheck(j)
	a.changed()
	return nil
}

func (a *App) startCheck(sched, win bool) (*Job, error) {
	if a.Config().Pve == "" {
		return nil, errNoPve
	}
	title := "Sprawdzanie aktualizacji"
	if win {
		title = "Okno serwisowe: sprawdzanie"
	}
	j, err := a.startJob("check", title)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	j.Sched, j.Win = sched, win
	a.mu.Unlock()
	return j, nil
}

// checkParallel – tyle kontenerów naraz. Większość czasu to start narzędzi Proxmoxa i odpowiedzi serwerów pakietów.
const checkParallel = 3

// checkPve – kontenery po kilka naraz, a obok nich sam host
func (a *App) checkPve(j *Job, pve string, cts []VM, ex []string, pbsHost string, add func([]*Machine)) {
	ids, names := make(chan string, len(cts)), map[string]string{}
	a.mu.Lock()
	for _, c := range cts {
		if slices.Contains(ex, c.ID) || pbsHost != "" && c.Name == pbsHost {
			continue
		}
		ids <- c.ID
		names[c.ID] = c.Name
		// od razu w kolejce: stała kolejność i prawdziwe „3 z 13”
		if k := MachineKey("CT", pve, c.ID); j.item(k) == nil {
			j.Queue = append(j.Queue, &QItem{Key: k, Kind: "CT", ID: c.ID, Name: c.Name, State: "wait", Steps: []Step{}, Log: []string{}, Count: -1})
		}
	}
	a.mu.Unlock()
	close(ids)
	a.changed()
	var wg sync.WaitGroup
	for range checkParallel {
		wg.Go(func() {
			for id := range ids {
				ev := a.liveEvents(j, pve, true)
				fail := ev.Error
				ev.Error = func(m *Machine, s string) {
					if m != nil && m.Kind != "CT" { // zerwane połączenie parser zgłasza jako host, a to błąd tego kontenera
						m.Kind, m.ID, m.Name, m.Key = "CT", id, names[id], MachineKey("CT", pve, id)
					}
					fail(m, s)
				}
				r, _, _ := a.invoke(pve, "PVE", "run check ct:"+id, ev)
				add(r)
			}
		})
	}
	wg.Go(func() {
		r, _, _ := a.invoke(pve, "PVE", "run check self", a.liveEvents(j, pve, true))
		add(r)
	})
	wg.Wait()
}

func (a *App) doCheck(j *Job) {
	cfg := a.cfg
	var mu sync.Mutex
	var all []*Machine
	var cts, vms []VM
	pbsHost := ""
	add := func(ms []*Machine) {
		mu.Lock()
		all = append(all, ms...)
		mu.Unlock()
	}
	var wg sync.WaitGroup
	for _, t := range cfg.ExtraHosts() {
		wg.Add(1)
		go func(t string) {
			defer wg.Done()
			r, _, _ := a.invoke(t, "HOST", "run check self", a.liveEvents(j, t, true))
			add(r)
		}(t)
	}
	// PBS przed PVE (jego nazwa wyklucza go z kontenerów PVE, gdy PBS stoi w kontenerze)
	if cfg.Pbs != "" {
		r, _, _ := a.invoke(cfg.Pbs, "PBS", "run check self", a.liveEvents(j, cfg.Pbs, true))
		for _, m := range r {
			if m.Hostname != "" {
				pbsHost = m.Hostname
			}
		}
		add(r)
	}
	ex := cfg.Excluded()
	r, c, v := a.invoke(cfg.Pve, "PVE", "list", a.liveEvents(j, cfg.Pve, true))
	add(r) // puste, chyba że host nie odpowiedział
	cts, vms = c, v
	if len(r) == 0 {
		a.checkPve(j, cfg.Pve, cts, ex, pbsHost, add)
	}
	wg.Wait()
	for _, c := range cts {
		for _, e := range ex {
			if c.ID == e {
				m := newMachine(cfg.Pve, "CT", c.ID, c.Name)
				m.Skipped = "wyłączony w ustawieniach"
				all = append(all, m)
			}
		}
	}
	order := map[string]int{"PVE": 0, "PBS": 1, "HOST": 2, "CT": 3}
	sort.SliceStable(all, func(i, k int) bool {
		if order[all[i].Kind] != order[all[k].Kind] {
			return order[all[i].Kind] < order[all[k].Kind]
		}
		x, _ := strconv.Atoi(all[i].ID)
		y, _ := strconv.Atoi(all[k].ID)
		return x < y
	})
	a.mu.Lock()
	a.last = all
	a.vms = vms
	a.lastTime = time.Now().Unix()
	a.mergeLocked(all)
	a.saveSnapLocked()
	n, p, bad := 0, 0, 0
	for _, m := range all {
		if m.Count > 0 {
			n++
			p += m.Count
		}
		if m.Failed {
			bad++
		}
	}
	a.mu.Unlock()
	res := fmt.Sprintf("Do aktualizacji: %d maszyn, %d pakietów", n, p)
	if bad > 0 {
		res += fmt.Sprintf(" · %d z błędem", bad)
	}
	a.checkImages()
	a.CheckServices() // przed końcem zadania – powiadomienie ma wtedy aktualne daty certyfikatów
	a.endJob(j, bad == 0, res)
}

// ---------------------------------------------------------------- aktualizacja

// Upgrade – wybrane maszyny (klucze z ostatniego sprawdzenia). Kolejność: kontenery → inne hosty → PBS → PVE.
func (a *App) Upgrade(keys []string) error {
	a.mu.Lock()
	var pick []*Machine
	want := map[string]bool{}
	for _, k := range keys {
		want[k] = true
	}
	for _, m := range a.last {
		if want[m.Key] && !m.Failed && m.Skipped == "" {
			pick = append(pick, m)
		}
	}
	a.mu.Unlock()
	if len(pick) == 0 {
		return errors.New("nic nie zaznaczono")
	}
	return a.upgradeMachines(pick, false)
}

func (a *App) upgradeMachines(pick []*Machine, win bool) error {
	order := map[string]int{"CT": 0, "HOST": 1, "PBS": 2, "PVE": 3}
	sort.SliceStable(pick, func(i, k int) bool { return order[pick[i].Kind] < order[pick[k].Kind] })
	title := "Aktualizacja"
	if win {
		title = "Okno serwisowe"
	}
	j, err := a.startJob("upgrade", title)
	if err != nil {
		return err
	}
	a.mu.Lock()
	j.Win = win
	for _, m := range pick {
		j.Queue = append(j.Queue, &QItem{Key: m.Key, Kind: m.Kind, ID: m.ID, Name: m.Name, State: "wait",
			Note: strconv.Itoa(max(0, m.Count)), Steps: []Step{}, Log: []string{}, Count: m.Count, Plan: max(0, m.Count)})
	}
	a.mu.Unlock()
	go a.doUpgrade(j, pick, "upgrade", nil)
	a.changed()
	return nil
}

// ---------------------------------------------------------------- wybrane pakiety

// pkgName – dozwolona nazwa pakietu Debiana (to idzie do polecenia na serwerze)
func pkgName(s string) bool {
	if s == "" || len(s) > 120 {
		return false
	}
	for i, r := range s {
		ok := r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || i > 0 && strings.ContainsRune("+.-:", r)
		if !ok {
			return false
		}
	}
	return true
}

// IsKernel – pakiety jądra nie idą pojedynczo (nowe jądro zawsze z całą aktualizacją)
func IsKernel(name string) bool {
	for _, p := range []string{"linux-image", "linux-headers", "linux-modules", "linux-generic", "linux-signed",
		"proxmox-kernel", "pve-kernel", "proxmox-default-kernel", "linux-virtual", "linux-kernel"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// pickPkgs – maszyny z ostatniego sprawdzenia + sprawdzona lista pakietów dla każdej
func (a *App) pickPkgs(sel map[string][]string) ([]*Machine, map[string]string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var pick []*Machine
	lists := map[string]string{}
	for _, m := range a.last {
		names := sel[m.Key]
		if len(names) == 0 {
			continue
		}
		if m.Failed || m.Skipped != "" {
			return nil, nil, fmt.Errorf("%s: maszyna z błędem albo pominięta", m.Name)
		}
		have := map[string]bool{}
		for _, p := range m.Packages {
			have[p.Name] = true
		}
		var ok []string
		seen := map[string]bool{}
		for _, n := range names {
			switch {
			case !pkgName(n):
				return nil, nil, fmt.Errorf("zła nazwa pakietu: %q", n)
			case !have[n]:
				return nil, nil, fmt.Errorf("%s: pakietu %s nie ma na liście aktualizacji – sprawdź ponownie", m.Name, n)
			case IsKernel(n):
				return nil, nil, fmt.Errorf("%s: jądro (%s) tylko z całą aktualizacją", m.Name, n)
			}
			if !seen[n] {
				seen[n] = true
				ok = append(ok, n)
			}
		}
		pick = append(pick, m)
		lists[m.Key] = strings.Join(ok, " ")
	}
	if len(pick) == 0 {
		return nil, nil, errors.New("nic nie zaznaczono")
	}
	order := map[string]int{"CT": 0, "HOST": 1, "PBS": 2, "PVE": 3}
	sort.SliceStable(pick, func(i, k int) bool { return order[pick[i].Kind] < order[pick[k].Kind] })
	return pick, lists, nil
}

// PlanItem – co apt zrobi na jednej maszynie dla wybranych pakietów
type PlanItem struct {
	Key      string   `json:"key"`
	Name     string   `json:"name"`
	Kind     string   `json:"kind"`
	ID       string   `json:"id"`
	Selected []string `json:"selected"`
	Pkgs     []Pkg    `json:"pkgs"` // wszystko, co zainstaluje (wybrane + zależności)
	Warn     []string `json:"warn"`
	Error    string   `json:"error"`
}

// PlanInstall – plan na sucho (apt-get -s install --only-upgrade) na każdej maszynie, równolegle.
func (a *App) PlanInstall(sel map[string][]string) ([]PlanItem, error) {
	pick, lists, err := a.pickPkgs(sel)
	if err != nil {
		return nil, err
	}
	out := make([]PlanItem, len(pick))
	var wg sync.WaitGroup
	for i, m := range pick {
		wg.Add(1)
		go func(i int, m *Machine) {
			defer wg.Done()
			it := PlanItem{Key: m.Key, Name: m.Name, Kind: m.Kind, ID: m.ID, Selected: strings.Fields(lists[m.Key]), Pkgs: []Pkg{}, Warn: []string{}}
			var r []*Machine
			if m.Kind == "CT" {
				r, _, _ = a.invokePkgs(a.cfg.Pve, "PVE", "run plan ct:"+m.ID, lists[m.Key], Events{})
			} else {
				r, _, _ = a.invokePkgs(m.Target, m.Kind, "run plan self", lists[m.Key], Events{})
			}
			if len(r) == 0 {
				it.Error = "brak odpowiedzi"
			} else {
				x := r[0]
				if x.Failed {
					it.Error = strings.Join(x.Errors, " · ")
				}
				it.Pkgs = append(it.Pkgs, x.Packages...)
				it.Warn = append(it.Warn, x.Warn...)
				for _, r := range x.Removes {
					it.Warn = append(it.Warn, "usunie pakiet "+r.Name)
				}
			}
			out[i] = it
		}(i, m)
	}
	wg.Wait()
	return out, nil
}

// ---------------------------------------------------------------- narzędzia serwisowe

// sizeGB – rozmiar po ludzku, liczony po 1000 jak w widoku magazynów Proxmoxa
func sizeGB(b int64) string {
	switch {
	case b >= 1e12:
		return fmt.Sprintf("%.2f TB", float64(b)/1e12)
	case b >= 1e10:
		return fmt.Sprintf("%.0f GB", float64(b)/1e9)
	case b >= 1e9:
		return fmt.Sprintf("%.1f GB", float64(b)/1e9)
	}
	return fmt.Sprintf("%d MB", b/1e6)
}

// Tools – narzędzia: nazwa → tytuł zadania
var Tools = map[string]string{
	"autoremove": "Sprzątanie (autoremove)",
	"clean":      "Czyszczenie pobranych paczek",
	"fix":        "Naprawa apt i dpkg",
	"journal":    "Przycinanie dziennika systemd",
	"ohmyzsh":    "Oh My Zsh z powerlevel10k",
	"trim":       "Odzyskiwanie miejsca",
}

// pickMachines – maszyny z ostatniego sprawdzenia (bez błędu i pominiętych), w kolejności aktualizacji
func (a *App) pickMachines(keys []string) []*Machine {
	a.mu.Lock()
	defer a.mu.Unlock()
	want := map[string]bool{}
	for _, k := range keys {
		want[k] = true
	}
	var pick []*Machine
	for _, m := range a.last {
		if want[m.Key] && !m.Failed && m.Skipped == "" {
			pick = append(pick, m)
		}
	}
	order := map[string]int{"CT": 0, "HOST": 1, "PBS": 2, "PVE": 3}
	sort.SliceStable(pick, func(i, k int) bool { return order[pick[i].Kind] < order[pick[k].Kind] })
	return pick
}

// PlanTool – co narzędzie zrobi (na sucho), na każdej maszynie równolegle
func (a *App) PlanTool(tool string, keys []string) ([]*Machine, error) {
	if Tools[tool] == "" {
		return nil, errors.New("nieznane narzędzie")
	}
	pick := a.pickMachines(keys)
	if len(pick) == 0 {
		return nil, errors.New("nic nie zaznaczono")
	}
	out := make([]*Machine, len(pick))
	var wg sync.WaitGroup
	for i, m := range pick {
		wg.Add(1)
		go func(i int, m *Machine) {
			defer wg.Done()
			var r []*Machine
			if m.Kind == "CT" {
				r, _, _ = a.invokePkgs(a.cfg.Pve, "PVE", "run toolplan ct:"+m.ID, "TOOL="+tool, Events{})
			} else {
				r, _, _ = a.invokePkgs(m.Target, m.Kind, "run toolplan self", "TOOL="+tool, Events{})
			}
			x := newMachine(m.Target, m.Kind, m.ID, m.Name)
			if len(r) > 0 {
				x = r[0]
			} else {
				x.fail("brak odpowiedzi")
			}
			x.Key, x.Kind, x.ID, x.Name = m.Key, m.Kind, m.ID, m.Name
			out[i] = x
		}(i, m)
	}
	wg.Wait()
	return out, nil
}

// Tool – wykonanie narzędzia na wybranych maszynach (odłączone od SSH, jak aktualizacja)
func (a *App) Tool(tool string, keys []string) error { return a.ToolSkip(tool, keys, nil) }

// ToolSkip – jak Tool; skip: maszyny zaznaczone, ale pominięte po sprawdzeniu na sucho (klucz → powód) –
// trafiają do kolejki jako „pominięte”, żeby wynik zgadzał się z tym, co było zaznaczone.
func (a *App) ToolSkip(tool string, keys []string, skip map[string]string) error {
	title := Tools[tool]
	if title == "" {
		return errors.New("nieznane narzędzie")
	}
	pick := a.pickMachines(keys)
	if len(pick) == 0 {
		return errors.New("nic nie zaznaczono")
	}
	j, err := a.startJob("tool", title)
	if err != nil {
		return err
	}
	a.mu.Lock()
	lists := map[string]string{}
	for _, m := range pick {
		j.Queue = append(j.Queue, &QItem{Key: m.Key, Kind: m.Kind, ID: m.ID, Name: m.Name, State: "wait", Steps: []Step{}, Log: []string{}, Count: -1})
		lists[m.Key] = "TOOL=" + tool
	}
	inQ := map[string]bool{}
	for _, m := range pick {
		inQ[m.Key] = true
	}
	for _, m := range a.last {
		why, ok := skip[m.Key]
		if !ok || inQ[m.Key] {
			continue
		}
		if why = strings.TrimSpace(why); why == "" {
			why = "nic do zrobienia"
		}
		if r := []rune(why); len(r) > 160 {
			why = string(r[:160]) + "…"
		}
		j.Queue = append(j.Queue, &QItem{Key: m.Key, Kind: m.Kind, ID: m.ID, Name: m.Name, State: "skip", Note: why, Steps: []Step{}, Log: []string{}, Count: -1})
	}
	a.mu.Unlock()
	go func() {
		if tool == "ohmyzsh" {
			a.loadP10k(j)
		}
		a.doUpgrade(j, pick, "tool", lists)
	}()
	a.changed()
	return nil
}

// p10kCmd – ustawienia powerlevel10k z pierwszego działającego kontenera, który je ma (gzip+base64)
const p10kCmd = `for id in $(pct list 2>/dev/null | awk 'NR>1 && $2=="running"{print $1}'); do
	if timeout 10 pct exec "$id" -- test -s /root/.p10k.zsh </dev/null 2>/dev/null; then
		echo "@from $id"; timeout 20 pct exec "$id" -- cat /root/.p10k.zsh </dev/null | gzip -9 | base64 -w0; echo; exit 0
	fi
done`

// loadP10k – wzór ~/.p10k.zsh dla narzędzia Oh My Zsh (nowe maszyny dostaną ten sam prompt)
func (a *App) loadP10k(j *Job) {
	var from, b64 string
	_, _ = a.run.Run(a.ctx, a.cfg.Pve, p10kCmd, nil, func(l string) {
		if f, ok := strings.CutPrefix(l, "@from "); ok {
			from = strings.TrimSpace(f)
		} else if l = strings.TrimSpace(l); len(l) > 100 && b64 == "" {
			b64 = l
		}
	})
	if len(b64) > 100_000 { // za duże na zmienną w poleceniu – zostaje gotowy wzór
		b64 = ""
	}
	a.mu.Lock()
	a.p10k = b64
	if j != nil {
		note := "ustawienia powerlevel10k: gotowy wzór „rainbow” (żaden kontener nie ma jeszcze ~/.p10k.zsh)"
		if b64 != "" {
			note = "ustawienia powerlevel10k skopiowane z CT " + from
		}
		j.Lines = append(j.Lines, note)
	}
	a.mu.Unlock()
	a.changed()
}

// Busy – czy trwa zadanie (samoaktualizacja czeka, aż się skończy)
func (a *App) Busy() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.job != nil && a.job.Running
}

// Install – instalacja wybranych pakietów (z zależnościami) na wybranych maszynach.
func (a *App) Install(sel map[string][]string) error {
	pick, lists, err := a.pickPkgs(sel)
	if err != nil {
		return err
	}
	j, err := a.startJob("install", "Instalacja wybranych pakietów")
	if err != nil {
		return err
	}
	a.mu.Lock()
	for _, m := range pick {
		n := len(strings.Fields(lists[m.Key]))
		j.Queue = append(j.Queue, &QItem{Key: m.Key, Kind: m.Kind, ID: m.ID, Name: m.Name, State: "wait",
			Note: strconv.Itoa(n), Steps: []Step{}, Log: []string{}, Count: n})
	}
	a.mu.Unlock()
	go a.doUpgrade(j, pick, "install", lists)
	a.changed()
	return nil
}

// StopAfterCurrent – zatrzymaj po bieżącej maszynie (apt nie jest przerywany).
func (a *App) StopAfterCurrent() {
	a.mu.Lock()
	if a.job != nil && a.job.Running {
		a.job.Stop = true
	}
	a.mu.Unlock()
	a.changed()
}

// doUpgrade – kolejka maszyn: mode "upgrade" (wszystko) albo "install" (lists: klucz → pakiety).
func (a *App) doUpgrade(j *Job, pick []*Machine, mode string, lists map[string]string) {
	a.runQueue(j, pick, mode, lists, 0, nil, "", false)
}

// runQueue – kolejka od pozycji from. attach: ID zadania na hoście, do którego trzeba się podpiąć zamiast startować
// (wznowienie po restarcie Baldura); probe: nie wiadomo, czy pozycja from zdążyła wystartować – zapytaj hosta.
func (a *App) runQueue(j *Job, pick []*Machine, mode string, lists map[string]string, from int, done []*Machine, attach string, probe bool) {
	stopped := false
	for i := from; i < len(pick); i++ {
		m := pick[i]
		a.mu.Lock()
		stop := j.Stop
		if j.Win && !stop && !(i == from && (attach != "" || probe)) && a.winLateLocked() {
			if q := j.item(m.Key); q != nil {
				q.State, q.Note = "skip", "okno się skończyło"
			}
			a.mu.Unlock()
			continue
		}
		a.mu.Unlock()
		if stop {
			stopped = true
			a.mu.Lock()
			if q := j.item(m.Key); q != nil {
				q.State, q.Note = "skip", "zatrzymane"
			}
			a.mu.Unlock()
			continue
		}
		host, kind, arg := m.Target, m.Kind, "self"
		if m.Kind == "CT" {
			host, kind, arg = a.cfg.Pve, "PVE", "ct:"+m.ID
		}
		at := ""
		if i == from {
			at = attach
			if at == "" && probe {
				at = a.remoteRunning(host, arg)
			}
		}
		var pre []string
		if mode != "tool" {
			if at == "" {
				pre = a.svcBefore(j, m)
			}
			a.mu.Lock()
			if q := j.item(m.Key); q != nil {
				if at != "" { // podpięcie do trwającego zadania: stan sprzed niego zapisany w kolejce
					pre = q.Pre
				}
				q.Pre = pre
			}
			a.mu.Unlock()
		}
		a.saveJob(j, pick, mode, lists, i, done, at)
		var r []*Machine
		ev := a.liveEvents(j, m.Target, false)
		if at != "" {
			a.jobLine(j, "   podpinam się do zadania "+at+" na hoście – pokażę cały przebieg od początku")
			r, _, _ = a.invokeJob(host, kind, "", "", ev, at)
		} else {
			r, _, _ = a.invokeJob(host, kind, "run "+mode+" "+arg, lists[m.Key], ev, "")
		}
		if a.ctx.Err() != nil {
			// Baldur się zamyka: zadanie na hoście trwa dalej, kolejka zostaje na dysku i wróci po starcie
			return
		}
		// klucze dopasowane do tych z kolejki (PVE self z run upgrade self ma ten sam klucz)
		for _, x := range r {
			if x.Kind == "CT" {
				x.Target, x.Key = a.cfg.Pve, MachineKey("CT", a.cfg.Pve, x.ID)
			}
		}
		a.mu.Lock()
		if q := j.item(m.Key); q != nil && (q.State == "run" || q.State == "wait") {
			// brak "@done" (np. zerwane połączenie) – zamknij pozycję
			q.State = "err"
			if len(r) > 0 && len(r[0].Errors) > 0 {
				q.Note = r[0].Errors[0]
			}
		}
		if mode == "upgrade" || mode == "install" {
			for _, x := range r {
				a.histAdd(x, mode, j.Sched || j.Win)
			}
		}
		a.mu.Unlock()
		done = append(done, r...)
		if broken := a.svcAfter(j, m, pre); len(broken) > 0 {
			a.mu.Lock()
			if q := j.item(m.Key); q != nil {
				q.Broken = broken
			}
			a.mu.Unlock()
		}
		if a.ctx.Err() != nil {
			return
		}
	}
	a.clearJob()
	a.mu.Lock()
	bad := 0
	reboot := 0
	for _, m := range done {
		if m.Failed {
			bad++
		}
		if m.Reboot != "" {
			reboot++
		}
		for i, o := range a.last {
			if o.Key != m.Key || mode == "tool" {
				continue
			}
			if !m.Failed && m.Skipped == "" {
				if mode == "install" {
					// zostaje to, czego nie zainstalowano (m.Packages = to, co poszło)
					gone := map[string]bool{}
					for _, p := range m.Packages {
						gone[p.Name] = true
					}
					rest := []Pkg{}
					sec := 0
					for _, p := range o.Packages {
						if !gone[p.Name] {
							rest = append(rest, p)
							if strings.Contains(strings.ToLower(p.Src), "security") {
								sec++
							}
						}
					}
					m.Packages, m.Count, m.Security = rest, len(rest), sec
				} else {
					m.Count, m.Security, m.Packages = 0, 0, []Pkg{}
				}
			}
			a.last[i] = m
		}
	}
	if mode != "tool" {
		a.mergeLocked(done)
		a.saveSnapLocked()
	}
	a.mu.Unlock()
	res := fmt.Sprintf("Zaktualizowano %d z %d maszyn", len(done)-bad, len(pick))
	if mode == "tool" {
		res = fmt.Sprintf("%s: zrobione na %d z %d maszyn", j.Title, len(done)-bad, len(pick))
		if j.Title == Tools["trim"] {
			var sum int64
			for _, m := range done {
				if !m.Failed {
					sum += m.Free
				}
			}
			res += " · odzyskane " + sizeGB(sum)
		}
		a.mu.Lock()
		// pominięte grupami według powodu: „docker, git (już jest)”
		var order []string
		by := map[string][]string{}
		n := 0
		for _, q := range j.Queue {
			if q.State == "skip" && q.Note != "zatrzymane" {
				why := strings.TrimSpace(strings.ReplaceAll(q.Note, "✓", ""))
				if _, ok := by[why]; !ok {
					order = append(order, why)
				}
				by[why] = append(by[why], q.Name)
				n++
			}
		}
		a.mu.Unlock()
		if n > 0 {
			var parts []string
			for _, why := range order {
				parts = append(parts, strings.Join(by[why], ", ")+" ("+why+")")
			}
			res += fmt.Sprintf(" · pominięte %d: %s", n, strings.Join(parts, "; "))
		}
	}
	if mode == "install" {
		n := 0
		for _, m := range done {
			n += max(0, m.Upgraded)
		}
		res = fmt.Sprintf("Zainstalowano %s na %d z %d maszyn", pakiety(n), len(done)-bad, len(pick))
	}
	if bad > 0 {
		res += fmt.Sprintf(" · %d z błędem (szczegóły w logu)", bad)
	}
	if stopped {
		res += " · zatrzymane na Twoją prośbę"
	}
	if reboot > 0 {
		res += fmt.Sprintf(" · %d czeka na restart", reboot)
	}
	broken := j.Broken()
	if len(broken) > 0 {
		res += " · nie odpowiadają po aktualizacji: " + a.svcNames(broken)
	}
	if j.Win {
		a.winJobDone(j)
	}
	a.endJob(j, bad == 0 && len(broken) == 0, res)
	go a.Refresh()
}

// mergeLocked – wyniki sprawdzenia/aktualizacji → pulpit (bez dodatkowych połączeń).
func (a *App) mergeLocked(ms []*Machine) {
	for _, m := range ms {
		if m.Failed || m.Skipped != "" || m.Count < 0 {
			continue
		}
		st := a.status[m.Target]
		if st == nil {
			continue
		}
		if m.Kind == "CT" {
			for _, r := range st.Res {
				if r.VMID.String() == m.ID {
					if r.Updates == nil {
						r.Updates = &CtUp{}
					}
					r.Updates.N, r.Updates.Sec, r.Updates.Reboot = m.Count, m.Security, m.Reboot != ""
				}
			}
			continue
		}
		st.Kv["pending"] = strconv.Itoa(m.Count)
		st.Kv["security"] = strconv.Itoa(m.Security)
		st.Kv["aptage"] = "0"
		if m.Reboot != "" {
			st.Kv["reboot"] = m.Reboot
		} else {
			delete(st.Kv, "reboot")
		}
	}
}

// ---------------------------------------------------------------- stan maszyn (pulpit)

// Refresh – stan wszystkich maszyn (równolegle, po jednym poleceniu na stałym połączeniu).
func (a *App) Refresh() { a.refreshSome(false) }

// RefreshFailed – ponawia tylko hosty z błędem połączenia (np. po starcie kontenera, zanim była sieć).
// Zwraca false, gdy nie było czego ponawiać albo trwa już odświeżanie.
func (a *App) RefreshFailed() bool { return a.refreshSome(true) }

// HasErrors – czy któryś host ma błąd połączenia
func (a *App) HasErrors() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, t := range a.cfg.Targets() {
		if s := a.status[t]; s != nil && s.Err != "" {
			return true
		}
	}
	return false
}

func (a *App) refreshSome(onlyFailed bool) bool {
	a.mu.Lock()
	if a.refresh {
		a.mu.Unlock()
		return false
	}
	var ts []string
	for _, t := range a.cfg.Targets() {
		if s := a.status[t]; !onlyFailed || s != nil && s.Err != "" {
			ts = append(ts, t)
		}
	}
	if len(ts) == 0 {
		a.mu.Unlock()
		return false
	}
	a.refresh = true
	if a.busyT == nil {
		a.busyT = map[string]bool{}
	}
	for _, t := range ts {
		a.busyT[t] = true
	}
	a.mu.Unlock()
	a.changed()
	var wg sync.WaitGroup
	for _, t := range ts {
		wg.Add(1)
		go func(t string) {
			defer wg.Done()
			st := a.status1(t, a.kindOf(t))
			a.mu.Lock()
			a.status[t] = st
			delete(a.busyT, t)
			if st.Err == "" {
				a.keyOk[t] = "ok"
			}
			a.mu.Unlock()
			a.changed()
		}(t)
	}
	wg.Wait()
	a.mu.Lock()
	a.refresh = false
	if !onlyFailed {
		a.stTime = time.Now().Unix()
	}
	a.mergeLocked(a.last)
	a.saveSnapLocked()
	a.mu.Unlock()
	a.changed()
	return true
}

func (a *App) status1(target, kind string) *HostStatus {
	cmd, stdin := a.remoteCmd("status")
	var lines []string
	var mu sync.Mutex
	_, err := a.run.Run(a.ctx, target, cmd, stdin, func(l string) {
		mu.Lock()
		lines = append(lines, l)
		mu.Unlock()
	})
	st := parseStatus(target, kind, lines)
	st.rename(a.alias(target))
	if err != nil {
		st.Err = err.Error()
	}
	if st.Err == "" {
		if d, err := a.run.Rtt(target); err == nil {
			st.RttMs = float64(d.Microseconds()) / 1000
		}
	}
	st.At = time.Now().Unix()
	return st
}

// Ping – samo opóźnienie stałych połączeń (co kilka sekund, bez uruchamiania czegokolwiek).
func (a *App) Ping() {
	a.mu.Lock()
	var ts []string
	for t, s := range a.status {
		if s.Err == "" {
			ts = append(ts, t)
		}
	}
	a.mu.Unlock()
	ch := false
	for _, t := range ts {
		d, err := a.run.Rtt(t)
		a.mu.Lock()
		if s := a.status[t]; s != nil && err == nil {
			s.RttMs = float64(d.Microseconds()) / 1000
			ch = true
		}
		a.mu.Unlock()
	}
	if ch {
		a.changed()
	}
}

// ---------------------------------------------------------------- restart

// Reboot – restart maszyny z ostatniego sprawdzenia. confirm: dla PVE trzeba wpisać nazwę hosta.
func (a *App) Reboot(key, confirm, password string) error {
	a.mu.Lock()
	var m *Machine
	for _, x := range a.last {
		if x.Key == key {
			m = x
		}
	}
	if m == nil {
		for _, s := range a.status {
			if MachineKey(s.Kind, s.Target, "") == key {
				m = newMachine(s.Target, s.Kind, "", s.Kv["hostname"])
			}
		}
	}
	a.mu.Unlock()
	if m == nil {
		return errors.New("nie znam tej maszyny – sprawdź ponownie")
	}
	if m.Kind == "PVE" {
		want := m.Hostname
		if want == "" {
			want = m.Name
		}
		if !strings.EqualFold(strings.TrimSpace(confirm), want) {
			return fmt.Errorf("wpisz %s, żeby potwierdzić", want)
		}
	}
	j, err := a.startJob("reboot", "Restart: "+m.Label())
	if err != nil {
		return err
	}
	q := &QItem{Key: m.Key, Kind: m.Kind, ID: m.ID, Name: m.Name, State: "run", Steps: []Step{{Text: "Restart", State: "run"}}, Log: []string{}, Started: time.Now().Unix()}
	j.Queue = append(j.Queue, q)
	go func() {
		var code int
		var err error
		onLine := func(l string) { a.log.Line(l); a.jobLine(j, "   "+l) }
		user := sshx.Parse(m.Target).User
		switch {
		case m.Kind == "CT":
			cmd, stdin := a.remoteCmd("reboot ct:" + m.ID)
			code, err = a.run.Run(a.ctx, a.cfg.Pve, cmd, stdin, onLine)
		case user == "root":
			code, err = a.run.Run(a.ctx, m.Target, "systemctl reboot", nil, onLine)
		default:
			if password == "" {
				err = errors.New("podaj hasło do sudo")
				break
			}
			code, err = a.run.RunWithPassword(a.ctx, m.Target, "sudo -p 'password:' systemctl reboot", password, onLine)
		}
		ok := err == nil && code == 0
		if err != nil && strings.Contains(err.Error(), "przerwane") {
			ok = true // host zerwał połączenie, bo właśnie się restartuje
		}
		if m.Kind != "CT" {
			a.run.Forget(m.Target)
		}
		a.mu.Lock()
		if ok {
			q.State, q.Steps[0].State, q.Note = "ok", "ok", "restart wysłany"
			m.Reboot = ""
			a.saveSnapLocked()
		} else {
			q.State, q.Steps[0].State = "err", "err"
			if err != nil {
				q.Note = err.Error()
			} else {
				q.Note = "kod " + strconv.Itoa(code)
			}
		}
		a.mu.Unlock()
		if ok {
			a.endJob(j, true, m.Label()+" – restart wysłany")
			if m.Kind != "CT" {
				// stan odświeżymy, gdy host wróci
				go func() {
					select {
					case <-time.After(90 * time.Second):
						a.Refresh()
					case <-a.ctx.Done():
					}
				}()
			}
		} else {
			a.endJob(j, false, m.Label()+" – restart nieudany: "+q.Note)
		}
	}()
	a.changed()
	return nil
}

// ---------------------------------------------------------------- ustawienia i klucze

func (a *App) Config() config.Config {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg
}

// SaveConfig – zapis; zmiana adresów czyści wyniki (jak w 1.x).
// SetFont – czcionka okna (tryb okna; w przeglądarce trzyma ją samo urządzenie).
func (a *App) SetFont(f string) error {
	switch f {
	case "", "atkinson", "barlow", "dosis":
	default:
		return errors.New("nieznana czcionka")
	}
	a.mu.Lock()
	a.cfg.Font = f
	c := a.cfg
	a.mu.Unlock()
	a.changed()
	return c.Save()
}

// SetTheme – motyw okna (tryb okna; w przeglądarce motyw trzyma samo urządzenie).
func (a *App) SetTheme(t string) error {
	if t != "" && t != "ciemny" && t != "jasny" {
		return errors.New("nieznany motyw")
	}
	a.mu.Lock()
	a.cfg.Theme = t
	c := a.cfg
	a.mu.Unlock()
	a.changed()
	return c.Save()
}

func (a *App) SaveConfig(c config.Config) error {
	c.Pve, c.Pbs = strings.TrimSpace(c.Pve), strings.TrimSpace(c.Pbs)
	if c.Pve == "" {
		return errors.New("adres hosta PVE jest wymagany")
	}
	if c.Snapshot != "0" {
		c.Snapshot = "1"
	}
	if c.Autoremove != "0" {
		c.Autoremove = "1"
	}
	if c.Layout == "" {
		c.Layout = "lista"
	}
	c = a.ResolveSecrets(c)
	if _, err := ParseServices(c.Services); err != nil {
		return err
	}
	if c.PveAPI != "" && !strings.HasPrefix(c.PveAPI, "https://") {
		return errors.New("adres API Proxmoxa ma wyglądać tak: https://pve1.example.com:8006")
	}
	if c.PveToken != "" && (!strings.Contains(c.PveToken, "!") || !strings.Contains(c.PveToken, "=")) {
		return errors.New("token API ma wyglądać tak: uzytkownik@pve!nazwa=sekret")
	}
	if c.TimeZone != "" {
		if err := checkTZ(c.TimeZone); err != nil {
			return err
		}
	}
	if _, _, ok := config.ParseHHMM(c.SchedAt); !ok {
		return errors.New("godzina sprawdzania ma wyglądać tak: 04:00")
	}
	for _, u := range []string{c.NotifyHA, c.NotifyNtfy, c.PublicURL} {
		if u != "" && !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
			return fmt.Errorf("adres %q ma zaczynać się od http:// albo https://", u)
		}
	}
	a.mu.Lock()
	old := a.cfg
	c.Theme = old.Theme // motyw zmienia tylko SetTheme
	c.Font = old.Font
	c.HostNames, c.HostTags, c.Syslog = old.HostNames, old.HostTags, old.Syslog
	c.Lang = old.Lang
	if c.TimeZone == "" {
		c.TimeZone = old.TimeZone
	}
	a.cfg = c
	a.firstRun = false
	if old.Pve != c.Pve || old.Pbs != c.Pbs || old.Extra != c.Extra || old.Exclude != c.Exclude {
		a.last, a.vms, a.lastTime = nil, nil, 0
		_ = os.Remove(snapFile())
		for t := range a.status {
			keep := false
			for _, n := range c.Targets() {
				if n == t {
					keep = true
				}
			}
			if !keep {
				delete(a.status, t)
				delete(a.keyOk, t)
			}
		}
	}
	a.mu.Unlock()
	ApplyTimeZone(c.TimeZone)
	if old.Services != c.Services {
		go a.CheckServices()
	}
	err := c.Save()
	a.changed()
	return err
}

// TestKeys – po jednym połączeniu na host (połączenia zostają otwarte do dalszej pracy).
func (a *App) TestKeys() {
	for _, t := range a.Config().Targets() {
		err := a.run.TestKey(t)
		a.mu.Lock()
		if err == nil {
			a.keyOk[t] = "ok"
		} else {
			a.keyOk[t] = err.Error()
		}
		a.mu.Unlock()
		a.changed()
	}
}

// SetupKey – utworzenie klucza (gdy trzeba) i dopisanie go na hoście; hasło tylko w pamięci, na chwilę.
func (a *App) SetupKey(target, password string, install func(spec, pass, pub string) error) error {
	j, err := a.startJob("key", "Logowanie kluczem – "+target)
	if err != nil {
		return err
	}
	go func() {
		path, pub, err := sshx.PublicKey()
		if errors.Is(err, os.ErrNotExist) {
			a.jobLine(j, "Nie ma klucza – tworzę ~/.ssh/id_ed25519 (bez hasła)")
			h, _ := os.Hostname()
			path, pub, err = sshx.GenerateKey("baldur@" + strings.ToLower(h))
		}
		if err != nil {
			a.endJob(j, false, err.Error())
			return
		}
		a.jobLine(j, "Wgrywam "+filepath.Base(path)+" na "+target)
		if err := install(target, password, pub); err != nil {
			a.endJob(j, false, "Nie udało się: "+err.Error())
			return
		}
		a.run.Forget(target)
		err = a.run.TestKey(target)
		a.mu.Lock()
		if err == nil {
			a.keyOk[target] = "ok"
		} else {
			a.keyOk[target] = err.Error()
		}
		a.mu.Unlock()
		if err != nil {
			a.endJob(j, false, "Klucz wgrany, ale logowanie nadal nie działa: "+err.Error())
			return
		}
		a.endJob(j, true, "Logowanie kluczem do "+target+" działa ✓")
		go a.Refresh()
	}()
	a.changed()
	return nil
}

// PrepareHost – reguła sudo bez hasła tylko dla apt-get (zwykły użytkownik, np. admin@nas1).
func (a *App) PrepareHost(target, password string) error {
	if sshx.Parse(target).User == "root" {
		return errors.New("root nie potrzebuje przygotowania ✓")
	}
	j, err := a.startJob("prepare", "Przygotuj host – "+target)
	if err != nil {
		return err
	}
	go func() {
		onLine := func(l string) { a.jobLine(j, l) }
		if _, err := a.run.Run(a.ctx, target, "mkdir -p ~/.baldur && cat > ~/.baldur/baldur.sh.$$ && mv -f ~/.baldur/baldur.sh.$$ ~/.baldur/baldur.sh", remote.Script, nil); err != nil {
			a.endJob(j, false, err.Error())
			return
		}
		code, err := a.run.RunWithPassword(a.ctx, target, "SUDO_PROMPT='password:' bash ~/.baldur/baldur.sh prepare", password, onLine)
		switch {
		case err != nil:
			a.endJob(j, false, err.Error())
		case code != 0:
			a.endJob(j, false, "Nie udało się (złe hasło albo brak sudo)")
		default:
			a.endJob(j, true, "Gotowe ✓ – "+target+" może aktualizować bez hasła")
		}
	}()
	a.changed()
	return nil
}

// ---------------------------------------------------------------- logi

type LogFile = applog.File

func (a *App) Logs() []LogFile { return a.log.List() }

func (a *App) ReadLog(name string) (string, error) { return a.log.Read(name) }

// Masked – tak sekrety wracają do przeglądarki; zapisane z powrotem oznaczają „bez zmian”
const Masked = "••••••••"

// MaskSecrets – kopia ustawień bez sekretów (do stanu wysyłanego przeglądarce)
func MaskSecrets(c config.Config) config.Config {
	for _, p := range []*string{&c.PveToken, &c.NtfyToken, &c.PushToken, &c.PushUser} {
		if *p != "" {
			*p = Masked
		}
	}
	return c
}

// ResolveSecrets – „••••••••” z formularza zamienia na zapisany sekret
func (a *App) ResolveSecrets(c config.Config) config.Config {
	old := a.Config()
	pairs := [][2]*string{{&c.PveToken, &old.PveToken}, {&c.NtfyToken, &old.NtfyToken}, {&c.PushToken, &old.PushToken}, {&c.PushUser, &old.PushUser}}
	for _, p := range pairs {
		if *p[0] == Masked {
			*p[0] = *p[1]
		}
	}
	return c
}
