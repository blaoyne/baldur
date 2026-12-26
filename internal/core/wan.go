package core

// Historia opóźnienia łącza: co minutę ping z hosta PVE do Internetu (ten sam, który pokazuje LCD na nabrzeżu),
// trzymana tydzień w pliku lacze.json. Gdy nie odpowiada sam host, próbki nie ma – to nie jest awaria łącza.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/blaoyne/baldur/internal/config"
)

const (
	wanKeep = 7 * 24 * time.Hour
	wanStep = 60 // s
	wanSave = 10 // co ile próbek zapis na dysk
)

type wanBox struct {
	pts    [][2]float64 // czas, ms (-1 = Internet nie odpowiedział)
	loaded bool
	dirty  int
}

func wanFile() string { return filepath.Join(config.Dir(), "lacze.json") }

func (w *wanBox) load() {
	if w.loaded {
		return
	}
	w.loaded = true
	if b, err := os.ReadFile(wanFile()); err == nil {
		_ = json.Unmarshal(b, &w.pts)
	}
}

func (w *wanBox) save() {
	if w.dirty == 0 {
		return
	}
	if b, err := json.Marshal(w.pts); err == nil {
		tmp := wanFile() + ".tmp"
		if os.WriteFile(tmp, b, 0o600) == nil && os.Rename(tmp, wanFile()) == nil {
			w.dirty = 0
		}
	}
}

func (w *wanBox) add(at int64, ms float64) {
	w.load()
	if n := len(w.pts); n > 0 && int64(w.pts[n-1][0]) >= at { // cofnięty zegar
		return
	}
	w.pts = append(w.pts, [2]float64{float64(at), float64(int64(ms*10+0.5)) / 10})
	if ms < 0 {
		w.pts[len(w.pts)-1][1] = -1
	}
	cut, i := float64(at)-wanKeep.Seconds(), 0
	for i < len(w.pts) && w.pts[i][0] < cut {
		i++
	}
	if i > 0 {
		w.pts = append([][2]float64(nil), w.pts[i:]...)
	}
	if w.dirty++; w.dirty >= wanSave {
		w.save()
	}
}

// WanSample – jeden pomiar do historii
func (a *App) WanSample() {
	pve := a.Config().Pve
	if pve == "" {
		return
	}
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	_, _, rtt, ok := a.nodeNet(ctx, pve, true)
	if !ok || rtt == nil {
		return
	}
	a.mu.Lock()
	a.wan.add(time.Now().Unix(), *rtt)
	a.mu.Unlock()
}

// WanSeed – gotowa historia (tryb pokazowy)
func (a *App) WanSeed(pts [][2]float64) {
	a.mu.Lock()
	a.wan.loaded, a.wan.pts = true, pts
	a.mu.Unlock()
}

type WanOut struct {
	From int64 `json:"from"`
	To   int64 `json:"to"`
}

type WanHist struct {
	Avg  [][2]*float64 `json:"avg"` // czas, ms; ms puste = przerwa na wykresie
	Max  [][2]*float64 `json:"max,omitempty"`
	Out  []WanOut      `json:"out"` // kiedy Internet nie odpowiadał
	Now  *float64      `json:"now,omitempty"`
	Mean *float64      `json:"mean,omitempty"`
	Peak *float64      `json:"peak,omitempty"`
}

// WanGet – historia za godzinę (każda próbka), dobę (po 5 min) albo tydzień (po 30 min)
func (a *App) WanGet(rng string) (*WanHist, error) {
	r, ok := map[string][2]int64{"hour": {3600, 0}, "day": {86400, 300}, "week": {7 * 86400, 1800}}[rng]
	if !ok {
		return nil, errors.New("nieznany zakres")
	}
	a.mu.Lock()
	a.wan.load()
	pts := append([][2]float64(nil), a.wan.pts...)
	a.mu.Unlock()
	return wanHist(pts, time.Now().Unix(), r[0], r[1]), nil
}

func wanHist(pts [][2]float64, now, span, bucket int64) *WanHist {
	h := &WanHist{Avg: [][2]*float64{}, Out: []WanOut{}}
	for len(pts) > 0 && int64(pts[0][0]) < now-span {
		pts = pts[1:]
	}
	if len(pts) == 0 {
		return h
	}
	p := func(v float64) *float64 { return &v }
	var sum, peak float64
	n := 0
	last := int64(0)
	down := false
	for _, x := range pts {
		t := int64(x[0])
		if x[1] < 0 {
			if down && t-last <= 3*wanStep {
				h.Out[len(h.Out)-1].To = t + wanStep
			} else {
				h.Out = append(h.Out, WanOut{From: t, To: t + wanStep})
			}
			down = true
		} else {
			if down && t-last <= 3*wanStep {
				h.Out[len(h.Out)-1].To = t
			}
			down = false
			sum, n, peak = sum+x[1], n+1, max(peak, x[1])
		}
		last = t
	}
	if n > 0 {
		h.Mean, h.Peak = p(sum/float64(n)), p(peak)
	}
	if e := pts[len(pts)-1]; now-int64(e[0]) <= 3*wanStep {
		h.Now = p(e[1])
	}
	if bucket == 0 {
		for i, x := range pts {
			if i > 0 && x[0]-pts[i-1][0] > 3*wanStep {
				h.Avg = append(h.Avg, [2]*float64{p(pts[i-1][0] + wanStep), nil})
			}
			if x[1] < 0 {
				h.Avg = append(h.Avg, [2]*float64{p(x[0]), nil})
			} else {
				h.Avg = append(h.Avg, [2]*float64{p(x[0]), p(x[1])})
			}
		}
		return h
	}
	i := 0
	for b := int64(pts[0][0]) / bucket * bucket; b <= now; b += bucket {
		var s, m float64
		c := 0
		for ; i < len(pts) && int64(pts[i][0]) < b+bucket; i++ {
			if v := pts[i][1]; v >= 0 {
				s, c, m = s+v, c+1, max(m, v)
			}
		}
		t := p(float64(min(b+bucket/2, now)))
		if c == 0 {
			h.Avg, h.Max = append(h.Avg, [2]*float64{t, nil}), append(h.Max, [2]*float64{t, nil})
			continue
		}
		h.Avg, h.Max = append(h.Avg, [2]*float64{t, p(s / float64(c))}), append(h.Max, [2]*float64{t, p(m)})
	}
	return h
}
