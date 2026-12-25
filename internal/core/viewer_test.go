package core

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/blaoyne/baldur/internal/config"
)

// Stan z adresem, użytkownikiem, kluczem, ścieżką albo logiem w każdym polu, w którym mogą się zdarzyć.
func viewerApp(t *testing.T) *App {
	t.Helper()
	const sec = "TAJNE admin@10.9.8.7 /root/sekret SHA256:abc"
	a := &App{Mode: "web", cfg: config.Config{Pve: "root@pve1.dom.example", Pbs: "root@10.9.8.6", Extra: "admin@10.9.8.7:2222,root@pve1.inna.example",
		PveToken: "TAJNE", NtfyToken: "TAJNE", PushToken: "TAJNE", PveAPI: "https://10.9.8.7:8006", PvePin: "TAJNE", Services: "TAJNE=https://x"},
		status: map[string]*HostStatus{
			"root@pve1.dom.example": {Target: "root@pve1.dom.example", Kind: "PVE", Kv: map[string]string{"hostname": "pve1", "mem": "1 1", "nowePole": sec}},
			"root@10.9.8.6":         {Target: "root@10.9.8.6", Kind: "PBS", Kv: map[string]string{"hostname": "pbs1"}, Err: sec},
		},
		last: []*Machine{
			{Key: MachineKey("CT", "root@pve1.dom.example", "101"), Kind: "CT", Target: "root@pve1.dom.example", ID: "101", Name: "web", Errors: []string{sec}, Warn: []string{sec}, LogPath: sec, Snapshot: sec},
			{Key: MachineKey("PBS", "root@10.9.8.6", "0"), Kind: "PBS", Target: "root@10.9.8.6", Name: "pbs1"},
		},
		job: &Job{ID: 7, Kind: "upgrade", Title: "Aktualizacja", Result: sec, Lines: []string{sec}, LogFile: sec,
			Queue: []*QItem{{Key: MachineKey("CT", "root@pve1.dom.example", "101"), Kind: "CT", Name: "web", Note: sec, Log: []string{sec}, Steps: []Step{{Text: sec}}}}},
	}
	return a
}

var reLeak = regexp.MustCompile(`TAJNE|@|\b\d+\.\d+\.\d+\.\d+\b|/root|SHA256|/var/lib|dom\.example`)

func TestStateView(t *testing.T) {
	a := viewerApp(t)
	b := a.StateView()
	if m := reLeak.FindString(string(b)); m != "" {
		t.Fatalf("w stanie podglądu jest %q: %s", m, b)
	}
	var st struct {
		Role    string
		API     bool
		Targets []string
		Last    []struct{ Key, Target string }
		Cfg     map[string]string
		Job     struct {
			Queue []struct{ Key string }
		}
	}
	if err := json.Unmarshal(b, &st); err != nil {
		t.Fatal(err)
	}
	if st.Role != "podglad" || !st.API || strings.Join(st.Targets, " ") != "pve1 pbs1 host pve1-2" {
		t.Fatalf("%+v", st)
	}
	if len(st.Last) != 2 || st.Last[0].Target != "pve1" || st.Cfg["Pve"] != "pve1" || st.Job.Queue[0].Key != st.Last[0].Key {
		t.Fatalf("nazwy się nie zgadzają: %+v", st)
	}
	// klucz i przygotowanie hosta: nawet tytuł zawiera adres
	a.job.Kind, a.job.Title = "key", "Klucz dla admin@10.9.8.7"
	if m := reLeak.FindString(string(a.StateView())); m != "" {
		t.Fatal(m)
	}
}

func TestViewRefuses(t *testing.T) {
	a := viewerApp(t)
	for _, m := range []string{"", "check", "upgrade", "saveConfig", "guestAction", "task", "logs", "readLog", "speedRun", "latestRelease", "GETSTATE"} {
		if _, err := a.View(m, "", 0, "", "", ""); !errors.Is(err, ErrViewOnly) {
			t.Fatalf("%q: %v", m, err)
		}
	}
}

func TestViewParts(t *testing.T) {
	raw := func(s string) json.RawMessage { return json.RawMessage(s) }
	g := viewGuest(map[string]any{
		"tasks":   raw(`[{"upid":"UPID:x:root@pam:","user":"root@pam","type":"vzdump","status":"OK","starttime":5}]`),
		"network": raw(`[{"address":"10.9.8.7"}]`), "nowe": "TAJNE", "status": raw(`{"status":"running","args":"TAJNE"}`),
		"node": raw(`{"kversion":"6.8","adres":"TAJNE"}`), "errors": map[string]string{"backups": "TAJNE"},
	})
	b, _ := json.Marshal(g)
	if reLeak.Match(b) || !strings.Contains(string(b), "vzdump") || !strings.Contains(string(b), "running") || !strings.Contains(string(b), "6.8") {
		t.Fatalf("%s", b)
	}
	s := viewSpeed(map[string]any{"hist": []*SpeedResult{{Down: 5e6, ISP: "TAJNE", URL: "https://TAJNE", Probe: "TAJNE", CurlD: "TAJNE", Err: "TAJNE"}}, "running": "", "phase": ""})
	b, _ = json.Marshal(s)
	if reLeak.Match(b) || !strings.Contains(string(b), "5000000") {
		t.Fatalf("%s", b)
	}
}
