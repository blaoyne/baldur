package core

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestParsePbsHist(t *testing.T) {
	r, err := parsePbsHist([]string{"@@node", `[{"time":100,"cpu":0.28,"iowait":0.2,"read_bytes":5.5,"memused":7},{"cpu":1}]`, "", "@@store:nas", `[{"time":100,"used":3,"total":6}]`, "@@store:zly", "@@ERR", "@@s3", `["b2"]`, "@@end"})
	if err != nil {
		t.Fatal(err)
	}
	p := r["rrd"].([]map[string]float64)
	if len(p) != 1 || p[0]["diskread"] != 5.5 || p[0]["cpu"] != 0.28 {
		t.Fatalf("punkty: %+v", p)
	}
	if s := r["stores"].(map[string]any); len(s) != 1 || s["nas"] == nil {
		t.Fatalf("magazyny: %+v", s)
	}
	if s := r["s3"].([]string); len(s) != 1 || s[0] != "b2" {
		t.Fatalf("s3: %v", s)
	}
	if _, err := parsePbsHist([]string{"@@node", "@@ERR", "@@end"}); err == nil {
		t.Fatal("brak historii to błąd")
	}
}

func TestNetHints(t *testing.T) {
	l := netHints([]string{"name=eth0,bridge=vmbr3,gw=10.10.10.1,ip=10.10.10.20/24,tag=10,type=veth", "bridge=vmbr9,gw=10.10.10.1,ip=10.10.10.22/24,tag=10", "bridge=vmbr0,gw=10.0.2.100,ip=10.0.2.160/24",
		"bridge=vmbr1,ip=dhcp,tag=30", "bridge=vmbr0,ip=10.0.2.254/24", "bridge=x,tag=20,ip=10.0.20.254/24,gw=10.0.20.1"}, map[string]bool{"10.10.10.23": true})
	if len(l) != 3 {
		t.Fatalf("sieci: %d", len(l))
	}
	get := func(v int) *NetHint {
		for _, x := range l {
			if x.Vlan == v {
				return x
			}
		}
		return nil
	}
	if h := get(10); h == nil || h.Next != "10.10.10.24" || h.Gateway != "10.10.10.1" || h.Bridge != "" || h.Prefix != 24 {
		t.Fatalf("VLAN 10: %+v", h)
	}
	if h := get(0); h.Bridge != "vmbr0" || h.Next != "10.0.2.2" {
		t.Fatalf("bez VLAN, sieć prawie pełna: %+v", h)
	}
	if h := get(20); h.Next != "10.0.20.2" {
		t.Fatalf("VLAN 20: %+v", h)
	}
}

func TestVerifyAll(t *testing.T) {
	old := verPoll
	verPoll = 5 * time.Millisecond
	defer func() { verPoll = old }()
	a, _ := newTestApp(t)
	cfg := a.Config()
	cfg.Pbs = "root@pbs"
	a.cfg = cfg
	n := 0
	a.run = verRun(func(cmd string, out func(string)) {
		switch {
		case strings.Contains(cmd, "pvesh get /storage/"):
			out(`{"type":"pbs","datastore":"nas"}`)
		case strings.Contains(cmd, "/verify"):
			n++
			out(`"UPID:pbs:00000301:00000A5D:00000001:6B2F94C5:verify_group:nas:root@pam:"`)
		case strings.Contains(cmd, "/tasks/UPID"):
			st := `{"status":"stopped","exitstatus":"OK"}`
			if n == 2 {
				st = `{"status":"stopped","exitstatus":"verification failed"}`
			}
			out("@@status")
			out(st)
			out("@@log")
			out("[]")
			out("@@end")
		}
	})
	v := func(id string) string { return "pbs:backup/ct/" + id + "/2026-12-26T00:00:09Z" }
	if a.VerifyAll([]VerItem{{ID: 101, Volid: "x; reboot"}}) == nil || a.VerifyAll(nil) == nil {
		t.Fatal("zła lista")
	}
	if err := a.VerifyAll([]VerItem{{ID: 101, Volid: v("101"), N: 2}, {ID: 102, Volid: v("102"), N: 1}, {ID: 103, Volid: v("103"), N: 1}}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 400 && a.VerifyAllGet().Running; i++ {
		time.Sleep(5 * time.Millisecond)
	}
	g := a.VerifyAllGet()
	if g.Running || g.Items[0].State != "ok" || g.Items[1].State != "err" || g.Items[2].State != "ok" || g.Items[0].UPID == "" {
		t.Fatalf("kolejka: %+v %+v %+v", *g.Items[0], *g.Items[1], *g.Items[2])
	}
}

type verRun func(cmd string, out func(string))

func (f verRun) Run(_ context.Context, _, cmd string, _ []byte, out func(string)) (int, error) {
	f(cmd, out)
	return 0, nil
}

func (f verRun) RunWithPassword(context.Context, string, string, string, func(string)) (int, error) {
	return 0, nil
}
func (f verRun) TestKey(string) error              { return nil }
func (f verRun) Forget(string)                     {}
func (f verRun) Rtt(string) (time.Duration, error) { return 0, nil }
