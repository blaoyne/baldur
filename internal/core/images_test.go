package core

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/blaoyne/baldur/internal/registry"
)

type imgRunner struct {
	localRunner
	out []string
}

func (r *imgRunner) Run(ctx context.Context, spec, cmd string, stdin []byte, out func(string)) (int, error) {
	if !strings.Contains(cmd, "docker ps -q") {
		return 0, nil
	}
	if !strings.Contains(cmd, "pct exec 101 ") {
		return 0, nil
	}
	for _, l := range r.out {
		out(l)
	}
	return 0, nil
}

func TestCheckImages(t *testing.T) {
	a, _ := newTestApp(t)
	d := func(c string) string { return "sha256:" + strings.Repeat(c, 64) }
	a.run = &imgRunner{out: []string{
		"C|/jellyfin|jellyfin/jellyfin:latest|id1|/opt/jellyfin", "C|/db|postgres:17|id2|", "C|/wlasny|mojobraz:1|id3|/opt/x", "C|/stary|ghcr.io/x/y:2|id4|", "C|/staly|redis@" + d("c") + "|id2|", "śmieć",
		"I|id1|jellyfin/jellyfin@" + d("1"), "I|id2|postgres@" + d("2") + " inne@" + d("9"), "I|id3|", "I|id4|ghcr.io/x/y@" + d("4")}}
	a.mu.Lock()
	a.last = []*Machine{{Key: "CT|p|101", Kind: "CT", ID: "101", Name: "media"}, {Key: "CT|p|102", Kind: "CT", ID: "102", Name: "x"}, {Key: "PVE|p|", Kind: "PVE", Name: "pve"}}
	a.mu.Unlock()
	asked := make(chan string, 20)
	defer func(f func(context.Context, registry.Ref) (string, error)) { RegDigest = f }(RegDigest)
	RegDigest = func(_ context.Context, r registry.Ref) (string, error) {
		asked <- r.Repo
		switch r.Repo {
		case "jellyfin/jellyfin":
			return d("7"), nil
		case "library/postgres":
			return d("9"), nil
		}
		return "", errors.New("HTTP 429")
	}
	a.checkImages()
	st := map[string]string{}
	for _, x := range a.img.By["CT|p|101"] {
		st[x.Name] = x.State
	}
	if st["jellyfin"] != "new" || st["db"] != "ok" || st["wlasny"] != "local" || st["stary"] != "err" || st["staly"] != "pin" || len(a.img.By) != 1 {
		t.Fatalf("%v", st)
	}
	close(asked)
	var l []string
	for x := range asked {
		l = append(l, x)
	}
	if len(l) != 3 || slices.Contains(l, "library/mojobraz") {
		t.Fatalf("pytania do rejestru: %v", l)
	}
	if n, fresh := a.ImageNotice(); !fresh || len(n) != 1 || n[0] != "nowsze obrazy na media: jellyfin" {
		t.Fatalf("%v %v", n, fresh)
	}
	if n, fresh := a.ImageNotice(); fresh || len(n) != 1 {
		t.Fatalf("drugi raz to samo: %v %v", n, fresh)
	}
	a.mu.Lock()
	a.cfg.ImgCheck = "0"
	a.mu.Unlock()
	if n, _ := a.ImageNotice(); n != nil {
		t.Fatal("wyłączone, a mówi")
	}
}
