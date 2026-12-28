package core

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"testing"
)

func TestBackupForm(t *testing.T) {
	p := func(s string) *string { return &s }
	yes := true
	ok := []struct {
		j    BackupJob
		want string
	}{
		{BackupJob{ID: "backup-a1", Enabled: &yes}, "enabled=1"},
		{BackupJob{ID: "backup-a1", Schedule: p(" mon..fri   02:30 ")}, "schedule=mon..fri+02%3A30"},
		{BackupJob{ID: "backup-a1", Sel: "pick", Vmids: []int{101, 102, 101}}, "all=0&delete=exclude%2Cpool&vmid=101%2C102"},
		{BackupJob{ID: "backup-a1", Sel: "all"}, "all=1&delete=vmid%2Cexclude%2Cpool"},
		{BackupJob{ID: "backup-a1", Sel: "except", Vmids: []int{9000}}, "all=1&delete=vmid%2Cpool&exclude=9000"},
		{BackupJob{ID: "backup-a1", Prune: map[string]string{"keep-last": "14", "keep-daily": " 7 ", "keep-weekly": ""}}, "prune-backups=keep-last%3D14%2Ckeep-daily%3D7"},
		{BackupJob{ID: "backup-a1", Prune: map[string]string{}}, "delete=prune-backups"},
		{BackupJob{ID: "backup-a1", Storage: p("pbs"), Mode: p("stop"), Compress: p("zstd")}, "compress=zstd&mode=stop&storage=pbs"},
	}
	for _, c := range ok {
		f, err := backupForm(c.j)
		if err != nil || f.Encode() != c.want {
			t.Errorf("%+v → %q, %v; chcę %q", c.j, f.Encode(), err, c.want)
		}
	}
	bad := []BackupJob{
		{ID: "backup-a1"},
		{ID: "a b", Enabled: &yes}, {ID: "x; reboot", Enabled: &yes}, {ID: "../nodes", Enabled: &yes}, {ID: "", Enabled: &yes},
		{ID: "a", Schedule: p("01:00; reboot")}, {ID: "a", Schedule: p("$(id)")}, {ID: "a", Schedule: p("`id`")}, {ID: "a", Schedule: p("")}, {ID: "a", Schedule: p("-- 1")},
		{ID: "a", Sel: "pick"}, {ID: "a", Sel: "pick", Vmids: []int{5}}, {ID: "a", Sel: "pula"}, {ID: "a", Sel: "except"},
		{ID: "a", Storage: p("pbs --all 1")}, {ID: "a", Mode: p("fast")}, {ID: "a", Compress: p("xz")},
		{ID: "a", Prune: map[string]string{"keep-last": "-1"}}, {ID: "a", Prune: map[string]string{"keep-last": "1,keep-all=1"}}, {ID: "a", Prune: map[string]string{"remove": "1"}},
	}
	for _, j := range bad {
		if f, err := backupForm(j); err == nil {
			t.Errorf("przyjęto %+v → %s", j, f.Encode())
		}
	}
	// polecenie dla pvesh: każda wartość w cudzysłowie, nic nie wycieka do powłoki
	f, _ := backupForm(BackupJob{ID: "backup-a1", Schedule: p("*-*-01 04:00")})
	if s := shq(f.Get("schedule")); !strings.HasPrefix(s, "'") {
		t.Fatal(s)
	}
}

func TestBackupAPI(t *testing.T) {
	var put, post url.Values
	FakeAPI = func(method, path string, form url.Values) (json.RawMessage, error) {
		p, _, _ := strings.Cut(path, "?")
		switch {
		case method == "PUT":
			put = form
			return json.RawMessage(`null`), nil
		case method == "POST" && strings.HasSuffix(p, "/vzdump"):
			post = form
			return json.RawMessage(`"UPID:pve1:1:1:1:vzdump::root@pam:"`), nil
		case p == "/cluster/backup/backup-a1":
			return json.RawMessage(`{"id":"backup-a1","enabled":1,"schedule":"01:01","all":0,"vmid":"101,102","storage":"pbs","mode":"snapshot","prune-backups":"keep-last=3","mailto":"ktos@example.com","next-run":5,"node":"pve1"}`), nil
		case p == "/cluster/backup":
			return json.RawMessage(`[{"id":"backup-a1","enabled":1,"schedule":"01:01","vmid":"101","storage":"pbs","mailto":"ktos@example.com"}]`), nil
		case strings.HasSuffix(p, "/storage"):
			return json.RawMessage(`[{"storage":"pbs","type":"pbs","active":1,"used":5,"total":10,"server":"10.9.8.7","username":"root@pam"}]`), nil
		case strings.HasSuffix(p, "/content"):
			return json.RawMessage(`[{"vmid":"101","ctime":50,"size":7,"verification":{"state":"ok"}},{"vmid":101,"ctime":90,"size":9},{"vmid":101,"ctime":99,"size":0},{"vmid":102,"ctime":10,"size":1}]`), nil
		case strings.HasSuffix(p, "/tasks"):
			return json.RawMessage(`[{"type":"vzdump","id":"101","status":"OK","starttime":1,"endtime":2,"user":"root@pam","upid":"UPID:x:root@pam:"}]`), nil
		}
		return json.RawMessage(`[]`), nil
	}
	defer func() { FakeAPI = nil }()
	a := &App{ctx: context.Background()}
	// do przeglądarki nie idą adresy e-mail, użytkownicy ani adres serwera kopii
	for _, part := range []string{"plan", "copies"} {
		m, err := a.View("backupInfo", "", 0, "", part, "")
		b, _ := json.Marshal(m)
		if err != nil || reLeak.Match(b) {
			t.Fatalf("%s: %v %s", part, err, b)
		}
		if part == "copies" && !strings.Contains(string(b), `"101":{"last":90,"size":9,"count":2,"verified":""`) {
			t.Fatalf("%s", b)
		}
	}
	on := false
	if err := a.BackupSave(BackupJob{ID: "backup-a1", Enabled: &on}); err != nil || put.Encode() != "enabled=0" {
		t.Fatal(err, put)
	}
	// „Uruchom teraz” bierze maszyny i ustawienia z zadania, bez harmonogramu i pól samego zadania
	if _, _, err := a.BackupRun("backup-a1"); err != nil || post.Encode() != "mailto=ktos%40example.com&mode=snapshot&notes-template=%7B%7Bguestname%7D%7D+%7B%7Bvmid%7D%7D&prune-backups=keep-last%3D3&storage=pbs&vmid=101%2C102" {
		t.Fatal(err, post.Encode())
	}
	if _, _, err := a.BackupRun("../x"); err == nil {
		t.Fatal("złe id")
	}
	// token bez prawa do magazynu: kopia rusza bez reguł przechowywania i mówi o tym
	old := FakeAPI
	FakeAPI = func(method, path string, form url.Values) (json.RawMessage, error) {
		if method == "POST" && form.Get("prune-backups") != "" {
			return nil, errors.New("token nie ma uprawnień do tego (403): Permission check failed (/storage/pbs, Datastore.Allocate)")
		}
		return old(method, path, form)
	}
	if _, note, err := a.BackupRun("backup-a1"); err != nil || note == "" || post.Get("prune-backups") != "" || post.Get("vmid") != "101,102" {
		t.Fatal(err, note, post.Encode())
	}
}
