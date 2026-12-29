package core

import (
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/blaoyne/baldur/internal/config"
)

func TestParseVzdump(t *testing.T) {
	lines := []string{
		"INFO: starting new backup job: vzdump 101 102 107 --storage pbs --mode snapshot",
		"INFO: Starting Backup of VM 101 (lxc)", "INFO: create storage snapshot 'vzdump'", "INFO: Finished Backup of VM 101 (00:00:38)",
		"INFO: Starting Backup of VM 102 (qemu)", "INFO: creating archive",
	}
	q := parseVzdump(lines, true)
	if len(q) != 3 || q[0].State != "ok" || q[0].Note != "00:00:38" || q[1].State != "run" || q[1].Kind != "VM" || q[2].State != "wait" {
		t.Fatalf("kolejka: %+v %+v %+v", q[0], q[1], q[2])
	}
	if len(q[0].Log) != 3 || len(q[1].Log) != 2 || q[1].Steps[0].Text != "creating archive" {
		t.Fatalf("linie maszyn: %v | %v | %v", q[0].Log, q[1].Log, q[1].Steps)
	}
	// zadanie przerwane: maszyna „w trakcie” nie zostaje w trakcie
	if q = parseVzdump(lines, false); q[1].State != "err" {
		t.Fatalf("po przerwaniu: %+v", q[1])
	}
	// „wszystkie maszyny”: numerów nie ma w pierwszej linii, dochodzą po kolei; błąd jednej nie gubi reszty
	q = parseVzdump([]string{"INFO: starting new backup job: vzdump --all 1 --storage pbs", "INFO: Starting Backup of VM 110 (lxc)", "ERROR: Backup of VM 110 failed - no space left", "INFO: Starting Backup of VM 111 (lxc)"}, true)
	if len(q) != 2 || q[0].State != "err" || !strings.Contains(q[0].Note, "no space") || q[1].State != "run" {
		t.Fatalf("all: %+v", q)
	}
}

func TestBackupCreateDeleteStop(t *testing.T) {
	a, _ := newTestApp(t)
	var calls []string
	FakeAPI = func(method, path string, form url.Values) (json.RawMessage, error) {
		calls = append(calls, method+" "+path+" "+form.Encode())
		return json.RawMessage("null"), nil
	}
	defer func() { FakeAPI = nil }()
	s, sto := "sun 03:30", "pbs"
	if err := a.BackupCreate(BackupJob{Schedule: &s, Sel: "pick", Vmids: []int{101, 102}, Storage: &sto, Prune: map[string]string{"keep-daily": "7"}}); err != nil {
		t.Fatal(err)
	}
	c := calls[len(calls)-1]
	for _, want := range []string{"POST /cluster/backup ", "vmid=101%2C102", "enabled=1", "mode=snapshot", "prune-backups=keep-daily%3D7", "storage=pbs", "notes-template=%7B%7Bguestname%7D%7D+%7B%7Bvmid%7D%7D"} {
		if !strings.Contains(c, want) {
			t.Fatalf("brak %q w %q", want, c)
		}
	}
	if strings.Contains(c, "delete=") || strings.Contains(c, "all=") {
		t.Fatalf("nowe zadanie nie ma pól do usunięcia ani all=0: %q", c)
	}
	// niepełne i z podanym numerem – odrzucone przed wysłaniem
	n := len(calls)
	for _, j := range []BackupJob{{Schedule: &s, Sel: "pick", Vmids: []int{101}}, {Sel: "all", Storage: &sto}, {ID: "x", Schedule: &s, Sel: "all", Storage: &sto}, {Schedule: &s, Sel: "pick", Storage: &sto}} {
		if a.BackupCreate(j) == nil {
			t.Fatalf("powinno odmówić: %+v", j)
		}
	}
	if a.BackupDelete("../x") == nil || a.BackupDelete("") == nil {
		t.Fatal("zły numer zadania przeszedł")
	}
	if a.BackupStop("UPID:pve1:1:1:1:vzstart:101:root@pam:") == nil || a.BackupStop("x") == nil {
		t.Fatal("zatrzymać wolno tylko kopię")
	}
	if len(calls) != n {
		t.Fatalf("odrzucone polecenia poszły do API: %v", calls[n:])
	}
	if err := a.BackupDelete("backup-c3"); err != nil || calls[len(calls)-1] != "DELETE /cluster/backup/backup-c3 " {
		t.Fatalf("usuwanie: %v %q", err, calls[len(calls)-1])
	}
	if err := a.BackupStop("UPID:pve1:0001:0002:6B2F94C5:vzdump::root@pam:"); err != nil || !strings.HasPrefix(calls[len(calls)-1], "DELETE /nodes/") || !strings.Contains(calls[len(calls)-1], "/tasks/UPID:pve1") {
		t.Fatalf("zatrzymanie: %v %q", err, calls[len(calls)-1])
	}
}

func TestProblems(t *testing.T) {
	now := time.Unix(2_000_000_000, 0)
	h := func(n int64) int64 { return now.Unix() - n*3600 }
	plan := map[string]any{
		"res": []map[string]any{{"vmid": float64(109), "name": "git"}},
		"tasks": []map[string]any{
			{"id": "101", "status": "OK", "starttime": float64(h(1)), "endtime": float64(h(1) + 60)},
			{"id": "101", "status": "job errors", "starttime": float64(h(5)), "endtime": float64(h(5) + 60)},       // naprawione późniejszą udaną
			{"id": "109", "status": "job errors", "starttime": float64(h(3)), "endtime": float64(h(3) + 60)},       // sprawa
			{"id": "109", "status": "job errors", "starttime": float64(h(27)), "endtime": float64(h(27) + 60)},     // ta sama sprawa
			{"id": "111", "status": "interrupted by signal", "starttime": float64(h(2)), "endtime": float64(h(2))}, // przerwana ręcznie
			{"id": "112", "status": "job errors", "starttime": float64(h(80)), "endtime": float64(h(80) + 60)},     // za stara
			{"id": "", "starttime": float64(h(0))}, // trwa
		},
		"notbacked": []map[string]any{{"vmid": float64(119), "name": "panel"}},
	}
	ps := pveProblems(plan, now)
	if len(ps) != 2 || ps[0].Text != "kopia nieudana: git" || !strings.HasPrefix(ps[1].Key, "nb:119") {
		t.Fatalf("pve: %+v", ps)
	}
	info := map[string]any{
		"jobs": []map[string]any{
			{"kind": "sync", "id": "s1", "store": "nas", "last-run-state": "client error (Connect)", "last-run-endtime": float64(h(6))},
			{"kind": "verify", "id": "v1", "store": "nas", "last-run-state": "OK"},
			{"kind": "gc", "store": "nas", "last-run-state": "WARNINGS: 2"},
			{"kind": "prune", "id": "p1", "store": "nas"},
		},
		"cert":   map[string]any{"notafter": float64(now.Unix() + 10*86400)},
		"stores": []map[string]any{{"store": "nas", "total": float64(100), "used": float64(95)}, {"store": "b", "total": float64(100), "used": float64(10), "estimated-full-date": float64(now.Unix() + 400*86400)}, {"store": "c", "total": float64(0), "used": float64(5)}},
	}
	ps = pbsProblems(info, now)
	if len(ps) != 3 || ps[0].Text != "serwer kopii: synchronizacja – błąd · nas" || ps[1].Text != "certyfikat serwera kopii – zostało dni: 10" || ps[2].Text != "serwer kopii: kończy się miejsce · nas" {
		t.Fatalf("pbs: %+v", ps)
	}
}

func TestWatchOnce(t *testing.T) {
	a, _ := newTestApp(t)
	now := time.Now()
	a.noteProblems("pbs", []Problem{{Key: "k1", Text: "a"}, {Key: "k2", Text: "b"}})
	if got := a.dueProblems(now); len(got) != 2 {
		t.Fatalf("pierwszy raz: %v", got)
	}
	if got := a.dueProblems(now); len(got) != 0 {
		t.Fatalf("to samo drugi raz: %v", got)
	}
	a.noteProblems("pbs", []Problem{{Key: "k2", Text: "b"}, {Key: "k3", Text: "c"}})
	if got := a.dueProblems(now); len(got) != 1 || got[0].Key != "k3" {
		t.Fatalf("tylko nowa sprawa: %v", got)
	}
	// sprawa, która trwa, wraca po trzech dniach
	a.mu.Lock()
	a.watch.sent["k2"] = now.Add(-73 * time.Hour).Unix()
	a.mu.Unlock()
	if got := a.dueProblems(now); len(got) != 1 || got[0].Key != "k2" {
		t.Fatalf("przypomnienie: %v", got)
	}
	// sprawa załatwiona i ta sama od nowa – nowe powiadomienie
	a.noteProblems("pbs", nil)
	a.dueProblems(now)
	a.noteProblems("pbs", []Problem{{Key: "k3", Text: "c"}})
	if got := a.dueProblems(now); len(got) != 1 {
		t.Fatalf("powrót sprawy: %v", got)
	}
}

func TestParseSections(t *testing.T) {
	sec := parseSections([]string{"śmieci z powłoki", "@@stores", `[{"store":"nas","used":1}]`, "", "@@sync", "@@ERR", "", "@@gc", `[{"store":"nas"}`, "@@cert", `[{"filename":"proxy.pem","notafter":5,"pem":"X"}]`, "@@end"})
	if len(sec) != 2 || sec["stores"] == nil || sec["cert"] == nil {
		t.Fatalf("sekcje: %v", sec)
	}
	if c := pickList(sec["cert"], pbsCertKeys); len(c) != 1 || c[0]["pem"] != nil {
		t.Fatalf("certyfikat idzie bez treści: %v", c)
	}
}

// scriptRunner – SSH, które na każde polecenie odpowiada tymi samymi liniami
type scriptRunner struct {
	localRunner
	lines []string
	cmds  []string
}

func (r *scriptRunner) Run(_ context.Context, _, cmd string, _ []byte, out func(string)) (int, error) {
	r.cmds = append(r.cmds, cmd)
	for _, l := range r.lines {
		out(l)
	}
	return 0, nil
}

func TestPbsInfoViewer(t *testing.T) {
	t.Setenv("BALDUR_HOME", t.TempDir())
	r := &scriptRunner{lines: []string{
		"@@stores", `[{"store":"nas","total":100,"used":40,"history":[1,2]}]`, "",
		"@@sync", `[{"id":"s1","store":"nas","remote":"self","remote-store":"off","schedule":"04:44","owner":"root@pam","comment":"TAJNE","last-run-state":"client error (Connect): host 10.1.2.3","last-run-endtime":5,"last-run-upid":"UPID:pbs:1:2:3:4:syncjob:x:root@pam:"}]`, "",
		"@@verify", "@@ERR", "",
		"@@gc", `[{"store":"nas"},{"store":"b","schedule":"daily","last-run-state":"OK","last-run-endtime":7}]`, "",
		"@@tasks", `[{"upid":"UPID:pbs:1:2:3:4:backup:nas:root@pam:","worker_type":"backup","worker_id":"nas:ct/101","starttime":10,"endtime":20,"status":"OK","user":"root@pam"},{"upid":"UPID:pbs:1:2:3:5:syncjob:x:root@pam:","worker_type":"syncjob","starttime":30,"endtime":31,"status":"connection to 10.1.2.3 failed","user":"root@pam"}]`, "",
		"@@cert", `[{"filename":"proxy.pem","subject":"CN = dom.example","notafter":99,"pem":"TAJNE","fingerprint":"SHA256"}]`, "@@end"}}
	cfg := config.Defaults()
	cfg.Pbs = "root@pbs"
	a := New(cfg, false, r, func() {})
	defer a.Close()
	full, err := a.PbsInfo(true)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(full)
	if !strings.Contains(string(b), "UPID:pbs") || !strings.Contains(string(b), "10.1.2.3") || strings.Contains(string(b), `"pem"`) || strings.Contains(string(b), "history") || strings.Contains(string(b), `"owner"`) {
		t.Fatalf("administrator: %s", b)
	}
	if jobs := full["jobs"].([]map[string]any); len(jobs) != 2 || jobs[1]["store"] != "b" { // magazyn bez harmonogramu i przebiegów odpada
		t.Fatalf("zadania: %v", jobs)
	}
	if m := full["missing"].([]string); len(m) != 2 || m[0] != "verify" || m[1] != "prune" {
		t.Fatalf("brakujące części: %v", m)
	}
	if len(r.cmds) != 1 || !strings.HasPrefix(r.cmds[0], "sh -c '") {
		t.Fatalf("polecenie: %v", r.cmds)
	}
	view, err := a.View("pbsInfo", "", 0, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	b, _ = json.Marshal(view)
	if m := reLeak.FindString(string(b)); m != "" || strings.Contains(string(b), "UPID") || strings.Contains(string(b), "Connect") {
		t.Fatalf("podgląd widzi %q: %s", m, b)
	}
	if !strings.Contains(string(b), `"last-run-state":"error"`) || !strings.Contains(string(b), `"status":"error"`) {
		t.Fatalf("podgląd ma wiedzieć, że jest błąd: %s", b)
	}
	// log zadania: tylko poprawny numer, a numer trafia do polecenia w cudzysłowie
	if _, err := a.PbsTask("UPID:x; rm -rf /"); err == nil {
		t.Fatal("zły numer zadania przeszedł")
	}
	r.lines = []string{"@@status", `{"status":"stopped","exitstatus":"OK"}`, "", "@@log", `[{"n":1,"t":"TASK OK"}]`, "", "@@end"}
	res, err := a.PbsTask(`UPID:pbs:1:2:3:4:syncjob:self\x3aoff:root@pam:`)
	if err != nil || res["status"] == nil || !strings.Contains(r.cmds[len(r.cmds)-1], `\x3aoff`) {
		t.Fatalf("log zadania: %v %v", err, res)
	}
}

func TestBackupLiveViewer(t *testing.T) {
	a := viewerApp(t)
	a.ctx = context.Background()
	FakeAPI = func(method, path string, form url.Values) (json.RawMessage, error) {
		switch {
		case strings.Contains(path, "source=active"):
			return json.RawMessage(`[{"upid":"UPID:pve1:0001:0002:6B2F94C5:vzdump::root@pam:","starttime":5}]`), nil
		case strings.HasSuffix(path, "/status"):
			return json.RawMessage(`{"status":"stopped","exitstatus":"job errors","starttime":5}`), nil
		case strings.Contains(path, "/log"):
			return json.RawMessage(`[{"n":1,"t":"INFO: starting new backup job: vzdump 101 102 --mailto admin@dom.example"},{"n":2,"t":"INFO: Starting Backup of VM 101 (lxc)"},{"n":3,"t":"ERROR: Backup of VM 101 failed - connection to 10.1.2.3 refused"}]`), nil
		}
		return json.RawMessage("null"), nil
	}
	defer func() { FakeAPI = nil }()
	full, err := a.BackupLive("", true)
	if err != nil || full == nil || len(full.Lines) != 3 || len(full.Queue) != 2 || full.Queue[0].State != "err" || full.Ok || full.Running {
		t.Fatalf("administrator: %v %+v", err, full)
	}
	v, err := a.View("backupLive", "", 0, "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(v)
	if m := reLeak.FindString(string(b)); m != "" || strings.Contains(string(b), "UPID") || strings.Contains(string(b), "INFO") || !strings.Contains(string(b), `"state":"err"`) {
		t.Fatalf("podgląd widzi %q: %s", m, b)
	}
}

func TestPbsRun(t *testing.T) {
	t.Setenv("BALDUR_HOME", t.TempDir())
	r := &scriptRunner{lines: []string{`"UPID:pbs:0001:0002:0003:6B2F94C5:verificationjob:nas\\x3av-1:root@pam:"`}}
	cfg := config.Defaults()
	cfg.Pbs = "root@pbs"
	a := New(cfg, false, r, func() {})
	defer a.Close()
	for _, bad := range [][2]string{{"verify", "x; reboot"}, {"verify", ""}, {"gc", "a/b"}, {"sync", "../../x"}, {"datastore", "nas"}, {"prune", "a b"}} {
		if _, err := a.PbsRun(bad[0], bad[1]); err == nil {
			t.Fatalf("powinno odmówić: %v", bad)
		}
	}
	if len(r.cmds) != 0 {
		t.Fatalf("odrzucone polecenia poszły na serwer: %v", r.cmds)
	}
	u, err := a.PbsRun("verify", "v-1a2b3c4d-5e6f")
	if err != nil || !strings.HasPrefix(u, "UPID:pbs:") || !strings.HasSuffix(u, "root@pam:") || !rePbsUPID.MatchString(u) {
		t.Fatalf("weryfikacja: %q %v", u, err)
	}
	if u != `UPID:pbs:0001:0002:0003:6B2F94C5:verificationjob:nas\x3av-1:root@pam:` { // JSON podwaja ukośniki; z podwojonymi PBS nie zna zadania
		t.Fatalf("numer zadania po odczytaniu JSON-a: %q", u)
	}
	if c := r.cmds[0]; !strings.Contains(c, "api create") || !strings.Contains(c, "/admin/verify/v-1a2b3c4d-5e6f/run") {
		t.Fatalf("polecenie: %s", c)
	}
	if _, err = a.PbsRun("gc", "nas"); err != nil || !strings.Contains(r.cmds[1], "/admin/datastore/nas/gc") {
		t.Fatalf("zwalnianie miejsca: %v %v", err, r.cmds)
	}
	r.lines = []string{"Error: no such job"}
	if _, err = a.PbsRun("sync", "s-1"); err == nil || !strings.Contains(err.Error(), "no such job") {
		t.Fatalf("błąd serwera ma dojść do użytkownika: %v", err)
	}
}

func TestBackupRemove(t *testing.T) {
	a, _ := newTestApp(t)
	var calls []string
	FakeAPI = func(method, path string, form url.Values) (json.RawMessage, error) {
		calls = append(calls, method+" "+path)
		return json.RawMessage("null"), nil
	}
	defer func() { FakeAPI = nil }()
	for _, v := range []string{"", "pbs:iso/x.iso", "pbs:backup/ct/102/2026-12-15T06:05:00Z", "pbs:backup/ct/101/../../x", "pbs:backup/ct/101/2026; rm", "local:vztmpl/debian-101-x"} {
		if a.BackupRemove(101, v) == nil {
			t.Fatalf("powinno odmówić: %q", v)
		}
	}
	if a.BackupRemove(5, "pbs:backup/ct/5/2026-12-15T06:05:00Z") == nil || len(calls) != 0 {
		t.Fatalf("odrzucone polecenia poszły do API: %v", calls)
	}
	if err := a.BackupRemove(101, "pbs:backup/ct/101/2026-12-15T06:05:00Z"); err != nil || len(calls) != 1 || !strings.HasPrefix(calls[0], "DELETE /nodes/") || !strings.Contains(calls[0], "/storage/pbs/content/pbs:backup%2Fct%2F101%2F2026-12-15T06:05:00Z") {
		t.Fatalf("usuwanie: %v %v", err, calls)
	}
	if err := a.BackupRemove(101, "local:backup/vzdump-lxc-101-2026_12_15-06_05_00.tar.zst"); err != nil {
		t.Fatalf("kopia w pliku: %v", err)
	}
}

func TestPbsStale(t *testing.T) {
	bad := map[string]any{"worker_type": "backup", "endtime": float64(100), "status": "unable to get shared lock - ESTALE: Stale file handle"}
	ok := map[string]any{"worker_type": "backup", "endtime": float64(90), "status": "OK"}
	other := map[string]any{"worker_type": "syncjob", "endtime": float64(120), "status": "connection error"}
	run := map[string]any{"worker_type": "backup"}
	for i, c := range []struct {
		tasks []map[string]any
		since int64
		want  bool
	}{
		{[]map[string]any{other, run, bad, ok}, 0, true}, // ostatnia skończona kopia padła na uchwycie
		{[]map[string]any{other, ok, bad}, 0, false},     // po niej była już udana
		{[]map[string]any{bad}, 100, false},              // usługa przeładowana później niż błąd
		{[]map[string]any{bad}, 99, true},
		{[]map[string]any{other}, 0, false},
	} {
		if got := pbsStale(c.tasks, c.since); got != c.want {
			t.Fatalf("przypadek %d: %v", i, got)
		}
	}
	ps := pbsProblems(map[string]any{"stale": true}, time.Now())
	if len(ps) != 1 || ps[0].Key != "pbsstale" {
		t.Fatalf("sprawa do powiadomienia: %v", ps)
	}
	// przeładowanie: jedno polecenie, a błąd serwera dochodzi do użytkownika
	t.Setenv("BALDUR_HOME", t.TempDir())
	r := &scriptRunner{}
	cfg := config.Defaults()
	cfg.Pbs = "root@pbs"
	a := New(cfg, false, r, func() {})
	defer a.Close()
	if err := a.PbsReload(); err != nil || len(r.cmds) != 1 || !strings.Contains(r.cmds[0], "systemctl reload proxmox-backup-proxy") || a.pbsReloadAt == 0 {
		t.Fatalf("przeładowanie: %v %v", err, r.cmds)
	}
}

func TestCtNets(t *testing.T) {
	lines := []string{
		`@j config {"hostname":"dwie","memory":512,"net0":"name=eth0,bridge=vmbr0,gw=192.168.50.1,hwaddr=AA:AA:AA:AA:AA:00,ip=192.168.50.9/24,tag=10,type=veth","net1":"name=eth1,bridge=vmbr1,gw=192.168.60.100,hwaddr=AA:AA:AA:AA:AA:01,ip=192.168.60.169/24,type=veth","net10":"name=eth10,bridge=vmbr7,hwaddr=AA:AA:AA:AA:AA:10,type=veth","rootfs":"a:b,size=8G"}`,
		`@j status {"status":"running"}`,
		`@j bridges [{"iface":"vmbr1"},{"iface":"vmbr0"}]`,
	}
	cur, err := parseCtOpts(101, lines)
	if err != nil || len(cur.Nets) != 2 || cur.Nets[0].N != 1 || cur.Nets[0].Gateway != "192.168.60.100" || cur.Nets[1].N != 10 || cur.Nets[1].IP != "" || !slices.Contains(cur.Bridges, "vmbr7") {
		t.Fatalf("%+v %v", cur, err)
	}
	cp := func() *CtOpts { w := *cur; w.Nets = append([]CtNet(nil), cur.Nets...); return &w }
	w := cp()
	if ch, cmds, err := ctPlan(cur, w); err != nil || len(ch) != 0 || len(cmds) != 0 {
		t.Fatalf("bez zmian: %v %v %v", ch, cmds, err)
	}
	w.Nets[0].Gateway = "" // usunięcie drugiej bramy: tylko net1, reszta wpisu bez zmian
	ch, cmds, err := ctPlan(cur, w)
	if err != nil || len(ch) != 1 || ch[0].Name != "sieć (net1)" || len(cmds) != 1 || cmds[0] != "pct set 101 --net1 'name=eth1,bridge=vmbr1,hwaddr=AA:AA:AA:AA:AA:01,ip=192.168.60.169/24,type=veth'" || strings.Contains(ch[0].Risk, "więcej niż jednej") {
		t.Fatalf("%+v %v %v", ch, cmds, err)
	}
	w = cp()
	w.Nets[0].Gateway = "192.168.60.1" // druga brama zostaje – ostrzeżenie
	if ch, _, err := ctPlan(cur, w); err != nil || len(ch) != 1 || !strings.Contains(ch[0].Risk, "więcej niż jednej") {
		t.Fatalf("%+v %v", ch, err)
	}
	w = cp()
	w.Nets[1].IP, w.Nets[1].Bridge = "dhcp", "vmbr1"
	if _, cmds, err := ctPlan(cur, w); err != nil || !strings.Contains(cmds[0], "--net10 'name=eth10,bridge=vmbr1,hwaddr=AA:AA:AA:AA:AA:10,type=veth,ip=dhcp'") {
		t.Fatalf("%v %v", cmds, err)
	}
	vl := func(n int) *int { return &n }
	if *cur.Vlan != 10 || *cur.Nets[0].Vlan != 0 {
		t.Fatalf("VLAN odczytany: %d %d", *cur.Vlan, *cur.Nets[0].Vlan)
	}
	w = cp()
	w.Vlan, w.Nets[0].Vlan = vl(0), vl(30)
	if ch, cmds, err := ctPlan(cur, w); err != nil || len(cmds) != 1 || strings.Contains(cmds[0], "tag=10") || !strings.Contains(cmds[0], "tag=30") || !strings.Contains(cmds[0], "hwaddr=AA:AA:AA:AA:AA:00") || len(ch) < 2 {
		t.Fatalf("zmiana VLAN: %v %+v %v", cmds, ch, err)
	}
	w = cp()
	w.Vlan, w.IP = nil, "192.168.50.77/24" // stara strona nie zna pola: VLAN zostaje
	if _, cmds, err := ctPlan(cur, w); err != nil || !strings.Contains(cmds[0], "tag=10") {
		t.Fatalf("VLAN zgubiony: %v %v", cmds, err)
	}
	for name, mod := range map[string]func(o *CtOpts){
		"zły VLAN":          func(o *CtOpts) { o.Nets[0].Vlan = vl(4095) },
		"brama poza siecią": func(o *CtOpts) { o.Nets[0].Gateway = "10.0.0.1" },
		"obcy bridge":       func(o *CtOpts) { o.Nets[0].Bridge = "vmbr9" },
		"zły adres":         func(o *CtOpts) { o.Nets[0].IP = "1.2.3.4; id" },
		"pusty adres":       func(o *CtOpts) { o.Nets[0].IP = "" },
	} {
		x := cp()
		mod(x)
		if _, _, err := ctPlan(cur, x); err == nil || !strings.HasPrefix(err.Error(), "net1: ") {
			t.Fatalf("%s: %v", name, err)
		}
	}
	w = cp()
	w.Nets = nil // stary klient bez listy kart niczego nie zmienia
	if ch, _, err := ctPlan(cur, w); err != nil || len(ch) != 0 {
		t.Fatalf("%v %v", ch, err)
	}
}

func TestWatchSeen(t *testing.T) {
	t.Setenv("BALDUR_HOME", t.TempDir())
	mk := func() *App { return New(config.Defaults(), false, &scriptRunner{}, func() {}) }
	a := mk()
	a.noteProblems("pve", []Problem{{Key: "vz:102:5", Text: "kopia nieudana: web", At: 6}, {Key: "vz:101:7", Text: "kopia nieudana: db", At: 8}})
	if err := a.WatchSeen("vz:102:5"); err != nil {
		t.Fatal(err)
	}
	if a.WatchSeen("nie ma") == nil {
		t.Fatal("nieznana sprawa przeszła")
	}
	if d := a.dueProblems(time.Now()); len(d) != 1 || d[0].Key != "vz:101:7" {
		t.Fatalf("%+v", d)
	}
	a.Close()
	b := mk() // po restarcie dalej widziane, a nowe niepowodzenie tej samej maszyny liczy się od nowa
	defer b.Close()
	b.noteProblems("pve", []Problem{{Key: "vz:102:5", Text: "x"}, {Key: "vz:102:9", Text: "y"}})
	b.mu.Lock()
	st, v := b.watchStateLocked(true), b.watchStateLocked(false)
	b.mu.Unlock()
	if l := st["list"].([]Problem); st["pve"] != 1 || len(l) != 1 || l[0].Key != "vz:102:9" || l[0].Src != "pve" {
		t.Fatalf("%+v", st)
	}
	if v["list"].([]Problem)[0].Key != "" {
		t.Fatal("podgląd dostał klucz")
	}
}

func TestBackupNames(t *testing.T) {
	a, _ := newTestApp(t)
	var puts []string
	FakeAPI = func(method, path string, form url.Values) (json.RawMessage, error) {
		if method == "PUT" {
			puts = append(puts, path+" "+form.Get("storage")+" "+form.Get("notes-template"))
		}
		return json.RawMessage(`[{"id":"backup-a1","storage":"pbs"},{"id":"backup-b2","notes-template":"moje"},{"id":"backup-c3","storage":"nas","notes-template":""}]`), nil
	}
	defer func() { FakeAPI = nil }()
	n, err := a.BackupNames()
	if err != nil || n != 2 || len(puts) != 2 || puts[0] != "/cluster/backup/backup-a1 pbs {{guestname}} {{vmid}}" || !strings.Contains(puts[1], "backup-c3 nas ") {
		t.Fatalf("%d %v %q", n, err, puts)
	}
}
