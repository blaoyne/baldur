// Package applog – logi zadań w %APPDATA%\Baldur\logi (zostaje 30 ostatnich).
package applog

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type Log struct {
	dir string
	mu  sync.Mutex
	f   *os.File
}

type File struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	Mod  int64  `json:"mod"`
}

func New(dir string) *Log { return &Log{dir: dir} }

// Start – nowy plik na zadanie; zwraca jego ścieżkę.
func (l *Log) Start(kind string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f != nil {
		l.f.Close()
		l.f = nil
	}
	if err := os.MkdirAll(l.dir, 0o755); err != nil {
		return ""
	}
	p := filepath.Join(l.dir, "baldur-"+time.Now().Format("20060102-150405")+"-"+kind+".log")
	f, err := os.Create(p)
	if err != nil {
		return ""
	}
	l.f = f
	fmt.Fprintf(f, "Baldur – %s – %s\r\n", kind, time.Now().Format("2006-01-02 15:04:05"))
	l.prune()
	return p
}

func (l *Log) prune() {
	fs := l.list()
	for i := 30; i < len(fs); i++ {
		_ = os.Remove(filepath.Join(l.dir, fs[i].Name))
	}
}

func (l *Log) Line(s string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f != nil {
		_, _ = l.f.WriteString(time.Now().Format("15:04:05") + "  " + s + "\r\n")
	}
}

func (l *Log) Printf(format string, a ...any) { l.Line(fmt.Sprintf(format, a...)) }

// Block – gotowe linie (już z godziną) zapisane razem; równoległe maszyny nie mieszają się w logu.
func (l *Log) Block(lines []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return
	}
	var b strings.Builder
	for _, s := range lines {
		b.WriteString(s)
		b.WriteString("\r\n")
	}
	_, _ = l.f.WriteString(b.String())
}

// Stamp – linia z bieżącą godziną (do Block).
func Stamp(s string) string { return time.Now().Format("15:04:05") + "  " + s }

func (l *Log) End() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f != nil {
		l.f.Close()
		l.f = nil
	}
}

func (l *Log) Close() { l.End() }

func (l *Log) list() []File {
	es, _ := os.ReadDir(l.dir)
	var out []File
	for _, e := range es {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "baldur-") || !strings.HasSuffix(e.Name(), ".log") {
			continue
		}
		if fi, err := e.Info(); err == nil {
			out = append(out, File{Name: e.Name(), Size: fi.Size(), Mod: fi.ModTime().Unix()})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Mod > out[j].Mod || out[i].Mod == out[j].Mod && out[i].Name > out[j].Name
	})
	return out
}

func (l *Log) List() []File {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.list()
}

// Read – treść logu (tylko pliki z katalogu logów, ostatnie 400 KB).
func (l *Log) Read(name string) (string, error) {
	if name != filepath.Base(name) || !strings.HasPrefix(name, "baldur-") {
		return "", fmt.Errorf("zła nazwa logu")
	}
	b, err := os.ReadFile(filepath.Join(l.dir, name))
	if err != nil {
		return "", err
	}
	if len(b) > 400*1024 {
		b = b[len(b)-400*1024:]
	}
	return string(b), nil
}

// Dir – katalog logów
func (l *Log) Dir() string { return l.dir }
