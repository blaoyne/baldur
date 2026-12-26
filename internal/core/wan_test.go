package core

import (
	"testing"
	"time"

	"github.com/blaoyne/baldur/internal/config"
)

func TestWanHist(t *testing.T) {
	now := int64(1_800_000_000)
	var pts [][2]float64
	for m := int64(180); m >= 0; m-- { // trzy godziny co minutę; 30–26 min temu bez Internetu, 100–90 min temu bez próbek
		v := 12.0
		if m == 45 {
			v = 90
		}
		if m <= 30 && m > 25 {
			v = -1
		}
		if m <= 100 && m > 90 {
			continue
		}
		pts = append(pts, [2]float64{float64(now - m*60), v})
	}
	h := wanHist(pts, now, 3600, 0)
	if len(h.Avg) != 61 || len(h.Out) != 1 || h.Out[0].To-h.Out[0].From != 300 || *h.Peak != 90 || *h.Now != 12 {
		t.Fatalf("%d %+v", len(h.Avg), h.Out)
	}
	d := wanHist(pts, now, 86400, 300)
	empty := 0
	for _, x := range d.Avg {
		if x[1] == nil {
			empty++
		}
	}
	if len(d.Avg) != len(d.Max) || len(d.Avg) < 36 || empty < 1 || len(d.Out) != 1 { // dziura po stronie hosta to nie awaria łącza
		t.Fatalf("%d puste %d %+v", len(d.Avg), empty, d.Out)
	}
	if e := wanHist(nil, now, 3600, 0); e.Now != nil || e.Mean != nil || e.Avg == nil {
		t.Fatalf("%+v", e)
	}
}

func TestWanSample(t *testing.T) {
	t.Setenv("BALDUR_HOME", t.TempDir())
	cfg := config.Defaults()
	cfg.Pve = "root@pve1"
	run := &scriptRunner{lines: []string{"@net eth0 1 2", "@rtt 13.44"}}
	a := New(cfg, false, run, func() {})
	a.WanSample()
	run.lines = nil // host nie odpowiedział: bez próbki
	a.WanSample()
	if h, err := a.WanGet("hour"); err != nil || len(h.Avg) != 1 || *h.Now != 13.4 {
		t.Fatalf("%+v %v", h, err)
	}
	if _, err := a.WanGet("rok"); err == nil {
		t.Fatal("nieznany zakres")
	}
	a.Close()
	b := New(cfg, false, run, func() {})
	defer b.Close()
	if h, _ := b.WanGet("hour"); len(h.Avg) != 1 {
		t.Fatal("historia nie przeżyła restartu")
	}
	w := wanBox{loaded: true, pts: [][2]float64{{float64(time.Now().Unix() - 8*86400), 5}}}
	w.add(time.Now().Unix(), -1)
	if len(w.pts) != 1 || w.pts[0][1] != -1 {
		t.Fatalf("%v", w.pts)
	}
}
