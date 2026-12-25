package core

// Terminal w przeglądarce: powłoka z PTY po stałym połączeniu SSH. Kontenery przez pve1 (pct enter),
// hosty wprost. Przeglądarka pyta o dane długim zapytaniem (termRead), więc działa też za NPM bez WebSocketów
// i w oknie Windows.

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// TermConn – sesja z terminalem (sshx.Shell albo udawana w trybie pokazowym).
type TermConn interface {
	io.ReadWriteCloser
	Resize(cols, rows int) error
}

// ShellFunc – otwiera powłokę; ustawiane w main (sshx.Pool) i w demie.
var ShellFunc func(spec, cmd string, cols, rows int) (TermConn, error)

const (
	termBuf     = 512 << 10       // tyle ostatniego wyjścia trzyma Baldur (powrót na kartę, odświeżenie strony)
	termMax     = 6               // otwartych naraz
	termNoView  = 3 * time.Minute // nikt nie patrzy – zamknij
	termNoInput = 2 * time.Hour   // nic nie wpisano – zamknij
	termWait    = 20 * time.Second
)

type term struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Target string `json:"target"`
	Since  int64  `json:"since"`

	conn     TermConn
	mu       sync.Mutex
	buf      []byte
	base     int64 // przesunięcie buf[0] w całym strumieniu
	end      bool
	endAt    time.Time
	why      string
	wake     chan struct{}
	lastIn   time.Time
	lastSeen time.Time
}

type terms struct {
	mu sync.Mutex
	m  map[string]*term
}

var reCtID = regexp.MustCompile(`^[1-9][0-9]{2,8}$`)

// termTarget – „host:<spec>” albo „ct:<id>” → host SSH, polecenie, tytuł
func (a *App) termTarget(t string) (spec, cmd, title string, err error) {
	a.mu.Lock()
	cfg := a.cfg
	a.mu.Unlock()
	if id, ok := strings.CutPrefix(t, "ct:"); ok {
		if !reCtID.MatchString(id) {
			return "", "", "", errors.New("zły numer kontenera")
		}
		if cfg.Pve == "" {
			return "", "", "", errors.New("brak hosta Proxmox VE w ustawieniach")
		}
		name := id
		for _, m := range a.Machines() {
			if m.Kind == "CT" && m.ID == id {
				name = id + " " + m.Name
			}
		}
		// pct enter – powłoka logowania w kontenerze jako root (tak jak konsola w Proxmoxie)
		return cfg.Pve, "exec pct enter " + id, "CT " + name, nil
	}
	if spec, ok := strings.CutPrefix(t, "host:"); ok && slices.Contains(cfg.Targets(), spec) {
		return spec, "", hostTitle(spec), nil
	}
	return "", "", "", errors.New("nieznana maszyna")
}

func hostTitle(spec string) string {
	h := spec
	if i := strings.Index(h, "@"); i >= 0 {
		h = h[i+1:]
	}
	if i := strings.Index(h, "."); i > 0 {
		h = h[:i]
	}
	return h
}

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// TermOpen – nowa sesja; zwraca jej numer.
func (a *App) TermOpen(target string, cols, rows int) (map[string]any, error) {
	if ShellFunc == nil {
		return nil, errors.New("terminal niedostępny w tej wersji")
	}
	spec, cmd, title, err := a.termTarget(target)
	if err != nil {
		return nil, err
	}
	cols, rows = clamp(cols, 20, 500, 120), clamp(rows, 5, 300, 32)
	a.terms.mu.Lock()
	if a.terms.m == nil {
		a.terms.m = map[string]*term{}
		go a.termJanitor()
	}
	n := len(a.terms.m)
	a.terms.mu.Unlock()
	if n >= termMax {
		return nil, fmt.Errorf("otwartych jest już %d terminali – zamknij któryś", n)
	}
	// jedno połączenie SSH ma ograniczoną liczbę sesji – część musi zostać na sprawdzanie i aktualizacje
	same := 0
	for _, t := range a.Terms() {
		if s, _, _, _ := a.termTarget(t.Target); s == spec {
			same++
		}
	}
	if same >= 4 {
		return nil, errors.New("przez to połączenie SSH są już 4 terminale – zamknij któryś")
	}
	c, err := ShellFunc(spec, cmd, cols, rows)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", title, err)
	}
	now := time.Now()
	t := &term{ID: newID(), Title: title, Target: target, Since: now.UnixMilli(), conn: c, wake: make(chan struct{}), lastIn: now, lastSeen: now}
	a.terms.mu.Lock()
	a.terms.m[t.ID] = t
	a.terms.mu.Unlock()
	log.Printf("terminal: opened %s (%s)", title, target)
	go a.termPump(t)
	a.changed()
	return map[string]any{"id": t.ID, "title": title}, nil
}

func clamp(v, lo, hi, def int) int {
	if v == 0 {
		return def
	}
	return max(lo, min(hi, v))
}

func (a *App) termPump(t *term) {
	b := make([]byte, 32<<10)
	for {
		n, err := t.conn.Read(b)
		t.mu.Lock()
		if n > 0 {
			t.buf = append(t.buf, b[:n]...)
			if over := len(t.buf) - termBuf; over > 0 {
				t.buf = append([]byte(nil), t.buf[over:]...)
				t.base += int64(over)
			}
		}
		if err != nil {
			t.end = true
			if t.why == "" {
				t.why = "sesja zakończona"
			}
			t.endAt = time.Now()
		}
		close(t.wake)
		t.wake = make(chan struct{})
		end := t.end
		t.mu.Unlock()
		if end {
			t.conn.Close()
			log.Printf("terminal: closed %s", t.Title)
			a.changed()
			return
		}
	}
}

func (a *App) term(id string) (*term, error) {
	a.terms.mu.Lock()
	defer a.terms.mu.Unlock()
	if t := a.terms.m[id]; t != nil {
		return t, nil
	}
	return nil, errors.New("tej sesji już nie ma")
}

// TermRead – wyjście od miejsca from; czeka do 20 s na nowe dane (długie zapytanie).
func (a *App) TermRead(id string, from int64) (map[string]any, error) {
	t, err := a.term(id)
	if err != nil {
		return map[string]any{"end": true, "why": err.Error(), "next": from}, nil
	}
	deadline := time.After(termWait)
	for {
		t.mu.Lock()
		t.lastSeen = time.Now()
		if from < t.base {
			from = t.base // najstarsze dane już wypadły z bufora
		}
		top := t.base + int64(len(t.buf))
		if from > top {
			from = top
		}
		if from < top || t.end {
			d := t.buf[from-t.base:]
			end, why := t.end, t.why
			t.mu.Unlock()
			if end && from >= top {
				a.termDrop(id)
			}
			return map[string]any{"data": base64.StdEncoding.EncodeToString(d), "next": top, "end": end && from >= top, "why": why}, nil
		}
		w := t.wake
		t.mu.Unlock()
		select {
		case <-w:
		case <-deadline:
			return map[string]any{"data": "", "next": from}, nil
		case <-a.ctx.Done():
			return nil, errors.New("Baldur się zamyka")
		}
	}
}

// TermWrite – naciśnięte klawisze (tekst w UTF-8).
func (a *App) TermWrite(id, data string) error {
	t, err := a.term(id)
	if err != nil {
		return err
	}
	if len(data) > 64<<10 {
		return errors.New("za dużo naraz")
	}
	t.mu.Lock()
	t.lastIn, t.lastSeen = time.Now(), time.Now()
	t.mu.Unlock()
	_, err = io.WriteString(t.conn, data)
	return err
}

func (a *App) TermResize(id string, cols, rows int) error {
	t, err := a.term(id)
	if err != nil {
		return err
	}
	return t.conn.Resize(clamp(cols, 20, 500, 120), clamp(rows, 5, 300, 32))
}

func (a *App) TermClose(id string) error {
	t, err := a.term(id)
	if err != nil {
		return nil
	}
	t.mu.Lock()
	t.why = "zamknięty"
	t.mu.Unlock()
	t.conn.Close()
	a.termDrop(id)
	return nil
}

func (a *App) termDrop(id string) {
	a.terms.mu.Lock()
	_, ok := a.terms.m[id]
	delete(a.terms.m, id)
	a.terms.mu.Unlock()
	if ok {
		a.changed()
	}
}

// Terms – otwarte sesje (lista w stanie strony)
func (a *App) Terms() []*term {
	a.terms.mu.Lock()
	defer a.terms.mu.Unlock()
	out := []*term{}
	for _, t := range a.terms.m {
		out = append(out, t)
	}
	slices.SortFunc(out, func(x, y *term) int { return int(x.Since - y.Since) })
	return out
}

func (a *App) termJanitor() {
	tk := time.NewTicker(30 * time.Second)
	defer tk.Stop()
	for {
		select {
		case <-a.ctx.Done():
			for _, t := range a.Terms() {
				t.conn.Close()
			}
			return
		case <-tk.C:
		}
		for _, t := range a.Terms() {
			t.mu.Lock()
			why := ""
			if time.Since(t.lastSeen) > termNoView {
				why = "nikt nie patrzył od kilku minut"
			} else if time.Since(t.lastIn) > termNoInput {
				why = "nic nie wpisano od 2 godzin"
			}
			if t.end && time.Since(t.endAt) > time.Minute {
				t.mu.Unlock()
				a.termDrop(t.ID)
				continue
			}
			if why != "" && t.why == "" {
				t.why = "zamknięty: " + why
			}
			t.mu.Unlock()
			if why != "" {
				t.conn.Close()
			}
		}
	}
}
