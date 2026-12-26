package core

// Mapa zajęcia dysku: du z najniższym priorytetem, jeden skan naraz, bez warstw Dockera
// i dysków sieciowych. Tylko odczyt. Kontenery przez pve1 (pct exec), hosty wprost.

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/blaoyne/baldur/internal/config"
)

type DiskFS struct {
	Dev   string `json:"dev"`
	Mount string `json:"mount"`
	Size  int64  `json:"size"`
	Used  int64  `json:"used"`
	Free  int64  `json:"free"`
}

type DiskFile struct {
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
}

type DiskImage struct {
	Name   string `json:"name"`
	Bytes  int64  `json:"bytes"`
	Unused bool   `json:"unused"`
}

type DiskNode struct {
	N string      `json:"n"`
	P string      `json:"p,omitempty"` // prawdziwy katalog, można wejść
	B int64       `json:"b"`
	K []*DiskNode `json:"k,omitempty"`
	T string      `json:"t,omitempty"` // file | mount | docker
}

type DiskReport struct {
	Target  string      `json:"target"`
	Path    string      `json:"path"`
	Disks   []DiskFS    `json:"disks"`
	Tree    *DiskNode   `json:"tree"`
	Big     []DiskFile  `json:"big"`
	Images  []DiskImage `json:"images"`
	Partial bool        `json:"partial"`
	Secs    int         `json:"secs"`
	At      int64       `json:"at"`
}

type diskBox struct {
	cache   map[string]*DiskReport
	errs    map[string]string
	running string
	started int64
	loaded  bool
	cancel  context.CancelFunc // przerwanie trwającego liczenia
	stopped bool
}

func diskFile() string { return filepath.Join(config.Dir(), "dysk.json") }

func cleanPath(p string) (string, error) {
	if len(p) > 1024 || strings.ContainsAny(p, "\x00\r\n") {
		return "", errors.New("nieprawidłowa ścieżka")
	}
	return path.Clean("/" + p), nil
}

func (a *App) diskLoad() {
	if a.disk.loaded {
		return
	}
	a.disk.loaded = true
	a.disk.cache, a.disk.errs = map[string]*DiskReport{}, map[string]string{}
	if b, err := os.ReadFile(diskFile()); err == nil {
		_ = json.Unmarshal(b, &a.disk.cache)
		if a.disk.cache == nil {
			a.disk.cache = map[string]*DiskReport{}
		}
	}
}

// diskState – co się liczy teraz (do stanu strony; wołane pod a.mu)
func (a *App) diskState() map[string]any {
	return map[string]any{"running": a.disk.running, "started": a.disk.started}
}

// DiskGet – zapamiętany wynik (ten katalog albo najbliższy policzony wyżej) i stan skanu.
func (a *App) DiskGet(target, p string) (map[string]any, error) {
	if _, _, _, err := a.termTarget(target); err != nil {
		return nil, err
	}
	p, err := cleanPath(p)
	if err != nil {
		return nil, err
	}
	pre := target + "|"
	a.mu.Lock()
	defer a.mu.Unlock()
	a.diskLoad()
	rep := a.disk.cache[pre+p]
	for q := p; rep == nil && q != "/"; {
		q = path.Dir(q)
		if c := a.disk.cache[pre+q]; c != nil && c.Tree.has(p) {
			rep = c
		}
	}
	return map[string]any{"report": rep, "running": a.disk.running, "mine": a.disk.running == pre+p, "error": a.disk.errs[pre+p]}, nil
}

func (n *DiskNode) has(p string) bool {
	if n == nil {
		return false
	}
	if n.P == p {
		return true
	}
	for _, k := range n.K {
		if k.P != "" && under(p, k.P) && k.has(p) {
			return true
		}
	}
	return false
}

// DiskScan – liczenie w tle (trwa dłużej niż limit czasu NPM), strona pyta o wynik.
// DiskStop – przerywa trwające liczenie zajętego miejsca
func (a *App) DiskStop() error {
	a.mu.Lock()
	c := a.disk.cancel
	if a.disk.running != "" && c != nil {
		a.disk.stopped = true
	}
	a.mu.Unlock()
	if c != nil {
		c()
	}
	return nil
}

func (a *App) DiskScan(target, p string) error {
	spec, _, title, err := a.termTarget(target)
	if err != nil {
		return err
	}
	if p, err = cleanPath(p); err != nil {
		return err
	}
	key := target + "|" + p
	a.mu.Lock()
	a.diskLoad()
	if a.disk.running != "" {
		run := a.disk.running
		a.mu.Unlock()
		return errors.New("trwa już liczenie (" + strings.Replace(run, "|", " ", 1) + ") – poczekaj na wynik")
	}
	a.disk.running, a.disk.started = key, time.Now().UnixMilli()
	delete(a.disk.errs, key)
	a.mu.Unlock()
	a.changed()
	exec := func(ctx context.Context, cmd string) ([]string, error) {
		if id, ok := strings.CutPrefix(target, "ct:"); ok {
			cmd = "pct exec " + id + " -- sh -c " + quote(cmd)
		}
		var out []string
		code, err := a.run.Run(ctx, spec, cmd, nil, func(l string) {
			if len(out) < 200000 {
				out = append(out, l)
			}
		})
		if err != nil {
			return nil, err
		}
		if code != 0 && len(out) == 0 && strings.HasPrefix(target, "ct:") {
			return nil, errors.New("kontener nie odpowiada (czy jest włączony?)")
		}
		return out, nil
	}
	go func() {
		start := time.Now()
		ctx, cancel := context.WithTimeout(a.ctx, 12*time.Minute)
		a.mu.Lock()
		a.disk.cancel, a.disk.stopped = cancel, false
		a.mu.Unlock()
		rep, err := diskScan(ctx, exec, p)
		cancel()
		a.mu.Lock()
		a.disk.running, a.disk.cancel = "", nil
		if a.disk.stopped {
			// zatrzymane ręcznie: bez komunikatu o błędzie, poprzedni wynik zostaje
			a.disk.stopped = false
			delete(a.disk.errs, key)
		} else if err != nil {
			log.Printf("disk %s %s: %v", title, p, err)
			a.disk.errs[key] = err.Error()
		} else {
			rep.Target, rep.Secs = target, int(time.Since(start).Seconds())
			a.disk.cache[key] = rep
			for len(a.disk.cache) > 40 {
				old := ""
				for k, v := range a.disk.cache {
					if old == "" || v.At < a.disk.cache[old].At {
						old = k
					}
				}
				delete(a.disk.cache, old)
			}
			if b, err := json.Marshal(a.disk.cache); err == nil {
				tmp := diskFile() + ".tmp"
				if os.WriteFile(tmp, b, 0o600) == nil {
					_ = os.Rename(tmp, diskFile())
				}
			}
		}
		a.mu.Unlock()
		a.changed()
	}()
	return nil
}

const (
	diskDepth = 4
	diskNice  = "nice -n 19 $(command -v ionice >/dev/null 2>&1 && echo ionice -c 3 -t) "
)

var reDu = regexp.MustCompile(`^(\d+)\s+(/.*)$`)

func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func diskScan(ctx context.Context, run func(context.Context, string) ([]string, error), p string) (*DiskReport, error) {
	r := &DiskReport{Path: p, At: time.Now().UnixMilli(), Disks: []DiskFS{}, Big: []DiskFile{}, Images: []DiskImage{}}
	l, err := run(ctx, dfCmd)
	if err != nil {
		return nil, err
	}
	r.Disks = parseDf(l)
	// osobne dyski pod p: du -x ich nie widzi, liczymy je oddzielnie i doszczepiamy
	var mounts []string
	for _, m := range r.Disks {
		if m.Mount != p && under(m.Mount, p) {
			mounts = append(mounts, m.Mount)
		}
	}
	sort.Slice(mounts, func(i, j int) bool { return len(mounts[i]) < len(mounts[j]) })

	dockerDir := "/var/lib/docker"
	if l, err := run(ctx, "timeout 15 docker info -f '{{.DockerRootDir}}' 2>/dev/null"); err == nil && len(l) > 0 && strings.HasPrefix(l[0], "/") {
		dockerDir = path.Clean(l[0])
	}
	r.Images = images(ctx, run)

	var ex, prune []string
	for _, x := range []string{dockerDir, "/var/lib/containerd", "/var/lib/lxcfs", "/proc", "/sys"} {
		if under(p, x) { // ktoś wszedł wprost do pomijanego katalogu – liczymy go normalnie
			continue
		}
		ex = append(ex, "--exclude="+quote(x))
		prune = append(prune, "-path "+quote(x))
	}
	du := func(q string, depth, sec int) string {
		return "echo " + quote("##"+q) + "; LC_ALL=C timeout " + strconv.Itoa(sec) + " " + diskNice + "du -x -B1 --max-depth=" + strconv.Itoa(depth) + " " + strings.Join(ex, " ") + " -- " + quote(q) + " 2>/dev/null; [ $? = 124 ] && echo '##!'; "
	}
	cmd := du(p, diskDepth, 300)
	for _, m := range mounts {
		cmd += du(m, max(1, diskDepth-strings.Count(strings.TrimPrefix(m, strings.TrimSuffix(p, "/")), "/")), 120)
	}
	if l, err = run(ctx, cmd+"true"); err != nil {
		return nil, err
	}
	tr := newTree(p)
	cur, old := "", int64(0)
	finish := func() {
		if cur != "" && cur != p {
			tr.addUp(cur, tr.m[cur].B-old)
		}
	}
	for _, x := range l {
		if x == "##!" {
			r.Partial = true
			continue
		}
		if q, ok := strings.CutPrefix(x, "##"); ok {
			finish()
			if cur = q; cur != p {
				n := tr.ensure(cur)
				n.T, old = "mount", n.B
			}
			continue
		}
		if m := reDu.FindStringSubmatch(x); m != nil && under(m[2], p) {
			tr.ensure(path.Clean(m[2])).B, _ = strconv.ParseInt(m[1], 10, 64)
		}
	}
	finish()
	if len(tr.root.K) == 0 && tr.root.B == 0 {
		return nil, errors.New("nie ma takiego katalogu, jest pusty albo brak uprawnień")
	}
	// Docker: jego katalogu nie liczymy, pokazujemy sumę obrazów z metadanych
	var sum int64
	for _, i := range r.Images {
		sum += i.Bytes
	}
	if sum > 0 && under(dockerDir, p) && dockerDir != p {
		n := tr.ensure(dockerDir)
		tr.addUp(dockerDir, sum-n.B)
		n.B, n.T, n.K = sum, "docker", nil
		for _, i := range r.Images {
			n.K = append(n.K, &DiskNode{N: i.Name, B: i.Bytes, T: "docker"})
		}
	}
	starts := quote(p)
	for _, m := range mounts {
		starts += " " + quote(m)
	}
	pr := ""
	if len(prune) > 0 {
		pr = "\\( " + strings.Join(prune, " -o ") + " \\) -prune -o "
	}
	l, err = run(ctx, "timeout 180 "+diskNice+"find "+starts+" -xdev "+pr+"-type f -size +50M -printf '%b\\t%p\\n' 2>/dev/null | sort -rn | head -200")
	if err != nil {
		return nil, err
	}
	for _, x := range l {
		b, q, ok := strings.Cut(x, "\t")
		n, err := strconv.ParseInt(b, 10, 64)
		if !ok || err != nil {
			continue
		}
		n *= 512 // miejsce naprawdę zajęte, tak jak liczy du
		if n == 0 {
			continue
		}
		r.Big = append(r.Big, DiskFile{q, n})
		if par := tr.deepest(path.Dir(q)); par != nil && par.T != "docker" {
			par.K = append(par.K, &DiskNode{N: strings.TrimPrefix(q, strings.TrimSuffix(par.P, "/")+"/"), B: n, T: "file"})
		}
	}
	tr.root.trim(max(tr.root.B/1000, 1<<20))
	r.Tree = tr.root
	return r, nil
}

func (n *DiskNode) trim(min int64) {
	var k []*DiskNode
	var s int64
	for _, x := range n.K {
		s += x.B
		if x.B >= min {
			x.trim(min)
			k = append(k, x)
		}
	}
	n.B = max(n.B, s)
	sort.Slice(k, func(i, j int) bool { return k[i].B > k[j].B })
	n.K = k
}

type diskTree struct {
	root *DiskNode
	m    map[string]*DiskNode
}

func newTree(p string) *diskTree {
	n := &DiskNode{N: p, P: p}
	return &diskTree{n, map[string]*DiskNode{p: n}}
}

func (t *diskTree) ensure(q string) *DiskNode {
	if n := t.m[q]; n != nil {
		return n
	}
	par := t.ensure(path.Dir(q))
	n := &DiskNode{N: path.Base(q), P: q}
	par.K = append(par.K, n)
	t.m[q] = n
	return n
}

func (t *diskTree) addUp(q string, d int64) {
	for q != t.root.P && q != "/" {
		q = path.Dir(q)
		if n := t.m[q]; n != nil {
			n.B += d
		}
	}
}

func (t *diskTree) deepest(q string) *DiskNode {
	for {
		if n := t.m[q]; n != nil || q == "/" || q == "." {
			return n
		}
		q = path.Dir(q)
	}
}

func under(q, p string) bool {
	return q == p || strings.HasPrefix(q, strings.TrimSuffix(p, "/")+"/")
}

const dfCmd = "LC_ALL=C df -B1 -x tmpfs -x devtmpfs -x overlay -x squashfs -x efivarfs -x nfs -x nfs4 -x cifs -x fuse.sshfs --output=source,size,used,avail,target 2>/dev/null | tail -n +2"

// DiskDf – ile jest zajęte teraz (samo df, bez liczenia katalogów)
func (a *App) DiskDf(target string) ([]DiskFS, error) {
	spec, _, _, err := a.termTarget(target)
	if err != nil {
		return nil, err
	}
	cmd := dfCmd
	if id, ok := strings.CutPrefix(target, "ct:"); ok {
		cmd = "pct exec " + id + " -- sh -c " + quote(cmd) + " </dev/null"
	}
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	var out []string
	if _, err := a.run.Run(ctx, spec, cmd, nil, func(l string) {
		if len(out) < 500 {
			out = append(out, l)
		}
	}); err != nil {
		return nil, err
	}
	l := parseDf(out)
	if len(l) == 0 {
		return nil, errors.New("maszyna nie podała zajętości dysków")
	}
	return l, nil
}

func parseDf(lines []string) []DiskFS {
	out, seen := []DiskFS{}, map[string]bool{}
	for _, l := range lines {
		f := strings.Fields(l)
		if len(f) < 5 {
			continue
		}
		m := strings.Join(f[4:], " ")
		skip := seen[m] || !strings.HasPrefix(m, "/")
		for _, x := range []string{"/boot", "/dev", "/run", "/proc", "/sys", "/snap", "/var/lib/docker", "/var/lib/lxcfs", "/etc/pve"} {
			skip = skip || under(m, x)
		}
		d := DiskFS{Dev: f[0], Mount: m}
		d.Size, _ = strconv.ParseInt(f[1], 10, 64)
		d.Used, _ = strconv.ParseInt(f[2], 10, 64)
		d.Free, _ = strconv.ParseInt(f[3], 10, 64)
		for _, o := range out { // ten sam dysk podpięty drugi raz (bind) liczyłby się podwójnie
			skip = skip || o.Dev == d.Dev && o.Size == d.Size
		}
		if skip || d.Size < 64<<20 {
			continue
		}
		seen[m] = true
		out = append(out, d)
	}
	return out
}

var reSize = regexp.MustCompile(`^([\d.]+)\s*([kKMGT]?B)`)

// images – rozmiary z metadanych; bez `docker system df`, który potrafi długo zająć demona
func images(ctx context.Context, run func(context.Context, string) ([]string, error)) []DiskImage {
	out, used := []DiskImage{}, map[string]bool{}
	l, err := run(ctx, "timeout 15 docker ps -a --format '{{.Image}}' 2>/dev/null")
	if err != nil || len(l) == 0 {
		return out
	}
	for _, x := range l {
		used[strings.TrimSpace(x)] = true
	}
	l, err = run(ctx, "timeout 15 docker image ls --format '{{json .}}' 2>/dev/null")
	if err != nil {
		return out
	}
	for _, x := range l {
		var im struct{ Repository, Tag, Size, ID string }
		if json.Unmarshal([]byte(x), &im) != nil {
			continue
		}
		m := reSize.FindStringSubmatch(im.Size)
		if m == nil {
			continue
		}
		f, _ := strconv.ParseFloat(m[1], 64)
		n := im.Repository + ":" + im.Tag
		if im.Repository == "<none>" {
			n = im.ID
		}
		u := used[n] || used[im.ID] || im.Tag == "latest" && used[im.Repository]
		out = append(out, DiskImage{n, int64(f * map[string]float64{"B": 1, "kB": 1e3, "KB": 1e3, "MB": 1e6, "GB": 1e9, "TB": 1e12}[m[2]]), !u})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Bytes > out[j].Bytes })
	return out
}
