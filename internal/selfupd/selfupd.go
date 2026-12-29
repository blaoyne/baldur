// Package selfupd – aktualizacja Baldura na serwerze przez upuszczenie paczki baldur-server-*.tar.gz.
//
// Program musi leżeć w katalogu, do którego usługa może pisać (install.sh od 3.1: /var/lib/baldur/bin).
// Podmiana: baldur → baldur.prev, baldur.new → baldur, znacznik update-pending, wyjście (systemd wznawia).
// guard.sh (ExecStartPre) liczy starty ze znacznikiem; po 3 nieudanych wraca do baldur.prev.
// Nowa wersja po 30 s pracy usuwa znacznik – aktualizacja przyjęta.
package selfupd

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	maxBinary   = 120 << 20
	pendingName = "update-pending"
	rolledName  = "update-rolledback"
)

// Info – wynik sprawdzenia paczki (pokazywany przed podmianą).
type Info struct {
	Name      string   `json:"name"`
	Size      int64    `json:"size"`
	Version   string   `json:"version"`
	Current   string   `json:"current"`
	Newer     bool     `json:"newer"`
	Checks    []string `json:"checks"`
	Changes   []Change `json:"changes"`   // co nowego: wersje nowsze od obecnej (CHANGELOG.md w paczce)
	ChangesPL []Change `json:"changesPl"` // to samo po polsku (ZMIANY.md – tę nazwę czytają też wersje 3.x)
}

// Change – jedna wersja z dziennika zmian
type Change struct {
	Version string   `json:"version"`
	Date    string   `json:"date"`
	Items   []string `json:"items"`
}

// ParseChanges – „## 3.1.3 · 23.12.2026” i „- punkt”; tylko wersje nowsze od current (i nie nowsze niż upTo)
func ParseChanges(md, current, upTo string) []Change {
	var out []Change
	var cur *Change
	for _, l := range strings.Split(strings.ReplaceAll(md, "\r", ""), "\n") {
		if h, ok := strings.CutPrefix(l, "## "); ok {
			cur = nil
			v, date, _ := strings.Cut(h, "·")
			v = strings.TrimSpace(v)
			if Compare(v, current) > 0 && (upTo == "" || Compare(v, upTo) <= 0) {
				out = append(out, Change{Version: v, Date: strings.TrimSpace(date), Items: []string{}})
				cur = &out[len(out)-1]
			}
			continue
		}
		if cur != nil && strings.HasPrefix(l, "### ") { // grupa: strona robi z tego nagłówek
			cur.Items = append(cur.Items, strings.TrimSpace(l))
		}
		if it, ok := strings.CutPrefix(strings.TrimSpace(l), "- "); ok && cur != nil {
			cur.Items = append(cur.Items, strings.TrimSpace(it))
		}
	}
	return out
}

// exe – ścieżka działającego programu (bez dowiązań), podmieniana w testach
var exe = func() (string, error) {
	p, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(p)
}

// Can – czy ta instalacja pozwala się aktualizować; jeśli nie – dlaczego.
func Can() (bool, string) {
	p, err := exe()
	if err != nil {
		return false, err.Error()
	}
	dir := filepath.Dir(p)
	f, err := os.CreateTemp(dir, ".baldur-test-*")
	if err != nil {
		return false, "program leży w " + dir + ", gdzie usługa nie może pisać – zainstaluj raz ręcznie install.sh z wersji 3.1 (przeniesie go do /var/lib/baldur/bin)"
	}
	f.Close()
	os.Remove(f.Name())
	return true, ""
}

// Stage – czyta paczkę, wyjmuje program do baldur.new i sprawdza, czy się uruchamia.
func Stage(r io.Reader, name, current string) (*Info, error) {
	if ok, why := Can(); !ok {
		return nil, errors.New(why)
	}
	p, _ := exe()
	dir := filepath.Dir(p)
	newPath := filepath.Join(dir, "baldur.new")
	os.Remove(newPath)

	cr := &countReader{r: r}
	gz, err := gzip.NewReader(cr)
	if err != nil {
		return nil, errors.New("to nie jest paczka .tar.gz")
	}
	tr := tar.NewReader(gz)
	found := false
	zmiany, changelog := "", ""
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("uszkodzona paczka: %v", err)
		}
		if n := filepath.Base(h.Name); h.Typeflag == tar.TypeReg && (n == "ZMIANY.md" || n == "CHANGELOG.md") && h.Size < 1<<20 {
			b, _ := io.ReadAll(io.LimitReader(tr, 1<<20))
			if n == "ZMIANY.md" {
				zmiany = string(b)
			} else {
				changelog = string(b)
			}
			continue
		}
		if h.Typeflag != tar.TypeReg || filepath.Base(h.Name) != "baldur" || found {
			continue
		}
		if h.Size > maxBinary {
			return nil, errors.New("program w paczce jest podejrzanie duży")
		}
		f, err := os.OpenFile(newPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			return nil, err
		}
		_, err = io.Copy(f, io.LimitReader(tr, maxBinary))
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(newPath)
			return nil, err
		}
		found = true
	}
	if !found {
		return nil, errors.New("w paczce nie ma programu baldur – to na pewno baldur-server-…-linux-amd64.tar.gz?")
	}
	io.Copy(io.Discard, cr) // reszta (licznik rozmiaru)
	info := &Info{Name: name, Size: cr.n, Current: current}
	info.Checks = append(info.Checks, fmt.Sprintf("paczka %s · %.1f MB", name, float64(cr.n)/1e6))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, newPath, "wersja").Output()
	if err != nil {
		os.Remove(newPath)
		return nil, errors.New("program z paczki się nie uruchamia (inny system albo procesor?)")
	}
	f := strings.Fields(string(out))
	if len(f) < 2 || f[0] != "Baldur" {
		os.Remove(newPath)
		return nil, errors.New("program z paczki to nie Baldur")
	}
	info.Version = f[1]
	info.Checks = append(info.Checks, "program dla tego serwera, uruchamia się (baldur wersja → "+info.Version+")")
	info.Newer = Compare(info.Version, current) > 0
	switch {
	case info.Newer:
		info.Checks = append(info.Checks, "nowsza niż obecna ("+current+")")
	case info.Version == current:
		info.Checks = append(info.Checks, "ta sama wersja co obecna – podmiana niczego nie zmieni")
	default:
		info.Checks = append(info.Checks, "STARSZA niż obecna ("+current+")")
	}
	if zmiany == "" && changelog == "" {
		// paczka bez ZMIANY.md – nowy program zna swój dziennik (od 3.1.4)
		ctx2, cancel2 := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel2()
		if b, err := exec.CommandContext(ctx2, newPath, "zmiany").Output(); err == nil {
			zmiany = string(b)
		}
	}
	if changelog == "" { // starsza paczka ma jeden dziennik
		changelog = zmiany
	}
	info.Changes = ParseChanges(changelog, current, info.Version)
	info.ChangesPL = ParseChanges(zmiany, current, info.Version)
	if info.Changes == nil {
		info.Changes = []Change{}
	}
	return info, nil
}

// Apply – podmienia program; po powrocie trzeba zakończyć proces (systemd uruchomi nowy).
func Apply() error {
	p, err := exe()
	if err != nil {
		return err
	}
	dir := filepath.Dir(p)
	newPath := filepath.Join(dir, "baldur.new")
	if _, err := os.Stat(newPath); err != nil {
		return errors.New("najpierw upuść paczkę")
	}
	prev := filepath.Join(dir, "baldur.prev")
	os.Remove(prev)
	if err := os.Link(p, prev); err != nil {
		if err := copyFile(p, prev); err != nil {
			return fmt.Errorf("kopia zapasowa: %v", err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, pendingName), []byte("0\n"), 0o644); err != nil {
		return err
	}
	if err := os.Rename(newPath, p); err != nil {
		os.Remove(filepath.Join(dir, pendingName))
		return err
	}
	os.Remove(filepath.Join(dir, rolledName))
	return nil
}

// Discard – porzuca wgraną paczkę.
func Discard() {
	if p, err := exe(); err == nil {
		os.Remove(filepath.Join(filepath.Dir(p), "baldur.new"))
	}
}

// Startup – po starcie: komunikat o wycofaniu (jeśli guard.sh wrócił do starej wersji),
// a gdy czeka nowa wersja – po 30 s pracy uznaje ją za udaną.
func Startup(after time.Duration) (note string) {
	p, err := exe()
	if err != nil {
		return ""
	}
	dir := filepath.Dir(p)
	if b, err := os.ReadFile(filepath.Join(dir, rolledName)); err == nil {
		note = "Nowa wersja nie wstała – Baldur wrócił do poprzedniej. " + strings.TrimSpace(string(b))
		os.Remove(filepath.Join(dir, rolledName))
	}
	pend := filepath.Join(dir, pendingName)
	if _, err := os.Stat(pend); err == nil {
		go func() {
			time.Sleep(after)
			os.Remove(pend)
		}()
	}
	return strings.TrimSpace(note)
}

// Compare – porównanie wersji "3.1.0" (liczbowo, po kropkach).
func Compare(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(strings.TrimFunc(pa[i], func(r rune) bool { return r < '0' || r > '9' }))
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(strings.TrimFunc(pb[i], func(r rune) bool { return r < '0' || r > '9' }))
		}
		if x != y {
			if x > y {
				return 1
			}
			return -1
		}
	}
	return 0
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

type countReader struct {
	r io.Reader
	n int64
}

func (c *countReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}
