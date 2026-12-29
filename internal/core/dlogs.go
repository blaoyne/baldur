package core

// Logi kontenera Dockera na żywo. Osobna, mała pula sesji: terminale, sprawdzanie i aktualizacje mają swoje miejsca
// na połączeniu SSH. Przeglądarka pyta długim zapytaniem (dlogRead), tak jak terminal. Treść logu nigdzie się nie zapisuje.

import (
	"errors"
	"fmt"
	"io"
	"log"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// StreamFunc – polecenie bez terminala, z otwartym wejściem; ustawiane w main (sshx.Pool) i w demie.
var StreamFunc func(spec, cmd string) (io.ReadWriteCloser, error)

const (
	dlogMax    = 4 // otwartych naraz
	dlogSame   = 2 // przez jedno połączenie SSH
	dlogBytes  = 2 << 20
	dlogLines  = 20000
	dlogCut    = 16 << 10 // dłuższa linia jest ucinana
	dlogRate   = 4 << 20  // bajtów na sekundę; kontener, który zalewa log, nie zajmie całego łącza
	dlogOut    = 512 << 10
	dlogOutMax = 3000
)

var (
	dlogBeat   = 20 * time.Second // znak życia dla maszyny
	dlogNoView = time.Minute      // nikt nie czyta – koniec
)

type dlogLine struct {
	t int64 // unix ms, 0 = nieznany
	s string
}

type dlog struct {
	id, title, target, mark string
	conn                    io.ReadWriteCloser

	mu       sync.Mutex
	lines    []dlogLine
	base     int64 // numer lines[0]
	size     int
	end      bool
	endAt    time.Time
	why      string
	state    string // stan kontenera po końcu logu, np. „exited”
	code     int
	wake     chan struct{}
	lastSeen time.Time
}

type dlogs struct {
	mu sync.Mutex
	m  map[string]*dlog
	n  map[string]int // sesje w trakcie otwierania i otwarte, na połączenie
}

// dlogCmd – docker logs ze znacznikami czasu. Kończy się razem z wejściem: gdy Baldur zamknie sesję, zniknie albo przez
// 70 s nie da znaku życia, skrypt sam ubija „docker logs” (sam Docker zauważyłby to dopiero przy następnej linii logu).
// Kontener uruchomiony ponownie jest czytany dalej. mark – losowy przedrostek linii od skryptu, log go nie podrobi.
func dlogCmd(name string, tail int, mark string) string {
	return `PATH="$PATH:/usr/local/bin"; n=` + quote(name) + `; k=` + quote(mark) + `; a="--tail ` + strconv.Itoa(tail) + `"; p=; w=
command -v docker >/dev/null 2>&1 || { echo "$k err na tej maszynie nie ma Dockera"; exit 0; }
i() { timeout 15 docker inspect --type container --format '{{.State.StartedAt}} {{.State.Status}} {{.State.ExitCode}}' "$n" 2>&1; }
s=$(i) || { echo "$k err $(printf '%s' "$s" | tail -n 1)"; exit 0; }
exec 3<&0 </dev/null
trap 'trap "" TERM; kill $p $w 2>/dev/null; exit 0' TERM HUP INT
( trap - TERM HUP INT; while [ "$(timeout 70 dd bs=1 count=1 2>/dev/null <&3 | wc -c)" -eq 1 ]; do :; done; kill -TERM $$ ) >/dev/null 2>&1 &
w=$!
exec 3<&-
c=0
while :; do
  docker logs -t $a -f "$n" 2>&1 &
  p=$!; wait $p; r=$?; d=$(date +%s.%N)
  o=$s; s=$(i) || { echo; echo "$k st removed 0"; break; }
  [ $r -eq 0 ] || { echo; echo "$k err docker logs: kod $r"; break; }
  case "$s" in
  *" running "* | *" restarting "* | *" paused "*) ;;
  *) echo; echo "$k st ${s#* }"; break ;;
  esac
  if [ "${o%% *}" != "${s%% *}" ]; then c=0; echo; echo "$k again"; else c=$((c + 1)); fi
  [ $c -lt 90 ] || { echo; echo "$k st ${s#* }"; break; }
  a="--since $d"; sleep 1
done
trap - TERM; kill $w 2>/dev/null; exit 0`
}

// DlogOpen – zaczyna czytać log; tail to 200, 1000 albo 5000 ostatnich linii
func (a *App) DlogOpen(target, name string, tail int) (map[string]any, error) {
	if StreamFunc == nil {
		return nil, errors.New("logi niedostępne w tej wersji")
	}
	if !reDockName.MatchString(name) {
		return nil, errors.New("nieprawidłowa nazwa kontenera")
	}
	if tail != 1000 && tail != 5000 {
		tail = 200
	}
	spec, _, title, err := a.termTarget(target)
	if err != nil {
		return nil, err
	}
	a.dlogs.mu.Lock()
	if a.dlogs.m == nil {
		a.dlogs.m, a.dlogs.n = map[string]*dlog{}, map[string]int{}
		go a.dlogJanitor()
	}
	all := 0
	for _, n := range a.dlogs.n {
		all += n
	}
	if all >= dlogMax || a.dlogs.n[spec] >= dlogSame {
		a.dlogs.mu.Unlock()
		return nil, errors.New("otwartych jest już za dużo logów, zamknij któryś")
	}
	a.dlogs.n[spec]++
	a.dlogs.mu.Unlock()
	free := func() { a.dlogs.mu.Lock(); a.dlogs.n[spec]--; a.dlogs.mu.Unlock() }
	mark := "@" + newID()
	cmd := "sh -c " + quote(dlogCmd(name, tail, mark))
	if id, ok := strings.CutPrefix(target, "ct:"); ok {
		cmd = "exec pct exec " + id + " -- " + cmd
	}
	c, err := StreamFunc(spec, cmd)
	if err != nil {
		free()
		return nil, fmt.Errorf("%s: %v", title, err)
	}
	d := &dlog{id: newID(), title: title, target: target, mark: mark, conn: c, wake: make(chan struct{}), lastSeen: time.Now()}
	a.dlogs.mu.Lock()
	a.dlogs.m[d.id] = d
	a.dlogs.mu.Unlock()
	log.Printf("docker logs: opened %s on %s", name, target)
	stop := make(chan struct{})
	go func() {
		tk := time.NewTicker(dlogBeat)
		defer tk.Stop()
		for {
			select {
			case <-stop:
				return
			case <-tk.C:
				if _, err := c.Write([]byte{'\n'}); err != nil {
					return
				}
			}
		}
	}()
	go func() {
		d.pump()
		close(stop)
		c.Close()
		free()
		log.Printf("docker logs: closed %s on %s", name, target)
	}()
	return map[string]any{"id": d.id, "title": title, "name": name}, nil
}

// pump – czyta strumień i dzieli go na linie
func (d *dlog) pump() {
	b := make([]byte, 32<<10)
	var part []byte
	skip := false
	win, got := time.Now(), 0
	for {
		n, err := d.conn.Read(b)
		var add []string
		for rest := b[:n]; len(rest) > 0; {
			i := slices.Index(rest, '\n')
			chunk := rest
			if i >= 0 {
				chunk = rest[:i]
			}
			if !skip {
				part = append(part, chunk...)
				if len(part) > dlogCut { // reszta tej linii przepada
					part, skip = append(part[:dlogCut:dlogCut], " …"...), true
				}
			}
			if i < 0 {
				break
			}
			add = append(add, string(part))
			part, skip, rest = part[:0], false, rest[i+1:]
		}
		if err != nil && len(part) > 0 {
			add = append(add, string(part))
		}
		d.mu.Lock()
		for _, l := range add {
			d.addLocked(l)
		}
		if err != nil {
			d.end, d.endAt = true, time.Now()
			if d.why == "" && d.state == "" {
				d.why = "połączenie z maszyną zerwane"
			}
		}
		if len(add) > 0 || err != nil {
			close(d.wake)
			d.wake = make(chan struct{})
		}
		d.mu.Unlock()
		if err != nil {
			return
		}
		if got += n; got > dlogRate {
			if w := time.Second - time.Since(win); w > 0 {
				time.Sleep(w)
			}
			win, got = time.Now(), 0
		} else if time.Since(win) > time.Second {
			win, got = time.Now(), 0
		}
	}
}

func (d *dlog) addLocked(l string) {
	l = strings.TrimRight(l, "\r")
	if m, ok := strings.CutPrefix(l, d.mark+" "); ok {
		k, v, _ := strings.Cut(m, " ")
		switch k {
		case "err":
			d.why = strings.TrimPrefix(v, "Error response from daemon: ")
		case "st":
			st, code, _ := strings.Cut(v, " ")
			d.state = st
			d.code, _ = strconv.Atoi(code)
		case "again":
			d.push(dlogLine{time.Now().UnixMilli(), d.mark})
		}
		return
	}
	x := dlogLine{s: l}
	if ts, rest, _ := strings.Cut(l, " "); len(ts) >= 20 && len(ts) <= 35 && ts[4] == '-' {
		if t, err := time.Parse(time.RFC3339Nano, ts); err == nil {
			x = dlogLine{t.UnixMilli(), rest}
		}
	}
	if x.t == 0 && l == "" { // pusta linia przed znacznikiem skryptu
		return
	}
	// zostają tabulatory i sekwencje kolorów; reszta znaków sterujących tylko śmieci
	x.s = strings.Map(func(r rune) rune {
		if r < 32 && r != '\t' && r != 27 || r == 127 {
			return -1
		}
		return r
	}, strings.ToValidUTF8(x.s, "�"))
	d.push(x)
}

func (d *dlog) push(x dlogLine) {
	d.lines = append(d.lines, x)
	d.size += len(x.s) + 16
	if d.size <= dlogBytes && len(d.lines) <= dlogLines {
		return
	}
	// z zapasem, żeby nie przepisywać całości przy każdej linii
	i := 0
	for ; i < len(d.lines)-1 && (d.size > dlogBytes*7/8 || len(d.lines)-i > dlogLines*7/8); i++ {
		d.size -= len(d.lines[i].s) + 16
	}
	d.lines = append([]dlogLine(nil), d.lines[i:]...)
	d.base += int64(i)
}

func (a *App) dlogGet(id string) *dlog {
	a.dlogs.mu.Lock()
	defer a.dlogs.mu.Unlock()
	return a.dlogs.m[id]
}

// DlogRead – linie od numeru from; czeka do 20 s na nowe. „again” – numery linii, przy których kontener ruszył od nowa.
func (a *App) DlogRead(id string, from int64) (map[string]any, error) {
	d := a.dlogGet(id)
	if d == nil {
		return map[string]any{"gone": true, "end": true, "next": from, "lines": [][]any{}}, nil
	}
	deadline := time.After(termWait)
	for {
		d.mu.Lock()
		d.lastSeen = time.Now()
		lost := int64(0)
		if from < d.base {
			lost, from = d.base-from, d.base
		}
		top := d.base + int64(len(d.lines))
		from = min(from, top)
		if from < top || d.end {
			out, n := [][]any{}, 0
			for _, x := range d.lines[from-d.base:] {
				if len(out) >= dlogOutMax || n > dlogOut {
					break
				}
				if x.s == d.mark {
					out = append(out, []any{x.t, "", 1})
				} else {
					out = append(out, []any{x.t, x.s})
				}
				n += len(x.s) + 16
			}
			next := from + int64(len(out))
			end := d.end && next >= top
			r := map[string]any{"lines": out, "next": next, "lost": lost, "end": end}
			if end {
				r["why"], r["state"], r["code"] = d.why, d.state, d.code
			}
			d.mu.Unlock()
			return r, nil
		}
		w := d.wake
		d.mu.Unlock()
		select {
		case <-w:
		case <-deadline:
			return map[string]any{"lines": [][]any{}, "next": from}, nil
		case <-a.ctx.Done():
			return nil, errors.New("Baldur się zamyka")
		}
	}
}

// DlogClose – zamknięte okno; polecenie na maszynie kończy się samo, gdy straci wejście
func (a *App) DlogClose(id string) error {
	if d := a.dlogGet(id); d != nil {
		d.conn.Close()
		a.dlogs.mu.Lock()
		delete(a.dlogs.m, id)
		a.dlogs.mu.Unlock()
	}
	return nil
}

func (a *App) dlogJanitor() {
	tk := time.NewTicker(10 * time.Second)
	defer tk.Stop()
	for {
		quit := false
		select {
		case <-a.ctx.Done():
			quit = true
		case <-tk.C:
		}
		a.dlogs.mu.Lock()
		var l []*dlog
		for _, d := range a.dlogs.m {
			l = append(l, d)
		}
		a.dlogs.mu.Unlock()
		for _, d := range l {
			d.mu.Lock()
			old := time.Since(d.lastSeen) > dlogNoView
			d.mu.Unlock()
			if quit || old {
				_ = a.DlogClose(d.id)
			}
		}
		if quit {
			return
		}
	}
}
