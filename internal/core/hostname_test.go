package core

import (
	"context"
	"strings"
	"testing"

	"github.com/blaoyne/baldur/internal/config"
)

type nameRun struct{ localRun }

func (*nameRun) Run(_ context.Context, spec, cmd string, _ []byte, on func(string)) (int, error) {
	for _, l := range []string{"@# self vps373", "@= hostname vps373", "@= os Debian", "@= count 0", "@done", "@end 0"} {
		on(l)
	}
	return 0, nil
}

func TestHostName(t *testing.T) {
	a := testApp(t, &nameRun{})
	const h = "root@10.0.0.7"
	a.cfg.Pve, a.cfg.Extra = "root@pve1", h+", root@drugi"
	for _, bad := range []string{"-x", "a\nroot@drugi zły", "<b>", strings.Repeat("x", 33)} {
		if a.SetHostName(h, bad) == nil {
			t.Fatal(bad)
		}
	}
	for _, x := range []string{"root@pve1", "root@obcy"} {
		if a.SetHostName(x, "nazwa") == nil {
			t.Fatal("zmieniona nazwa: ", x)
		}
	}
	a.mu.Lock()
	a.last = []*Machine{{Key: "k", Kind: "HOST", Target: h, Name: "vps373"}}
	a.status = map[string]*HostStatus{h: {Target: h, Kind: "HOST", Kv: map[string]string{"hostname": "vps373"}}}
	a.mu.Unlock()
	if err := a.SetHostName(h, " Mikrus VPS "); err != nil {
		t.Fatal(err)
	}
	if c, _, _ := config.Load(); a.last[0].Name != "Mikrus VPS" || a.status[h].Kv["hostname"] != "Mikrus VPS" || a.status[h].Kv["host"] != "vps373" || c.HostNames != h+" Mikrus VPS" {
		t.Fatalf("%+v %v", a.last[0], a.status[h].Kv)
	}
	ms, _, _ := a.invokeJob(h, "HOST", "run check self", "", Events{}, "")
	if len(ms) != 1 || ms[0].Name != "Mikrus VPS" || ms[0].Hostname != "vps373" {
		t.Fatalf("%+v", ms[0])
	}
	// zapis ustawień z formularza nie kasuje nazw
	c := a.Config()
	c.HostNames = ""
	if err := a.SaveConfig(c); err != nil || a.alias(h) != "Mikrus VPS" || a.alias("root@drugi") != "" {
		t.Fatal(err, a.cfg.HostNames)
	}
	if err := a.SetHostName(h, ""); err != nil || a.alias(h) != "" {
		t.Fatal(err)
	}
	if s := a.status[h]; s != nil && s.Kv["hostname"] == "Mikrus VPS" {
		t.Fatal(s.Kv)
	}
}

func TestHostTags(t *testing.T) {
	a, _ := newTestApp(t)
	a.cfg.Pve, a.cfg.Pbs, a.cfg.Extra = "", "root@pbs", "admin@nas1,root@10.0.0.9:2222"
	h := "root@10.0.0.9:2222"
	for _, x := range [][2]string{{h, "VPS"}, {h, "web"}, {h, "web"}, {"root@pbs", "web"}} {
		if err := a.HostTag(x[0], x[1], true); err != nil {
			t.Fatal(err)
		}
	}
	for _, x := range [][2]string{{"root@obcy", "a"}, {h, "z spacją"}, {h, "a;b"}} {
		if a.HostTag(x[0], x[1], true) == nil {
			t.Fatal("przyjęte:", x)
		}
	}
	if m := a.hostTagsLocked(); m[h] != "vps;web" || m["root@pbs"] != "web" || len(m) != 2 {
		t.Fatal(m)
	}
	if err := a.TagSave("web", "vps", "", ""); err != nil { // zmiana nazwy na wszystkich hostach, bez powtórzeń
		t.Fatal(err)
	}
	if l, err := a.Tags(); err != nil || len(l) != 1 || l[0].Name != "vps" || len(l[0].On) != 2 {
		t.Fatal(l, err)
	}
	if err := a.HostTag(h, "vps", false); err != nil {
		t.Fatal(err)
	}
	if c, _, _ := config.Load(); c.HostTags != "root@pbs vps" {
		t.Fatalf("%q", c.HostTags)
	}
}
