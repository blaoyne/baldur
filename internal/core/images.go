package core

// Nowsze obrazy Dockera: na maszynach z Dockerem Baldur czyta, z jakich obrazów działają kontenery, i pyta rejestr, jaki skrót
// ma teraz ten sam znacznik. Inny skrót = jest nowszy obraz. Pobiera go i podmienia dopiero dockup.go, na polecenie albo w oknie serwisowym.

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/blaoyne/baldur/internal/config"
	"github.com/blaoyne/baldur/internal/registry"
)

// DockImg – jeden działający kontener Dockera
type DockImg struct {
	Name   string `json:"name"`
	Image  string `json:"image"`
	Dir    string `json:"dir,omitempty"` // katalog compose
	State  string `json:"state"`         // new | ok | local | pin | err
	Digest string `json:"digest,omitempty"`
	Err    string `json:"err,omitempty"`
	Proj   string `json:"proj,omitempty"` // projekt i usługa compose
	Svc    string `json:"svc,omitempty"`
	Files  string `json:"files,omitempty"`
	Env    string `json:"env,omitempty"`
	Up     bool   `json:"up,omitempty"`   // Baldur umie go zaktualizować
	Keep   bool   `json:"keep,omitempty"` // baza danych, Immich albo Valhalla: domyślnie niezaznaczony
}

type imgBox struct {
	By     map[string][]DockImg `json:"by"` // klucz maszyny → kontenery
	At     int64                `json:"at"`
	Sent   []string             `json:"sent,omitempty"` // skróty, o których już było powiadomienie
	loaded bool
}

func imgFile() string { return filepath.Join(config.Dir(), "obrazy.json") }

func (b *imgBox) load() {
	if b.loaded {
		return
	}
	if d, err := os.ReadFile(imgFile()); err == nil {
		_ = json.Unmarshal(d, b)
	}
	if b.By == nil {
		b.By = map[string][]DockImg{}
	}
	b.loaded = true
}

func (b *imgBox) save() {
	d, err := json.Marshal(b)
	if err != nil {
		return
	}
	_ = os.MkdirAll(config.Dir(), 0o755)
	tmp := imgFile() + ".tmp"
	if os.WriteFile(tmp, d, 0o600) == nil {
		_ = os.Rename(tmp, imgFile())
	}
}

func (a *App) imgStateLocked() map[string]any {
	a.img.load()
	if a.cfg.ImgCheck == "0" {
		return map[string]any{"by": map[string]any{}, "at": 0}
	}
	return map[string]any{"by": a.img.By, "at": a.img.At}
}

// RegDigest – pytanie do rejestru; podmieniane w testach i w pokazie
var RegDigest = registry.New().Digest

// imgList – kontenery i skróty ich obrazów. Każda linia zaczyna się od „C|” albo „I|”.
const imgList = `command -v docker >/dev/null 2>&1 || exit 0
ids=$(timeout 15 docker ps -q 2>/dev/null | head -100)
[ -n "$ids" ] || exit 0
timeout 20 docker inspect --format 'C|{{.Name}}|{{.Config.Image}}|{{.Image}}|{{index .Config.Labels "com.docker.compose.project.working_dir"}}|{{index .Config.Labels "com.docker.compose.project"}}|{{index .Config.Labels "com.docker.compose.service"}}|{{index .Config.Labels "com.docker.compose.project.config_files"}}|{{index .Config.Labels "com.docker.compose.project.environment_file"}}' $ids 2>/dev/null
timeout 20 docker inspect --format '{{index .Config.Labels "com.docker.compose.project.config_files"}}' $ids 2>/dev/null | tr ',' '\n' | sort -u | while read -r f; do [ -n "$f" ] && [ -f "$f" ] && echo "F|$f"; done
timeout 20 docker image inspect --format 'I|{{.Id}}|{{range .RepoDigests}}{{.}} {{end}}' $(timeout 20 docker inspect --format '{{.Image}}' $ids 2>/dev/null | sort -u) 2>/dev/null
exit 0`

// parseImages – wynik imgList; have: skróty, które ma lokalny obraz każdego kontenera
func parseImages(lines []string) (list []DockImg, have [][]string) {
	dig := map[string][]string{}
	var ids []string
	files := map[string]bool{}
	for _, l := range lines {
		f := strings.Split(strings.TrimRight(l, "\r"), "|")
		switch {
		case f[0] == "C" && len(f) >= 5:
			x := DockImg{Name: strings.TrimPrefix(f[1], "/"), Image: f[2], Dir: f[4], Keep: reKeep.MatchString(f[2])}
			if len(f) >= 9 {
				x.Proj, x.Svc, x.Files, x.Env = f[5], f[6], f[7], f[8]
			}
			list = append(list, x)
			ids = append(ids, f[3])
		case f[0] == "F" && len(f) == 2:
			files[f[1]] = true
		case f[0] == "I" && len(f) >= 3:
			for _, d := range strings.Fields(f[2]) {
				if _, s, ok := strings.Cut(d, "@"); ok {
					dig[f[1]] = append(dig[f[1]], s)
				}
			}
		}
	}
	for i := range list {
		x := &list[i]
		x.Up = x.Proj != "" && x.Svc != "" && x.Dir != "" && x.Files != ""
		for _, f := range strings.Split(x.Files, ",") {
			x.Up = x.Up && files[f]
		}
	}
	for _, id := range ids {
		have = append(have, dig[id])
	}
	return list, have
}

// checkImages – po każdym sprawdzeniu aktualizacji; razem najwyżej dwie minuty
func (a *App) checkImages() {
	a.mu.Lock()
	if a.cfg.ImgCheck == "0" {
		a.mu.Unlock()
		return
	}
	pve := a.cfg.Pve
	type todo struct{ key, host, id string }
	var ms []todo
	for _, m := range a.last {
		if m.Failed || m.Skipped != "" {
			continue
		}
		switch m.Kind {
		case "CT":
			ms = append(ms, todo{m.Key, pve, m.ID})
		case "HOST":
			ms = append(ms, todo{m.Key, m.Target, ""})
		}
	}
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(a.ctx, 2*time.Minute)
	defer cancel()
	var (
		mu  sync.Mutex
		wg  sync.WaitGroup
		sem = make(chan struct{}, 4)
		by  = map[string][]DockImg{}
		loc = map[string][][]string{}
	)
	for _, m := range ms {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			cmd := "sh -c " + quote(imgList)
			if m.id != "" {
				cmd = "timeout 60 pct exec " + m.id + " -- " + cmd + " </dev/null"
			}
			var out []string
			if _, err := a.run.Run(ctx, m.host, cmd, nil, func(l string) {
				if len(out) < 1000 {
					out = append(out, l)
				}
			}); err != nil {
				return
			}
			if l, h := parseImages(out); len(l) > 0 {
				mu.Lock()
				by[m.key], loc[m.key] = l, h
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	// każdy znacznik raz, choćby używało go wiele kontenerów
	type answer struct {
		digest string
		err    error
	}
	ans := map[string]*answer{}
	for k, l := range by {
		for i, x := range l {
			if len(loc[k][i]) > 0 && ans[x.Image] == nil {
				ans[x.Image] = &answer{}
			}
		}
	}
	for ref, r := range ans {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			p, err := registry.Parse(ref)
			if err == nil {
				r.digest, err = RegDigest(ctx, p)
			}
			r.err = err
		}()
	}
	wg.Wait()
	bad := 0
	for k, l := range by {
		for i := range l {
			x := &l[i]
			r := ans[x.Image]
			switch {
			case strings.HasPrefix(x.Image, "sha256:") || r == nil || errors.Is(r.err, registry.ErrLocal):
				x.State = "local"
			case errors.Is(r.err, registry.ErrPinned):
				x.State = "pin"
			case r.err != nil:
				x.State, x.Err = "err", r.err.Error()
				bad++
			case slices.Contains(loc[k][i], r.digest):
				x.State = "ok"
			default:
				x.State, x.Digest = "new", r.digest
			}
		}
		sort.SliceStable(l, func(i, j int) bool { return l[i].State == "new" && l[j].State != "new" })
	}
	if bad > 0 {
		log.Printf("docker images: %d not checked", bad)
	}
	a.mu.Lock()
	a.img.load()
	a.img.By, a.img.At = by, time.Now().Unix()
	a.img.save()
	a.mu.Unlock()
}

// ImageNotice – wiersze do powiadomienia; fresh: jest coś, o czym jeszcze nie było mowy
func (a *App) ImageNotice() (lines []string, fresh bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cfg.ImgCheck == "0" {
		return nil, false
	}
	a.img.load()
	var now []string
	for _, m := range a.last {
		var names []string
		for _, x := range a.img.By[m.Key] {
			if x.State != "new" {
				continue
			}
			if !slices.Contains(names, x.Name) {
				names = append(names, x.Name)
			}
			id := m.Key + " " + x.Digest
			if !slices.Contains(a.img.Sent, id) {
				fresh = true
			}
			now = append(now, id)
		}
		if len(names) > 0 {
			lines = append(lines, "nowsze obrazy na "+m.Name+": "+strings.Join(names, ", "))
		}
	}
	a.img.Sent = now
	a.img.save()
	return lines, fresh
}
