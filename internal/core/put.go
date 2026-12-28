package core

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Wgrywanie plików na wybraną maszynę. Plik idzie w kawałkach prosto do pliku tymczasowego obok celu i dopiero cały
// dostaje właściwą nazwę, więc przerwane wgrywanie niczego nie psuje.

type putJob struct {
	spec, wrap, tmp, dst string
	mode, owner          string // puste: jak zwykły nowy plik albo jak nadpisywany
	size, got            int64
	busy                 bool
	at                   time.Time
}

// PutChunkMax – największy kawałek przyjmowany z przeglądarki
const PutChunkMax = 16 << 20

func putWrap(target string) string {
	if id, ok := strings.CutPrefix(target, "ct:"); ok {
		return "pct exec " + id + " -- "
	}
	return ""
}

var (
	rePutMode  = regexp.MustCompile(`^0?[0-7]{3}$`)
	rePutOwner = regexp.MustCompile(`^[a-z0-9_][a-z0-9_.-]{0,31}(:[a-z0-9_][a-z0-9_.-]{0,31})?$`)
)

// chkOwn – czy właściciel istnieje na tej maszynie; same liczby przechodzą zawsze
func chkOwn(owner string) string {
	u, g, _ := strings.Cut(owner, ":")
	s := ""
	for _, x := range [][2]string{{"passwd", u}, {"group", g}} {
		if x[1] != "" && strings.Trim(x[1], "0123456789") != "" {
			s += "getent " + x[0] + " " + quote(x[1]) + " >/dev/null 2>&1 || grep -q " + quote("^"+x[1]+":") + " /etc/" + x[0] + " || echo '@noowner'; "
		}
	}
	return s
}

func putName(n string) error {
	if n == "" || n == "." || n == ".." || len(n) > 200 || strings.ContainsAny(n, "/\\") || strings.ContainsFunc(n, unicode.IsControl) {
		return errors.New("nieprawidłowa nazwa pliku")
	}
	return nil
}

// PutStart – sprawdza katalog, wolne miejsce i czy plik już jest. exists=true: przeglądarka pyta, czy nadpisać.
func (a *App) PutStart(target, dir, name string, size int64, over bool, mode, owner string) (map[string]any, error) {
	spec, _, _, err := a.termTarget(target)
	if err != nil {
		return nil, err
	}
	if err := putName(name); err != nil {
		return nil, err
	}
	if size < 0 {
		return nil, errors.New("nieprawidłowy rozmiar")
	}
	dir = strings.TrimSpace(dir)
	if dir == "" || dir == "~" {
		dir = "~"
	} else if !strings.HasPrefix(dir, "/") || strings.ContainsFunc(dir, unicode.IsControl) {
		return nil, errors.New("katalog: pełna ścieżka, np. /root")
	} else {
		dir = path.Clean(dir)
	}
	if mode != "" && !rePutMode.MatchString(mode) || owner != "" && !rePutOwner.MatchString(owner) {
		return nil, errors.New("nieprawidłowy właściciel albo prawa")
	}
	id := newID()
	cd := "cd " + quote(dir)
	if dir == "~" {
		cd = `cd "${HOME:-/root}"`
	}
	tmp := ".baldur-" + id[:12] + ".part"
	sc := cd + ` 2>/dev/null || { echo "@nodir"; exit 0; }
echo "@dir $(pwd)"; [ ! -d ` + quote("./"+name) + ` ] || { echo "@isdir"; exit 0; }; [ ! -e ` + quote("./"+name) + ` ] || echo "@exists"
echo "@free $(df -Pk . | awk 'NR == 2 { print $4 }')"; [ -w . ] || echo "@ro"; ` + chkOwn(owner) + `echo "@end"`
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	defer cancel()
	w := putWrap(target)
	in := ""
	if w != "" {
		in = " </dev/null"
	}
	real, exists, end, free := "", false, false, int64(-1)
	var bad error
	_, err = a.run.Run(ctx, spec, w+"sh -c "+quote(sc)+in, nil, func(l string) {
		k, v, _ := strings.Cut(strings.TrimSpace(l), " ")
		switch k {
		case "@nodir":
			bad = errors.New("nie ma takiego katalogu: " + dir)
		case "@isdir":
			bad = errors.New("jest już katalog o nazwie " + name)
		case "@noowner":
			bad = errors.New("nie ma takiego użytkownika albo grupy: " + owner)
		case "@ro":
			bad = errors.New("brak prawa zapisu w tym katalogu")
		case "@dir":
			real = v
		case "@exists":
			exists = true
		case "@free":
			if n, err := strconv.ParseInt(v, 10, 64); err == nil {
				free = n << 10
			}
		case "@end":
			end = true
		}
	})
	switch {
	case err != nil:
		return nil, err
	case bad != nil:
		return nil, bad
	case !end || !strings.HasPrefix(real, "/"):
		return nil, errors.New("maszyna nie odpowiedziała")
	case free >= 0 && free < size+(16<<20):
		return nil, fmt.Errorf("za mało miejsca: wolne %s", sizeGB(free))
	case exists && !over:
		return map[string]any{"exists": true, "dir": real}, nil
	}
	a.mu.Lock()
	if a.puts == nil {
		a.puts = map[string]*putJob{}
	}
	for k, p := range a.puts {
		if time.Since(p.at) > 6*time.Hour {
			delete(a.puts, k)
		}
	}
	a.puts[id] = &putJob{spec: spec, wrap: w, tmp: path.Join(real, tmp), dst: path.Join(real, name), mode: mode, owner: owner, size: size, at: time.Now()}
	a.mu.Unlock()
	a.log.Printf("wgrywanie: %s → %s:%s", name, target, real)
	return map[string]any{"id": id, "dir": real, "chunk": PutChunkMax}, nil
}

// PutChunk – kolejny kawałek; from to miejsce, od którego się zaczyna (kolejność musi się zgadzać)
func (a *App) PutChunk(id string, from int64, b []byte) error {
	a.mu.Lock()
	p := a.puts[id]
	ok := p != nil && !p.busy && p.got == from && from+int64(len(b)) <= p.size && len(b) > 0
	if ok {
		p.busy, p.at = true, time.Now()
	}
	a.mu.Unlock()
	if !ok {
		return errors.New("wgrywanie przerwane – zacznij od nowa")
	}
	op := ">>"
	if from == 0 {
		op = ">"
	}
	ctx, cancel := context.WithTimeout(a.ctx, 5*time.Minute)
	defer cancel()
	// po zapisie sprawdzamy rozmiar: kawałek powtórzony po zerwanym połączeniu nie może się dopisać dwa razy
	sc := "umask 022; cat " + op + quote(p.tmp) + ` && echo "@n $(wc -c <` + quote(p.tmp) + `)"`
	n, last := int64(-1), ""
	_, err := a.run.Run(ctx, p.spec, p.wrap+"sh -c "+quote(sc)+" 2>&1", b, func(l string) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), "@n "); ok {
			n, _ = strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		} else if l != "" {
			last = l
		}
	})
	a.mu.Lock()
	defer a.mu.Unlock()
	p.busy = false
	if err != nil {
		return err
	}
	if n != from+int64(len(b)) {
		if last == "" {
			last = "rozmiar się nie zgadza"
		}
		return errors.New("nie udało się zapisać: " + last)
	}
	p.got = n
	return nil
}

// PutEnd – cały plik dostaje właściwą nazwę; abort: sprząta
func (a *App) PutEnd(id string, abort bool) error {
	a.mu.Lock()
	p := a.puts[id]
	delete(a.puts, id)
	a.mu.Unlock()
	if p == nil {
		if abort {
			return nil
		}
		return errors.New("wgrywanie przerwane – zacznij od nowa")
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(a.ctx), 60*time.Second)
	defer cancel()
	in := ""
	if p.wrap != "" {
		in = " </dev/null"
	}
	sc := "rm -f " + quote(p.tmp)
	if !abort && p.got == p.size {
		mk := ""
		if p.size == 0 {
			mk = ": >" + quote(p.tmp) + " && "
		}
		own := ""
		if p.owner != "" {
			own += "chown " + quote(p.owner) + " " + quote(p.tmp) + " && "
		}
		if p.mode != "" {
			own += "chmod " + p.mode + " " + quote(p.tmp) + " && "
		}
		// nadpisywany plik zachowuje prawa i właściciela
		sc = mk + "{ [ ! -e " + quote(p.dst) + " ] || { chmod --reference=" + quote(p.dst) + " " + quote(p.tmp) + "; chown --reference=" + quote(p.dst) + " " + quote(p.tmp) + "; } 2>/dev/null; " + own + "mv -f " + quote(p.tmp) + " " + quote(p.dst) + "; } && echo @ok"
	}
	done := false
	_, err := a.run.Run(ctx, p.spec, p.wrap+"sh -c "+quote(sc)+in, nil, func(l string) { done = done || strings.TrimSpace(l) == "@ok" })
	switch {
	case abort:
		return nil
	case err != nil:
		return err
	case !done:
		return errors.New("nie udało się zapisać pliku " + p.dst)
	}
	return nil
}
