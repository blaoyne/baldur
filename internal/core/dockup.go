package core

// Aktualizacja obrazów Dockera: tylko usługi z plikiem compose, wskazane przez użytkownika. Najpierw migawka kontenera LXC
// (a gdy magazyn jej nie umie – kopia zapasowa), potem pobranie obrazu, podmiana i sprawdzenie, czy usługa wstała.

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// reKeep – bazy danych, Immich i Valhalla (gotowy graf tras na dysku): nowy obraz może wymagać ręcznej migracji albo wielu godzin przebudowy, więc domyślnie nie są zaznaczone
var reKeep = regexp.MustCompile(`(?i)(postgres|pgvecto|vectorchord|timescale|mysql|mariadb|percona|mongo|redis|valkey|keydb|influx|clickhouse|elasticsearch|opensearch|meilisearch|qdrant|couchdb|cassandra|immich|valhalla)`)

var dockPath = "" // tylko dla testów

type dockProj struct {
	Name, Dir, Files, Env string
	Svcs, Names           []string
}

type dockTodo struct {
	m     *Machine
	names []string
	projs []*dockProj
}

// dockPick – z wybranych nazw kontenerów robi listę projektów; klucz maszyny → nazwy
func (a *App) dockPickLocked(sel map[string][]string) []*dockTodo {
	a.img.load()
	var out []*dockTodo
	for _, m := range a.last {
		want := sel[m.Key]
		if len(want) == 0 || m.Kind == "PVE" || m.Kind == "PBS" {
			continue
		}
		t := &dockTodo{m: m}
		for _, x := range a.img.By[m.Key] {
			if x.State != "new" || !x.Up || !slices.Contains(want, x.Name) {
				continue
			}
			i := slices.IndexFunc(t.projs, func(p *dockProj) bool { return p.Name == x.Proj && p.Files == x.Files })
			if i < 0 {
				i = len(t.projs)
				t.projs = append(t.projs, &dockProj{Name: x.Proj, Dir: x.Dir, Files: x.Files, Env: x.Env})
			}
			p := t.projs[i]
			if !slices.Contains(p.Svcs, x.Svc) {
				p.Svcs = append(p.Svcs, x.Svc)
			}
			p.Names = append(p.Names, x.Name)
			t.names = append(t.names, x.Name)
		}
		if len(t.projs) > 0 {
			out = append(out, t)
		}
	}
	return out
}

// DockUp – aktualizacja wskazanych kontenerów; safe: najpierw migawka albo kopia
func (a *App) DockUp(sel map[string][]string, safe bool) error {
	a.mu.Lock()
	l := a.dockPickLocked(sel)
	a.mu.Unlock()
	if len(l) == 0 {
		return errors.New("nie ma czego aktualizować – sprawdź aktualizacje jeszcze raz")
	}
	j, err := a.dockStart(l, false)
	if err != nil {
		return err
	}
	go a.dockRun(j, l, safe)
	a.changed()
	return nil
}

func (a *App) dockStart(l []*dockTodo, win bool) (*Job, error) {
	title := "Aktualizacja obrazów Dockera"
	if win {
		title = "Okno serwisowe: obrazy Dockera"
	}
	j, err := a.startJob("docker", title)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	j.Win = win
	for _, t := range l {
		j.Queue = append(j.Queue, &QItem{Key: t.m.Key, Kind: t.m.Kind, ID: t.m.ID, Name: t.m.Name, State: "wait", Note: strings.Join(t.names, ", "), Steps: []Step{}, Log: []string{}, Count: len(t.names)})
	}
	a.mu.Unlock()
	return j, nil
}

func dockScript(p *dockProj) []byte {
	var b strings.Builder
	arr := func(n string, l []string) {
		b.WriteString(n + "=(")
		for _, x := range l {
			b.WriteString(" " + quote(x))
		}
		b.WriteString(" )\n")
	}
	args := []string{"-p", p.Name}
	for _, f := range strings.Split(p.Files, ",") {
		if f != "" {
			args = append(args, "-f", f)
		}
	}
	for _, f := range strings.Split(p.Env, ",") {
		if f != "" {
			args = append(args, "--env-file", f)
		}
	}
	b.WriteString("export LC_ALL=C.UTF-8 PATH=" + dockPath + "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin\nDIR=" + quote(p.Dir) + "\n")
	arr("A", args)
	arr("S", p.Svcs)
	b.WriteString(dockSh)
	return []byte(b.String())
}

const dockSh = `cd "$DIR" || { echo "@e nie ma katalogu $DIR"; exit 1; }
docker compose version >/dev/null 2>&1 || { echo "@e na tej maszynie nie ma docker compose"; exit 1; }
c() { docker compose --progress plain "${A[@]}" "$@"; }
psq() { c ps -aq "$@" 2>/dev/null; }
old=(); cid=()
for i in $(psq "${S[@]}"); do cid+=("$i"); old+=("$(docker inspect -f '{{.Image}}' "$i")"); done
# usługi korzystające z sieci podmienianego kontenera (np. zza VPN) trzeba utworzyć razem z nim
X=()
for i in $(psq); do
  n=$(docker inspect -f '{{.HostConfig.NetworkMode}}' "$i"); s=$(docker inspect -f '{{index .Config.Labels "com.docker.compose.service"}}' "$i")
  case " ${S[*]} ${X[*]} " in *" $s "*) continue ;; esac
  for k in "${cid[@]}"; do [ "$n" = "container:$k" ] && { X+=("$s"); break; }; done
done
echo "@@ Pobieranie: ${S[*]}"
c pull "${S[@]}" 2>&1 || { echo "@e nie udało się pobrać obrazu; nic nie zostało zmienione"; exit 1; }
echo "@@ Uruchamianie: ${S[*]}"
c up -d --no-deps "${S[@]}" 2>&1 || { echo "@e docker compose nie uruchomił usługi"; exit 1; }
if [ ${#X[@]} -gt 0 ]; then
  echo "@@ Uruchamianie: ${X[*]}"
  c up -d --no-deps --force-recreate "${X[@]}" 2>&1 || { echo "@e docker compose nie uruchomił usługi"; exit 1; }
fi
echo "@@ Sprawdzenie"
good=0; bad=; slow=
for t in $(seq 1 ${BALDUR_TRIES:-60}); do
  bad=; slow=
  for s in "${S[@]}" "${X[@]}"; do
    ids=$(psq "$s"); [ -n "$ids" ] || { bad="$bad $s"; continue; }
    for i in $ids; do
      st=$(docker inspect -f '{{.State.Status}} {{if .State.Health}}{{.State.Health.Status}}{{end}}' "$i" 2>/dev/null)
      case "$st" in "running " | "running healthy") ;; "running starting") slow="$slow $s" ;; *) bad="$bad $s" ;; esac
    done
  done
  if [ -z "$bad$slow" ]; then good=$((good + 1)); [ $good -lt 6 ] || break; else good=0; fi
  sleep ${BALDUR_WAIT:-3}
done
if [ -n "$bad" ]; then
  for s in $bad; do echo "── $s"; c logs --no-log-prefix --tail 15 "$s" 2>&1; done
  echo "@e nie wstało po aktualizacji:$bad"; exit 1
fi
[ -z "$slow" ] || echo "jeszcze startuje:$slow"
for o in $(printf '%s\n' "${old[@]}" | sort -u); do case "$(docker image inspect -f '{{.RepoTags}}' "$o" 2>/dev/null)" in *baldur-poprzednia/*) continue ;; esac; docker image rm "$o" >/dev/null 2>&1 && echo "stary obraz usunięty"; done
echo "@ok"
exit 0
`

func (a *App) dockRun(j *Job, l []*dockTodo, safe bool) {
	bad, done, stopped := 0, 0, false
	for _, t := range l {
		q := j.item(t.m.Key)
		a.mu.Lock()
		late := j.Win && a.winLateLocked()
		if j.Stop || late {
			q.State, q.Note = "skip", "zatrzymane"
			if late {
				q.Note = "okno się skończyło"
			} else {
				stopped = true
			}
			a.mu.Unlock()
			continue
		}
		q.State, q.Started = "run", time.Now().Unix()
		a.mu.Unlock()
		a.log.Line("### " + t.m.Name)
		err := a.dockOne(j, q, t, safe)
		a.mu.Lock()
		q.Finished = time.Now().Unix()
		if err != nil {
			bad++
			q.State, q.Note = "err", err.Error()
			if n := len(q.Steps); n > 0 && q.Steps[n-1].State == "run" {
				q.Steps[n-1].State = "err"
			}
		} else {
			done += len(t.names)
			q.State = "ok"
			for i := range a.img.By[t.m.Key] {
				if x := &a.img.By[t.m.Key][i]; slices.Contains(t.names, x.Name) {
					x.State, x.Digest = "ok", ""
				}
			}
			a.img.save()
		}
		a.mu.Unlock()
		a.changed()
	}
	res := fmt.Sprintf("Zaktualizowane obrazy: %d", done)
	if bad > 0 {
		res += fmt.Sprintf(" · %d z błędem (szczegóły w logu)", bad)
	}
	if stopped {
		res += " · zatrzymane na Twoją prośbę"
	}
	if j.Win {
		a.mu.Lock()
		a.win.dock = j
		a.winFinishLocked(a.win.pkg, "")
		a.mu.Unlock()
	}
	a.endJob(j, bad == 0, res)
	go a.Refresh()
}

func (a *App) dockOne(j *Job, q *QItem, t *dockTodo, safe bool) error {
	cfg := a.Config()
	host, wrap := t.m.Target, ""
	if t.m.Kind == "CT" {
		host, wrap = cfg.Pve, "pct exec "+t.m.ID+" -- "
	}
	msg := ""
	step := func(s string) {
		a.mu.Lock()
		if n := len(q.Steps); n > 0 {
			q.Steps[n-1].State = "ok"
		}
		q.Steps = append(q.Steps, Step{Text: s, State: "run"})
		a.mu.Unlock()
		a.jobLine(j, t.m.Name+": "+s)
		a.log.Line("@@ " + s)
	}
	var pull pullLog
	out := func(s string) {
		s = strings.TrimRight(s, "\r")
		if v, ok := strings.CutPrefix(s, "@@ "); ok {
			step(v)
			return
		}
		if v, ok := strings.CutPrefix(s, "@e "); ok {
			msg, s = v, "błąd: "+v
		}
		if s == "" || s == "@ok" {
			return
		}
		if s = pull.line(s); s == "" {
			return
		}
		if !isProgress(s) {
			a.log.Line(s)
		}
		a.mu.Lock()
		q.Log = appendLine(q.Log, time.Now().Format("15:04:05")+"  "+s, isProgress(s), logLines)
		a.mu.Unlock()
		a.changed()
	}
	run := func(cmd string, in []byte, limit time.Duration) error {
		ctx, cancel := context.WithTimeout(a.ctx, limit)
		defer cancel()
		msg = ""
		code, err := a.run.Run(ctx, host, cmd, in, out)
		switch {
		case err != nil:
			return err
		case msg != "":
			return errors.New(msg)
		case code != 0:
			return fmt.Errorf("zakończone kodem %d", code)
		}
		return nil
	}
	if safe && t.m.Kind == "CT" {
		step("Migawka")
		snap := "pct snapshot " + t.m.ID + " baldur" + time.Now().Format("200601021504") + " --description 'Baldur: przed aktualizacją' </dev/null 2>&1"
		if err := run(snap, nil, 15*time.Minute); err != nil {
			a.mu.Lock()
			q.Steps[len(q.Steps)-1].State = "err"
			a.mu.Unlock()
			sto := cfg.BackupSto
			if sto == "" {
				return errors.New("migawka się nie udała, a magazyn kopii nie jest ustawiony – nic nie zostało zmienione")
			}
			a.mu.Lock()
			q.Steps = append(q.Steps[:len(q.Steps)-1:len(q.Steps)-1], Step{Text: "Kopia zapasowa zamiast migawki", State: "run"})
			a.mu.Unlock()
			a.jobLine(j, t.m.Name+": Kopia zapasowa zamiast migawki")
			if err := run("vzdump "+t.m.ID+" --storage "+quote(sto)+" --mode snapshot --notes-template '{{guestname}} {{vmid}}, przed aktualizacją' </dev/null 2>&1", nil, 6*time.Hour); err != nil {
				return errors.New("ani migawka, ani kopia się nie udała – nic nie zostało zmienione")
			}
		}
	}
	cmd := wrap + `sh -c 'f=$(mktemp) && cat > "$f" && bash "$f" </dev/null 2>&1; r=$?; rm -f "$f"; exit $r'`
	for _, p := range t.projs {
		if err := run(cmd, dockScript(p), 45*time.Minute); err != nil {
			return err
		}
	}
	a.mu.Lock()
	if n := len(q.Steps); n > 0 {
		q.Steps[n-1].State = "ok"
	}
	a.mu.Unlock()
	return nil
}

// winDockSelLocked – co z obrazów wchodzi do okna serwisowego: wskazane maszyny, bez baz danych i Immich, chyba że zaznaczono inaczej
func (a *App) winDockSelLocked() map[string][]string {
	w := &a.win
	sel := map[string][]string{}
	if !w.Docker {
		return sel
	}
	a.img.load()
	for _, k := range w.Keys {
		for _, x := range a.img.By[k] {
			on, set := w.DockSet[k+" "+x.Name]
			if !set {
				on = !x.Keep
			}
			if x.State == "new" && x.Up && on {
				sel[k] = append(sel[k], x.Name)
			}
		}
	}
	return sel
}

// winNextLocked – po pakietach przychodzi kolej na obrazy Dockera; gdy nie ma czego robić, zamyka przebieg
func (a *App) winNextLocked(j *Job) {
	a.win.dock, a.win.pkg = nil, j
	if a.ctx.Err() != nil || j != nil && j.Stop || a.winLateLocked() {
		a.winFinishLocked(j, "")
		return
	}
	l := a.dockPickLocked(a.winDockSelLocked())
	if len(l) == 0 {
		a.winFinishLocked(j, "")
		return
	}
	a.win.Phase = "docker"
	_ = a.win.save()
	go func() {
		for {
			dj, err := a.dockStart(l, true)
			if err == nil {
				a.changed()
				a.dockRun(dj, l, true)
				return
			}
			a.mu.Lock()
			if !errors.Is(err, ErrBusy) || a.winLateLocked() {
				a.winFinishLocked(j, "")
				a.mu.Unlock()
				a.changed()
				return
			}
			a.mu.Unlock()
			select {
			case <-a.ctx.Done():
				return
			case <-time.After(min(winPoll, 5*time.Second)):
			}
		}
	}()
}
