package core

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/blaoyne/baldur/internal/config"
)

// Historia aktualizacji: co, gdzie i kiedy zostało zaktualizowane (Pakiety, szczegóły maszyny).
// Zapisywana po każdej aktualizacji i instalacji; przy pierwszym uruchomieniu odtwarzana z logów.

type HistEntry struct {
	At    int64  `json:"at"`
	Kind  string `json:"kind"` // upgrade | install
	MKind string `json:"mkind"`
	ID    string `json:"id,omitempty"`
	Name  string `json:"name"`
	Pkgs  []Pkg  `json:"pkgs"`
	OK    bool   `json:"ok"`
	Sched bool   `json:"sched,omitempty"`
}

const histMax = 600

func histFile() string { return filepath.Join(config.Dir(), "historia.json") }

func (a *App) histLoad() {
	if a.hist != nil {
		return
	}
	a.hist = []HistEntry{}
	if b, err := os.ReadFile(histFile()); err == nil {
		_ = json.Unmarshal(b, &a.hist)
		return
	}
	a.hist = histFromLogs(a.log.Dir())
	a.histSave()
}

func (a *App) histSave() {
	if len(a.hist) > histMax {
		a.hist = a.hist[:histMax]
	}
	if b, err := json.Marshal(a.hist); err == nil {
		tmp := histFile() + ".tmp"
		if os.WriteFile(tmp, b, 0o600) == nil {
			_ = os.Rename(tmp, histFile())
		}
	}
}

// histAdd – wynik jednej maszyny po aktualizacji / instalacji (wywoływane pod a.mu)
func (a *App) histAdd(m *Machine, kind string, sched bool) {
	if m.Skipped != "" || len(m.Packages) == 0 {
		return
	}
	a.histLoad()
	e := HistEntry{At: time.Now().Unix(), Kind: kind, MKind: m.Kind, ID: m.ID, Name: m.Name, Pkgs: m.Packages, OK: !m.Failed, Sched: sched}
	if e.ID == "" || m.Kind != "CT" {
		e.ID = ""
	}
	a.hist = append([]HistEntry{e}, a.hist...)
	a.histSave()
}

// History – najnowsze najpierw
func (a *App) History() []HistEntry {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.histLoad()
	return a.hist
}

var (
	reLogName = regexp.MustCompile(`^baldur-(\d{8})-(\d{6})-(upgrade|install)\.log$`)
	reStamp   = regexp.MustCompile(`^(\d\d):(\d\d):(\d\d)  (.*)$`)
	rePkgLine = regexp.MustCompile(`^pakiet (\S+)  (\S+) → (\S+)(?:  \((.*)\))?$`)
)

// histFromLogs – odtworzenie historii z logów zadań Baldura (aktualizacje i instalacje)
func histFromLogs(dir string) []HistEntry {
	es, _ := os.ReadDir(dir)
	var out []HistEntry
	for _, e := range es {
		mm := reLogName.FindStringSubmatch(e.Name())
		if mm == nil {
			continue
		}
		day, err := time.ParseInLocation("20060102", mm[1], time.Local)
		if err != nil {
			continue
		}
		f, err := os.Open(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var cur *HistEntry
		flush := func() {
			if cur != nil && len(cur.Pkgs) > 0 && cur.Name != "" {
				out = append(out, *cur)
			}
			cur = nil
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		for sc.Scan() {
			sm := reStamp.FindStringSubmatch(strings.TrimRight(sc.Text(), "\r"))
			if sm == nil {
				continue
			}
			h, _ := strconv.Atoi(sm[1])
			mi, _ := strconv.Atoi(sm[2])
			se, _ := strconv.Atoi(sm[3])
			at := day.Add(time.Duration(h)*time.Hour + time.Duration(mi)*time.Minute + time.Duration(se)*time.Second).Unix()
			t := strings.TrimSpace(sm[4])
			switch {
			case strings.HasPrefix(t, "── "):
				flush()
				cur = &HistEntry{At: at, Kind: mm[3], MKind: "HOST", OK: true, Pkgs: []Pkg{}}
				if strings.Contains(t, " ct:") {
					cur.MKind = "CT"
				}
			case cur == nil:
			case strings.HasPrefix(t, "▸ "):
				n := strings.TrimPrefix(t, "▸ ")
				if f := strings.Fields(n); len(f) >= 3 && f[0] == "CT" {
					cur.MKind, cur.ID, cur.Name = "CT", f[1], strings.Join(f[2:], " ")
				} else if cur.Name == "" {
					cur.Name = n
				}
			case strings.HasPrefix(t, "pakiet "):
				if p := rePkgLine.FindStringSubmatch(t); p != nil {
					old := p[2]
					if old == "(nowy)" {
						old = ""
					}
					cur.Pkgs = append(cur.Pkgs, Pkg{Name: p[1], Old: old, New: p[3], Src: p[4]})
				}
			case strings.HasPrefix(t, "wersja: "):
				if cur.MKind != "CT" {
					v := strings.TrimPrefix(t, "wersja: ")
					if strings.HasPrefix(v, "PVE") {
						cur.MKind = "PVE"
					} else if strings.HasPrefix(v, "PBS") {
						cur.MKind = "PBS"
					}
				}
			case strings.HasPrefix(t, "✗ "):
				cur.OK = false
			case strings.HasPrefix(t, "zaktualizowano: "):
				cur.At = at
			}
		}
		flush()
		f.Close()
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At > out[j].At })
	if len(out) > histMax {
		out = out[:histMax]
	}
	return out
}
