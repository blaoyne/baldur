package core

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/blaoyne/baldur/internal/config"
)

// localRunner – „serwery” to lokalny bash z udawanymi apt-get, pct, qm, pveversion (testdata/fakebin).
type localRunner struct {
	home  string
	bin   string
	down  map[string]bool // te hosty „nie odpowiadają” (jak przed startem sieci)
	calls map[string]int
	mu    sync.Mutex
	slow  string // sekundy, o które udawany apt-get wydłuża instalację
	// cut – pierwsze połączenie z „run upgrade” zrywa się po tylu liniach (0 = nigdy); zadanie na hoście trwa dalej
	cut    int
	cutDid bool
}

func (r *localRunner) env() []string {
	return append(os.Environ(), "PATH="+r.bin+":"+os.Getenv("PATH"), "HOME="+r.home, "BALDUR_JOBDIR="+filepath.Join(r.home, "zadania"), "BALDUR_FAKE_SLOW="+r.slow)
}

func (r *localRunner) Run(ctx context.Context, spec, cmd string, stdin []byte, onLine func(string)) (int, error) {
	r.mu.Lock()
	if r.calls == nil {
		r.calls = map[string]int{}
	}
	r.calls[spec]++
	down := r.down[spec]
	r.mu.Unlock()
	if down {
		return -1, errors.New("dial tcp: lookup " + spec + ": connect: network is unreachable")
	}
	c := exec.CommandContext(ctx, "bash", "-c", cmd)
	c.Env = r.env()
	if stdin != nil {
		c.Stdin = bytes.NewReader(stdin)
	}
	out, _ := c.StdoutPipe()
	c.Stderr = c.Stdout
	if err := c.Start(); err != nil {
		return -1, err
	}
	r.mu.Lock()
	cut := 0
	if r.cut > 0 && !r.cutDid && strings.Contains(cmd, " run upgrade ") {
		cut, r.cutDid = r.cut, true
	}
	r.mu.Unlock()
	sc := bufio.NewScanner(out)
	n := 0
	for sc.Scan() {
		if onLine != nil {
			onLine(sc.Text())
		}
		if n++; cut > 0 && n >= cut {
			_ = c.Process.Kill()
			_ = c.Wait()
			return -1, errors.New("ssh: connection lost")
		}
	}
	err := c.Wait()
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), nil
	}
	return 0, err
}

func (r *localRunner) RunWithPassword(ctx context.Context, spec, cmd, password string, onLine func(string)) (int, error) {
	return r.Run(ctx, spec, cmd, nil, onLine)
}
func (r *localRunner) TestKey(string) error              { return nil }
func (r *localRunner) Forget(string)                     {}
func (r *localRunner) Rtt(string) (time.Duration, error) { return time.Millisecond, nil }

// fakeBin – kopia udawanych poleceń z prawem wykonywania. Git na Windows je gubi, a wtedy z PATH wziąłby się prawdziwy apt-get.
func fakeBin(t *testing.T) string {
	t.Helper()
	fs, _ := filepath.Glob("testdata/fakebin/*")
	if len(fs) == 0 {
		t.Fatal("brak testdata/fakebin")
	}
	dir := t.TempDir()
	for _, f := range fs {
		b, err := os.ReadFile(f)
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, filepath.Base(f)), b, 0o755)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func newTestApp(t *testing.T) (*App, *localRunner) {
	t.Helper()
	t.Setenv("BALDUR_HOME", t.TempDir())
	r := &localRunner{home: t.TempDir(), bin: fakeBin(t)}
	cfg := config.Defaults()
	cfg.Pve, cfg.Pbs, cfg.Extra = "root@pve", "", "admin@nas1"
	a := New(cfg, false, r, nil)
	t.Cleanup(func() {
		waitIdle(a)
		a.Close()
	})
	return a, r
}

// waitIdle – odświeżanie w tle (po aktualizacji) pisze jeszcze do katalogów testu; poczekaj na nie przed sprzątaniem
func waitIdle(a *App) {
	for i := 0; i < 200; i++ {
		a.mu.Lock()
		busy := a.refresh
		a.mu.Unlock()
		if !busy {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func waitJob(t *testing.T, a *App) *Job {
	t.Helper()
	for i := 0; i < 300; i++ {
		a.mu.Lock()
		j := a.job
		done := j != nil && !j.Running
		a.mu.Unlock()
		if done {
			return j
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("zadanie się nie skończyło")
	return nil
}

func TestCheckUpgradeStatus(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Check(); err != nil {
		t.Fatal(err)
	}
	j := waitJob(t, a)
	if !j.Ok {
		t.Fatalf("sprawdzanie: %s %v", j.Result, j.Lines)
	}
	got := map[string]*Machine{}
	for _, m := range a.last {
		got[m.Label()] = m
	}
	if len(a.last) != 4 {
		var ls []string
		for k := range got {
			ls = append(ls, k)
		}
		t.Fatalf("maszyny: %v", ls)
	}
	ct := got["CT 101 media"]
	if ct == nil || ct.Count != 3 || ct.Security != 2 || len(ct.Packages) != 3 {
		t.Fatalf("CT 101: %+v", ct)
	}
	if p := ct.Packages[2]; p.Name != "tzdata" || p.Old != "" || p.New != "2025b-4" || p.Src != "Debian:13.2/stable" {
		t.Fatalf("pakiet: %+v", p)
	}
	if got["CT 112 tools"].Skipped != "zatrzymany" {
		t.Fatal("tools powinien być pominięty")
	}
	if len(a.vms) != 1 || a.vms[0].Name != "homeassistant" {
		t.Fatalf("vm: %+v", a.vms)
	}
	if a.last[0].Kind != "PVE" || a.last[1].Kind != "HOST" {
		t.Fatalf("kolejność: %s %s", a.last[0].Kind, a.last[1].Kind)
	}
	if !strings.Contains(j.Result, "3 maszyn, 9 pakietów") {
		t.Fatalf("wynik: %s", j.Result)
	}

	a.Refresh()
	st := a.status["root@pve"]
	if st == nil || st.Err != "" || st.Kv["product"] != "PVE 9.3.1" || len(st.Res) != 1 {
		t.Fatalf("stan PVE: %+v", st)
	}
	if u := st.Res[0].Updates; u == nil || u.N != 3 || u.Sec != 2 {
		t.Fatalf("aktualizacje CT: %+v", st.Res[0].Updates)
	}
	if st.Res[0].Onboot == nil || !*st.Res[0].Onboot {
		t.Fatal("onboot CT 101")
	}

	// aktualizacja: kontener i host PVE (kolejność: CT → PVE, niezależnie od zaznaczenia)
	if err := a.Upgrade([]string{MachineKey("PVE", "root@pve", ""), ct.Key}); err != nil {
		t.Fatal(err)
	}
	j = waitJob(t, a)
	if !j.Ok {
		t.Fatalf("aktualizacja: %s\n%s", j.Result, strings.Join(j.Lines, "\n"))
	}
	if j.Queue[0].Kind != "CT" || j.Queue[1].Kind != "PVE" {
		t.Fatalf("kolejka: %s %s", j.Queue[0].Kind, j.Queue[1].Kind)
	}
	for _, q := range j.Queue {
		if q.State != "ok" {
			t.Fatalf("%s: %s %s", q.Name, q.State, q.Note)
		}
	}
	steps := j.Queue[0].Steps
	if len(steps) < 3 || !strings.HasPrefix(steps[0].Text, "Snapshot") {
		t.Fatalf("kroki CT: %+v", steps)
	}
	for _, m := range a.last {
		if m.Key == ct.Key && (m.Count != 0 || m.Upgraded != 3 || m.Snapshot == "") {
			t.Fatalf("po aktualizacji: %+v", m)
		}
	}
	// postęp dpkg zwinięty do jednej linii, linie z godziną
	rd := 0
	for _, l := range j.Queue[0].Log {
		if strings.Contains(l, "Reading database") {
			rd++
			if !strings.HasSuffix(l, "100%") {
				t.Fatalf("zostać ma ostatni postęp: %q", l)
			}
		}
	}
	if rd != 1 || !strings.Contains(j.Queue[0].Log[0], ":") {
		t.Fatalf("log: %q", j.Queue[0].Log)
	}
}

func TestPlanAndInstall(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Check(); err != nil {
		t.Fatal(err)
	}
	waitJob(t, a)
	var ct *Machine
	for _, m := range a.last {
		if m.Kind == "CT" && m.ID == "101" {
			ct = m
		}
	}
	if ct == nil {
		t.Fatalf("sprawdzenie nie znalazło CT 101: %s", a.job.Result)
	}
	host := MachineKey("HOST", "admin@nas1", "")
	if _, err := a.PlanInstall(map[string][]string{ct.Key: {"openssl; rm -rf /"}}); err == nil {
		t.Fatal("zła nazwa przeszła")
	}
	if _, err := a.PlanInstall(map[string][]string{ct.Key: {"linux-image-amd64"}}); err == nil {
		t.Fatal("pakiet spoza listy / jądro przeszło")
	}
	plan, err := a.PlanInstall(map[string][]string{ct.Key: {"openssl"}, host: {"tzdata"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan) != 2 || plan[0].Kind != "CT" {
		t.Fatalf("plan: %+v", plan)
	}
	names := func(ps []Pkg) string {
		var n []string
		for _, p := range ps {
			n = append(n, p.Name)
		}
		return strings.Join(n, ",")
	}
	if got := names(plan[0].Pkgs); got != "libssl3t64,openssl" && got != "openssl,libssl3t64" {
		t.Fatalf("plan CT (z zależnością): %s err=%s", got, plan[0].Error)
	}
	if got := names(plan[1].Pkgs); got != "tzdata" {
		t.Fatalf("plan nas1: %s err=%s", got, plan[1].Error)
	}

	if err := a.Install(map[string][]string{ct.Key: {"openssl"}}); err != nil {
		t.Fatal(err)
	}
	j := waitJob(t, a)
	if !j.Ok || j.Kind != "install" {
		t.Fatalf("instalacja: %s\n%s", j.Result, strings.Join(j.Lines, "\n"))
	}
	if !strings.Contains(j.Result, "Zainstalowano 2 pakiety") {
		t.Fatalf("wynik: %s", j.Result)
	}
	for _, m := range a.last {
		if m.Key == ct.Key && (m.Count != 1 || m.Security != 0 || names(m.Packages) != "tzdata") {
			t.Fatalf("po instalacji zostaje tzdata: %+v", m)
		}
	}
}

func TestStopAfterCurrent(t *testing.T) {
	a, _ := newTestApp(t)
	_ = a.Check()
	waitJob(t, a)
	var keys []string
	for _, m := range a.last {
		keys = append(keys, m.Key)
	}
	_ = a.Upgrade(keys)
	a.StopAfterCurrent()
	j := waitJob(t, a)
	skipped := 0
	for _, q := range j.Queue {
		if q.State == "skip" && q.Note == "zatrzymane" {
			skipped++
		}
	}
	if skipped == 0 || !strings.Contains(j.Result, "zatrzymane") {
		t.Fatalf("stop: %s %+v", j.Result, j.Queue)
	}
}

func TestConnError(t *testing.T) {
	p := newParser("root@x.example", "PBS", Events{})
	p.feed("ssh: connect to host x port 22: Connection refused")
	r := p.finish(nil, 255)
	if len(r) != 1 || !r[0].Failed || r[0].Name != "x" {
		t.Fatalf("%+v", r)
	}
}

func TestReboot(t *testing.T) {
	a, _ := newTestApp(t)
	_ = a.Check()
	waitJob(t, a)
	if err := a.Reboot(MachineKey("PVE", "root@pve", ""), "zła", ""); err == nil {
		t.Fatal("PVE bez wpisania nazwy nie może się restartować")
	}
	if err := a.Reboot(MachineKey("CT", "root@pve", "101"), "", ""); err != nil {
		var ks []string
		for _, m := range a.last {
			ks = append(ks, m.Key)
		}
		t.Fatal(err, ks, a.job.Result)
	}
	j := waitJob(t, a)
	if !j.Ok {
		t.Fatalf("%s %v", j.Result, j.Lines)
	}
}

func TestParseTemps(t *testing.T) {
	s := parseStatus("root@x", "PVE", []string{"@= hostname x", "@tmp coretemp|Package id 0|52000|100000", "@tmp nvme|Composite|41850|", "@tmp zły|x|abc|", "@tmp acpitz|temp1|-5000|", "@end 0"})
	if len(s.Temps) != 2 || s.Temps[0].C != 52 || s.Temps[0].Crit != 100 || s.Temps[1].Label != "Composite" || s.Temps[1].Crit != 0 {
		t.Fatalf("%+v", s.Temps)
	}
}

func TestRefreshFailedOnlyRetriesBroken(t *testing.T) {
	a, r := newTestApp(t)
	r.down = map[string]bool{"root@pve": true}
	a.Refresh()
	if !a.HasErrors() || a.status["root@pve"].Err == "" || a.status["admin@nas1"].Err != "" {
		t.Fatalf("po starcie bez sieci: %+v", a.status["root@pve"])
	}
	r.mu.Lock()
	r.down = nil
	before := r.calls["admin@nas1"]
	r.mu.Unlock()
	if !a.RefreshFailed() {
		t.Fatal("powinno ponowić")
	}
	if a.HasErrors() || a.status["root@pve"].Kv["product"] != "PVE 9.3.1" {
		t.Fatalf("po ponowieniu: %+v", a.status["root@pve"])
	}
	if r.calls["admin@nas1"] != before {
		t.Fatal("ponawiać tylko host z błędem")
	}
	if a.RefreshFailed() {
		t.Fatal("nie ma czego ponawiać")
	}
	if len(a.busyT) != 0 {
		t.Fatalf("busyT: %v", a.busyT)
	}
}

func TestTools(t *testing.T) {
	a, _ := newTestApp(t)
	if err := a.Check(); err != nil {
		t.Fatal(err)
	}
	waitJob(t, a)
	var keys []string
	before := map[string]int{}
	for _, m := range a.last {
		if !m.Failed && m.Skipped == "" {
			keys = append(keys, m.Key)
			before[m.Key] = m.Count
		}
	}
	if _, err := a.PlanTool("rm-rf", keys); err == nil {
		t.Fatal("nieznane narzędzie przeszło")
	}
	plan, err := a.PlanTool("autoremove", keys)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan) != len(keys) || plan[0].Kind != "CT" {
		t.Fatalf("plan: %d maszyn", len(plan))
	}
	for _, m := range plan {
		if m.Failed || len(m.Packages) != 2 || m.Packages[0].Name != "linux-image-6.1.0-40-amd64" || m.Note != "zwolni 412 MB" {
			t.Fatalf("%s: %+v", m.Name, m)
		}
	}
	if err := a.Tool("autoremove", keys); err != nil {
		t.Fatal(err)
	}
	j := waitJob(t, a)
	if !j.Ok || j.Kind != "tool" || !strings.Contains(j.Result, "Sprzątanie") {
		t.Fatalf("%s\n%s", j.Result, strings.Join(j.Lines, "\n"))
	}
	for _, m := range a.last {
		if b, ok := before[m.Key]; ok && m.Count != b {
			t.Fatalf("narzędzie zmieniło licznik aktualizacji %s: %d → %d", m.Name, b, m.Count)
		}
	}
	plan, _ = a.PlanTool("autoremove", keys)
	if len(plan[0].Packages) != 0 || plan[0].Note != "nic do usunięcia ✓" {
		t.Fatalf("po sprzątaniu: %+v", plan[0])
	}
	if plan, _ = a.PlanTool("clean", keys[:1]); plan[0].Failed {
		t.Fatalf("clean: %+v", plan[0])
	}
}

func TestStatusSurvivesRestart(t *testing.T) {
	a, r := newTestApp(t)
	a.Refresh()
	if a.status["root@pve"].Err != "" {
		t.Fatal(a.status["root@pve"].Err)
	}
	// „restart Baldura”: nowa App z tym samym katalogiem
	b := New(a.cfg, false, r, nil)
	defer b.Close()
	st := b.status["root@pve"]
	if st == nil || !st.Stale || st.Kv["product"] != "PVE 9.3.1" || len(st.Res) != 1 || st.Res[0].Updates == nil {
		t.Fatalf("po restarcie: %+v", st)
	}
	b.Refresh()
	if b.status["root@pve"].Stale {
		t.Fatal("świeży stan powinien zastąpić zapamiętany")
	}
}

func TestSummary(t *testing.T) {
	ms := []Machine{
		{Name: "pve1", Count: 6, Security: 2, Reboot: "kernel 1 → 2"},
		{Name: "media", Count: 1},
		{Name: "pbs", Count: 0},
		{Name: "nas1", Failed: true, Errors: []string{"brak połączenia"}},
	}
	title, body, prio, todo := Summary(ms)
	if title != "Baldur: 2 maszyny do aktualizacji · 2 bezp." || prio != 4 || !todo {
		t.Fatalf("%q %d %v", title, prio, todo)
	}
	for _, want := range []string{"pve1: 6 pakietów (2 bezp.)", "media: 1 pakiet", "czeka na restart: pve1", "błąd: nas1 – brak połączenia"} {
		if !strings.Contains(body, want) {
			t.Fatalf("brak %q w:\n%s", want, body)
		}
	}
	title, _, prio, todo = Summary([]Machine{{Name: "a"}, {Name: "b"}})
	if title != "Baldur: wszystko aktualne ✓" || prio != 3 || todo {
		t.Fatal(title)
	}
}

func TestMonitor(t *testing.T) {
	a, _ := newTestApp(t)
	st, err := a.Monitor(true)
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Items) != 2 || st.Items[0].Type != "node" || st.Items[1].ID != "101" || st.Items[1].MaxDisk != 8000000000 {
		t.Fatalf("pozycje: %+v", st.Items)
	}
	if st.Vault == nil || st.Vault.Name != "kopie" || st.Vault.Used != 300 || !st.Items[1].Backup || st.Items[0].Backup {
		t.Fatalf("magazyn PBS i trwająca kopia: %+v %+v", st.Vault, st.Items[1])
	}
	if st.Items[1].Now.NetIn != 0 {
		t.Fatal("pierwszy odczyt nie ma jeszcze szybkości")
	}
	// drugi odczyt od razu – z pamięci (bez pytania Proxmoxa)
	st2, _ := a.Monitor(true)
	if len(st2.Items[1].Hist) != 1 {
		t.Fatal("częste wołanie ma brać ostatni wynik")
	}
	if st.WAN == nil || *st.WAN != 12.345 {
		t.Fatalf("ping do Internetu: %v", st.WAN)
	}
	// po „8 s” – nowy odczyt i szybkość z różnicy liczników
	a.mu.Lock()
	a.mon.last = time.Now().Add(-9 * time.Second)
	for k, p := range a.mon.prev {
		p.t = time.Now().Add(-10 * time.Second)
		a.mon.prev[k] = p
	}
	a.mu.Unlock()
	st3, _ := a.Monitor(true)
	ct := st3.Items[1]
	if len(ct.Hist) != 2 || ct.Now.NetIn < 90000 || ct.Now.NetIn > 110000 || ct.Now.DiskW < 180000 {
		t.Fatalf("szybkości (wolny ping nie może ich zaniżać): %+v", ct.Now)
	}
}

func TestSecretsMasked(t *testing.T) {
	a, _ := newTestApp(t)
	c := a.Config()
	c.PveAPI, c.PveToken, c.PushUser = "https://pve:8006", "panel@pve!baldur=tajny", "u123"
	if err := a.SaveConfig(c); err != nil {
		t.Fatal(err)
	}
	m := MaskSecrets(a.Config())
	if m.PveToken != Masked || m.PushUser != Masked || m.NtfyToken != "" {
		t.Fatalf("maska: %+v", m)
	}
	// formularz wraca z kropkami – sekret zostaje
	m.Layout = "karty"
	if err := a.SaveConfig(m); err != nil {
		t.Fatal(err)
	}
	if got := a.Config(); got.PveToken != "panel@pve!baldur=tajny" || got.PushUser != "u123" || got.Layout != "karty" {
		t.Fatalf("po zapisie: %+v", got)
	}
	if strings.Contains(string(a.State()), "tajny") {
		t.Fatal("sekret w stanie dla przeglądarki")
	}
}

func TestGuestActions(t *testing.T) {
	a, _ := newTestApp(t)
	type call struct {
		m, p string
		f    url.Values
	}
	var calls []call
	var callsMu sync.Mutex
	FakeAPI = func(m, p string, f url.Values) (json.RawMessage, error) {
		callsMu.Lock()
		calls = append(calls, call{m, p, f})
		callsMu.Unlock()
		if m == "GET" {
			return json.RawMessage(`[]`), nil
		}
		return json.RawMessage(`"UPID:pve1:00001234:00ABCDEF:6750A0B0:vzstart:101:panel@pve!baldur:"`), nil
	}
	defer func() { FakeAPI = nil }()
	if _, err := a.GuestAction("lxc", 101, "rm-rf", "", false); err == nil {
		t.Fatal("nieznane działanie przeszło")
	}
	if _, err := a.GuestAction("lxc", 101, "snapshot", "zła nazwa;", false); err == nil {
		t.Fatal("zła nazwa migawki przeszła")
	}
	if _, err := a.GuestAction("lxc", 5, "start", "", false); err == nil {
		t.Fatal("numer < 100 przeszedł")
	}
	for _, c := range []struct {
		act, snap, method, path string
	}{
		{"start", "", "POST", "/nodes/pve1/lxc/101/status/start"},
		{"shutdown", "", "POST", "/nodes/pve1/lxc/101/status/shutdown"},
		{"backup", "", "POST", "/nodes/pve1/vzdump"},
		{"snapshot", "przedAkt", "POST", "/nodes/pve1/lxc/101/snapshot"},
		{"rollback", "przedAkt", "POST", "/nodes/pve1/lxc/101/snapshot/przedAkt/rollback"},
		{"delsnapshot", "przedAkt", "DELETE", "/nodes/pve1/lxc/101/snapshot/przedAkt"},
	} {
		calls = nil
		upid, err := a.GuestAction("lxc", 101, c.act, c.snap, false)
		if err != nil || !strings.HasPrefix(upid, "UPID:") || len(calls) != 1 || calls[0].m != c.method || calls[0].p != c.path {
			t.Fatalf("%s: %v %v %+v", c.act, upid, err, calls)
		}
		if c.act == "backup" && (calls[0].f.Get("remove") != "0" || calls[0].f.Get("storage") != "pbs" || calls[0].f.Get("vmid") != "101") {
			t.Fatalf("backup: %v", calls[0].f)
		}
	}
	if _, err := a.Task("UPID;rm"); err == nil {
		t.Fatal("zły UPID przeszedł")
	}
	g, err := a.Guest("lxc", 101, "week", "rrd")
	if err != nil || g["rrd"] == nil {
		t.Fatalf("guest: %v %v", g, err)
	}
	if !strings.Contains(calls[len(calls)-1].p+calls[0].p, "timeframe=week") {
		found := false
		for _, c := range calls {
			found = found || strings.Contains(c.p, "timeframe=week")
		}
		if !found {
			t.Fatal("zakres nie trafił do zapytania")
		}
	}
	// zmiana okresu nie może ruszać listy backupów – ta bywa wolna
	calls = nil
	if _, err := a.Guest("lxc", 101, "year", "rrd"); err != nil {
		t.Fatal(err)
	}
	for _, c := range calls {
		if !strings.Contains(c.p, "/rrddata") {
			t.Fatalf("wykresy pytają też o %s", c.p)
		}
	}
}

func TestDefaultAPIURL(t *testing.T) {
	for in, want := range map[string]string{"root@pve1.example.com": "https://pve1.example.com:8006", "pve:2222": "https://pve:8006", "": ""} {
		if got := DefaultAPIURL(in); got != want {
			t.Fatalf("%q → %q, chciałem %q", in, got, want)
		}
	}
}

func TestAPIWithoutURL(t *testing.T) {
	a, _ := newTestApp(t)
	c := a.Config()
	c.Pve, c.PveAPI, c.PveToken = "root@pve1.example.com", "", "panel@pve!demo=tajny"
	if err := a.SaveConfig(c); err != nil {
		t.Fatal(err)
	}
	cl := a.api()
	if cl == nil || cl.URL != "https://pve1.example.com:8006" || cl.Node != "pve1" {
		t.Fatalf("klient: %+v", cl)
	}
	if !strings.Contains(string(a.State()), `"apiURL":"https://pve1.example.com:8006"`) {
		t.Fatal("brak podpowiedzi adresu w stanie")
	}
}

// kilka kontenerów naraz: wszystkie w wyniku, kolejność stała, a zerwane połączenie jest błędem kontenera, nie hosta
func TestCheckParallel(t *testing.T) {
	a, r := newTestApp(t)
	pct := `#!/bin/bash
case "$1" in
list) echo "VMID Status Lock Name"; for i in 101 102 103 104 105; do echo "$i running c$i"; done;;
status) echo "status: running";;
config) echo "hostname: c$2";;
exec) [ "$2" = 104 ] && exit 97; [ "$2" = 105 ] && exit 255; echo "@= count 1"; echo "@= security 0"; sleep 0.3;;
esac`
	if err := os.WriteFile(filepath.Join(r.bin, "pct"), []byte(pct), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := a.Check(); err != nil {
		t.Fatal(err)
	}
	j := waitJob(t, a)
	var ids []string
	for _, q := range j.Queue {
		if q.Kind == "CT" {
			ids = append(ids, q.ID+q.State)
		}
	}
	if s := strings.Join(ids, " "); s != "101ok 102ok 103ok 104skip 105err" {
		t.Fatalf("kolejka: %s\n%s", s, strings.Join(j.Lines, "\n"))
	}
	n := 0
	for _, m := range a.last {
		if m.Kind == "CT" {
			n++
			if m.ID == "105" && (!m.Failed || !strings.Contains(m.Errors[0], "wejść do kontenera")) {
				t.Fatalf("%+v", m)
			}
		}
	}
	if n != 5 || j.Ok {
		t.Fatalf("kontenerów %d, ok %v", n, j.Ok)
	}
}
