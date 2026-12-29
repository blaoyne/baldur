package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Konto tylko do podglądu dostaje osobno zbudowany stan: wymienione jest to, co wolno pokazać. Nowe pole w Baldurze
// nie trafi tu samo – trzeba je dopisać. Adresy SSH (root@…) zamieniane są na nazwy maszyn.

// ErrViewOnly – polecenie spoza listy podglądu
var ErrViewOnly = errors.New("view only")

const viewErr = "szczegóły widzi administrator"

// viewAliasLocked – cel SSH → sama nazwa maszyny (bez powtórek)
func (a *App) viewAliasLocked() map[string]string {
	out, used := map[string]string{}, map[string]bool{}
	for _, t := range a.cfg.Targets() {
		name := ""
		if s := a.status[t]; s != nil {
			name = s.Kv["hostname"]
		}
		if name == "" {
			name = t[strings.LastIndex(t, "@")+1:]
			if h, _, ok := strings.Cut(name, ":"); ok {
				name = h
			}
			if reIPv4.MatchString(name) {
				name = "host"
			}
		}
		name, _, _ = strings.Cut(name, ".")
		n := name
		for i := 2; used[n]; i++ {
			n = fmt.Sprintf("%s-%d", name, i)
		}
		used[n] = true
		out[t] = n
	}
	return out
}

func viewMachines(l []*Machine, al map[string]string) []map[string]any {
	out := []map[string]any{}
	for _, m := range l {
		errs := []string{}
		if len(m.Errors) > 0 {
			errs = append(errs, viewErr)
		}
		pk, rm := m.Packages, m.Removes
		if pk == nil {
			pk = []Pkg{}
		}
		host, _, _ := strings.Cut(m.Hostname, ".")
		out = append(out, map[string]any{"key": MachineKey(m.Kind, al[m.Target], m.ID), "target": al[m.Target], "kind": m.Kind, "id": m.ID,
			"name": m.Name, "os": m.Os, "product": m.Product, "count": m.Count, "security": m.Security, "packages": pk, "removes": rm,
			"reboot": m.Reboot, "skipped": m.Skipped, "errors": errs, "warn": []string{}, "upgraded": m.Upgraded, "snapshot": "",
			"hostname": host, "failed": m.Failed, "logPath": ""})
	}
	return out
}

var viewKv = []string{"os", "product", "uptime", "load", "cpus", "mem", "disk", "kernel", "reboot", "lastapt", "pending", "security", "aptage", "pbstasks"}

// StateView – stan dla konta tylko do podglądu
func (a *App) StateView() json.RawMessage {
	a.mu.Lock()
	defer a.mu.Unlock()
	al := a.viewAliasLocked()
	targets, sts := []string{}, []map[string]any{}
	for _, t := range a.cfg.Targets() {
		targets = append(targets, al[t])
		s := a.status[t]
		if s == nil {
			continue
		}
		kv := map[string]string{"hostname": al[t]}
		for _, k := range viewKv {
			if v, ok := s.Kv[k]; ok {
				kv[k] = v
			}
		}
		e := ""
		if s.Err != "" {
			e = "brak połączenia"
		}
		sts = append(sts, map[string]any{"target": al[t], "kind": s.Kind, "kv": kv, "res": s.Res, "stor": s.Stor, "ds": s.Ds, "temps": s.Temps,
			"stale": s.Stale, "err": e, "rttMs": s.RttMs, "at": s.At})
	}
	var job any
	if j := a.job; j != nil && j.Kind != "key" && j.Kind != "prepare" {
		q := []map[string]any{}
		for _, x := range j.Queue {
			_, rest, _ := strings.Cut(x.Key, "|")
			t, id, _ := strings.Cut(rest, "|")
			q = append(q, map[string]any{"key": MachineKey(x.Kind, al[t], id), "kind": x.Kind, "id": x.ID, "name": x.Name, "state": x.State, "note": "",
				"steps": []Step{}, "log": []string{}, "started": x.Started, "finished": x.Finished, "count": x.Count})
		}
		res := ""
		if !j.Running && !j.Ok {
			res = viewErr
		}
		job = map[string]any{"id": j.ID, "kind": j.Kind, "title": j.Title, "running": j.Running, "started": j.Started, "finished": j.Finished,
			"queue": q, "lines": []string{}, "stop": j.Stop, "result": res, "ok": j.Ok, "logFile": "", "sched": j.Sched, "old": j.Old}
	}
	// adresy usług bez adresów: konto podglądu widzi, ile ich jest i czy odpowiadają, ale nie zna domen
	svcs := []map[string]any{}
	for i, s := range a.servicesLocked() {
		n := strconv.Itoa(i + 1)
		svcs = append(svcs, map[string]any{"url": "#" + n, "name": n, "machine": s.Machine, "ok": s.OK, "code": s.Code, "ms": s.Ms, "certEnd": s.CertEnd, "at": s.At})
	}
	certs := certsOf(a.servicesLocked(), time.Now())
	for i := range certs {
		certs[i].Name = "#" + strconv.Itoa(i+1)
	}
	vms := []map[string]any{}
	for _, v := range a.vms {
		vms = append(vms, map[string]any{"id": v.ID, "name": v.Name})
	}
	running := a.speed.running
	for t, n := range al {
		if running == "host:"+t {
			running = "host:" + n
		}
	}
	c := a.cfg
	htags := map[string]string{}
	for t, l := range a.hostTagsLocked() {
		htags[al[t]] = l
	}
	extra := []string{}
	for _, t := range a.cfg.Targets() {
		if t != c.Pve && t != c.Pbs {
			extra = append(extra, al[t])
		}
	}
	b, err := json.Marshal(map[string]any{
		"role": "podglad", "api": c.PveToken != "", "version": Version, "mode": a.Mode, "repo": Repo, "firstRun": false, "demoAPI": FakeAPI != nil,
		"cfg": map[string]string{"Pve": al[c.Pve], "Pbs": al[c.Pbs], "Extra": strings.Join(extra, ","), "Exclude": "", "Snapshot": c.Snapshot, "Autoremove": c.Autoremove,
			"Layout": c.Layout, "SchedOn": c.SchedOn, "SchedAt": c.SchedAt, "BackupSto": c.BackupSto, "TimeZone": c.TimeZone, "Lang": c.Lang},
		"last": viewMachines(a.last, al), "vms": vms, "lastTime": a.lastTime, "status": sts, "statusTime": a.stTime, "refreshing": a.refresh,
		"targets": targets, "hostTags": htags, "job": job, "svc": map[string]any{"list": svcs, "certs": certs, "at": a.svc.at, "busy": a.svc.busy, "warnDays": CertWarnDays},
		"speed": map[string]any{"running": running, "started": a.speed.started}, "bkWarn": a.watchStateLocked(false),
		"busyT": map[string]any{}, "terms": []any{}, "shell": false, "disk": map[string]any{"running": ""}, "keyOk": map[string]any{}, "hostKeys": map[string]any{},
		"self": map[string]any{"can": false}, "selfHost": selfHost(), "cfgFile": "", "logDir": "", "sshDir": "", "pubKey": "", "apiURL": "",
		"tz": localTZ().String(), "serverTZ": "", "serverTime": "",
	})
	if err != nil {
		return json.RawMessage(`{"error":"stan"}`)
	}
	return a.scrubLocked(b, al)
}

// scrubLocked – siatka bezpieczeństwa: cel SSH, który mimo wszystko trafił do jakiegoś tekstu, też staje się nazwą
func (a *App) scrubLocked(b []byte, al map[string]string) []byte {
	var full, host []string
	for t, n := range al {
		if strings.ContainsAny(t, "@.:") {
			full = append(full, t, n)
		}
		if h := t[strings.LastIndex(t, "@")+1:]; strings.ContainsAny(h, ".:") {
			host = append(host, h, n)
		}
	}
	return []byte(strings.NewReplacer(append(full, host...)...).Replace(string(b)))
}

// View – wszystkie polecenia konta tylko do podglądu; nic tutaj niczego nie uruchamia ani nie zapisuje.
// Szczegóły błędów (adresy, ścieżki) zostają dla administratora.
func (a *App) View(method, kind string, id int, rng, part, target string) (any, error) {
	hide := func(v any, err error) (any, error) {
		if err != nil {
			return nil, errors.New("nie udało się pobrać danych")
		}
		b, err := json.Marshal(v)
		if err != nil {
			return nil, errors.New("nie udało się pobrać danych")
		}
		a.mu.Lock()
		defer a.mu.Unlock()
		return json.RawMessage(a.scrubLocked(b, a.viewAliasLocked())), nil
	}
	switch method {
	case "getState":
		return a.StateView(), nil
	case "monitor":
		return hide(a.Monitor(kind == "wan"))
	case "guest":
		m, err := a.Guest(kind, id, rng, part)
		if err != nil {
			return hide(nil, err)
		}
		return hide(viewGuest(m), nil)
	case "wanGet":
		return hide(a.WanGet(rng))
	case "backupInfo":
		m, err := a.BackupInfo(part)
		if l, ok := m["tasks"].([]map[string]any); ok {
			for _, x := range l {
				delete(x, "upid") // bez logów przebiegu
			}
		}
		return hide(m, err)
	case "backupLive":
		return hide(a.BackupLive("", false))
	case "smart", "diskTemps":
		a.mu.Lock()
		for t, n := range a.viewAliasLocked() {
			if target == "host:"+n {
				target = "host:" + t
				break
			}
		}
		a.mu.Unlock()
		if method == "diskTemps" {
			return hide(a.DiskTemps(target, rng))
		}
		r, err := a.Smart(target, false)
		if err != nil {
			return hide(nil, err)
		}
		return hide(viewSmart(r), nil)
	case "pbsHist":
		return hide(a.PbsHist(rng))
	case "pbsInfo":
		return hide(a.PbsInfo(false))
	case "history":
		return hide(a.History(), nil)
	case "apps":
		a.mu.Lock()
		for t, n := range a.viewAliasLocked() {
			if target == "host:"+n {
				target = "host:" + t
				break
			}
		}
		a.mu.Unlock()
		r, err := a.Apps(target)
		if err != nil {
			return hide(nil, err)
		}
		return hide(viewApps(r), nil)
	case "speedGet":
		a.mu.Lock()
		for t, n := range a.viewAliasLocked() {
			if target == "host:"+n {
				target = "host:" + t
				break
			}
		}
		a.mu.Unlock()
		m, err := a.SpeedGet(target)
		if err != nil {
			return hide(nil, err)
		}
		return hide(viewSpeed(m), nil)
	}
	return nil, ErrViewOnly
}

// viewGuest – karta maszyny bez adresów i kart sieciowych hosta; w zadaniach bez nazw użytkowników
func viewGuest(m map[string]any) map[string]any {
	out := map[string]any{}
	for _, k := range []string{"rrd", "peak"} {
		if v, ok := m[k]; ok {
			out[k] = v
		}
	}
	pick := func(v any, keys ...string) any {
		raw, _ := v.(json.RawMessage)
		var l []map[string]any
		if json.Unmarshal(raw, &l) != nil {
			return []any{}
		}
		for _, x := range l {
			for k := range x {
				if !slices.Contains(keys, k) {
					delete(x, k)
				}
			}
		}
		return l
	}
	for name, keys := range map[string][]string{
		"tasks":     {"type", "id", "status", "starttime", "endtime"},
		"snapshots": {"name", "description", "snaptime"},
		"backups":   {"volid", "ctime", "size", "verification", "protected", "notes"},
		"storage":   {"storage", "type", "active", "used", "total"},
		"jobs":      {"id", "enabled", "schedule", "next-run", "storage", "all", "vmid", "exclude", "pool", "prune-backups"},
		"notbacked": {"vmid", "type", "name"},
	} {
		if v, ok := m[name]; ok {
			out[name] = pick(v, keys...)
		}
	}
	if raw, ok := m["node"].(json.RawMessage); ok {
		var n map[string]any
		if json.Unmarshal(raw, &n) == nil {
			for k := range n {
				if !slices.Contains([]string{"cpuinfo", "kversion", "pveversion", "boot-info", "swap", "ksm", "loadavg", "wait", "memory", "rootfs"}, k) {
					delete(n, k)
				}
			}
			out["node"] = n
		}
	}
	if raw, ok := m["status"].(json.RawMessage); ok {
		var s struct {
			Status string `json:"status"`
		}
		_ = json.Unmarshal(raw, &s)
		out["status"] = s
	}
	errs := map[string]string{}
	if e, ok := m["errors"].(map[string]string); ok {
		for k := range e {
			errs[k] = "brak danych"
		}
	}
	out["errors"] = errs
	return out
}

// viewSpeed – same wyniki: bez dostawcy, linku do speedtest.net (pokazuje publiczny adres) i szczegółów prób
func viewSpeed(m map[string]any) map[string]any {
	res := func(r *SpeedResult) map[string]any {
		e := ""
		if r.Err != "" {
			e = "pomiar się nie udał"
		}
		return map[string]any{"at": r.At, "down": r.Down, "up": r.Up, "rtt": r.RTT, "ds": r.DS, "us": r.US, "ookla": r.Ookla, "server": r.Server, "prog": r.Prog, "err": e}
	}
	h := []map[string]any{}
	if l, ok := m["hist"].([]*SpeedResult); ok {
		for _, r := range l {
			h = append(h, res(r))
		}
	}
	out := map[string]any{"hist": h, "running": m["running"], "phase": m["phase"]}
	if l, ok := m["live"].(*SpeedResult); ok && l != nil {
		out["live"] = res(l)
	}
	return out
}
