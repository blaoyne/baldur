package core

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackupPurge(t *testing.T) {
	list := `{"version":3,"ids":{"101":{"node":"a","type":"lxc"}}}`
	r := &localRun{pct: func(c string) (int, string) {
		if strings.Contains(c, ".vmlist") {
			return 0, list
		}
		return -1, ""
	}}
	a := testApp(t, r)
	var calls []string
	FakeAPI = func(method, path string, form url.Values) (json.RawMessage, error) {
		calls = append(calls, method+" "+path+" "+form.Encode())
		return json.RawMessage("null"), nil
	}
	defer func() { FakeAPI = nil }()
	v := func(id string) string { return "pbs:backup/ct/" + id + "/2026-12-15T06:05:00Z" }
	if _, err := a.BackupPurge(101, []string{v("101")}); err == nil || !strings.Contains(err.Error(), "istnieje") {
		t.Fatalf("istniejąca maszyna: %v", err)
	}
	if _, err := a.BackupPurge(104, []string{v("104"), v("105")}); err == nil {
		t.Fatal("cudza kopia na liście")
	}
	list = "cat: /etc/pve/.vmlist: No such file"
	if _, err := a.BackupPurge(104, []string{v("104")}); err == nil {
		t.Fatal("bez listy maszyn nie wolno usuwać")
	}
	if len(calls) != 0 {
		t.Fatalf("odmowa, a poszło: %v", calls)
	}
	list = `{"version":3,"ids":{"101":{}}}`
	if m, err := a.BackupPurge(104, []string{v("104")}); err != nil || m["n"] != 1 || len(calls) != 1 || !strings.HasPrefix(calls[0], "DELETE ") {
		t.Fatalf("%v %v %v", m, err, calls)
	}
	if err := a.BackupProtect(104, v("104"), true); err != nil || !strings.HasPrefix(calls[1], "PUT ") || !strings.HasSuffix(calls[1], " protected=1") {
		t.Fatalf("ochrona: %v %v", err, calls)
	}
	if a.BackupProtect(105, v("104"), true) == nil {
		t.Fatal("ochrona cudzej kopii")
	}
}

// usunięty kontener wraca pod swój numer, z dawnym MAC-iem
func TestRestoreGoneSameID(t *testing.T) {
	a, r, d := restoreEnv(t)
	req := RestoreReq{ID: 105, Volid: vol105, NewID: 105, Name: "git", Storage: "lvm"}
	if a.Restore(req) == nil {
		t.Fatal("kontener istnieje, a numer ten sam")
	}
	_ = os.Remove(filepath.Join(d, "etc", "lxc", "105.conf"))
	if err := a.Restore(req); err != nil {
		t.Fatal(err)
	}
	if j := doneJob(t, a); !j.Ok {
		t.Fatalf("%+v", j)
	}
	l := r.calls(d)
	if !strings.Contains(l, "pct restore 105 "+vol105+" --storage lvm --hostname git --onboot 0") || strings.Contains(l, "--unique") || !strings.Contains(l, "link_down=1") {
		t.Fatal(l)
	}
}
