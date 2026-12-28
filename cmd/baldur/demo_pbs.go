package main

import (
	"encoding/json"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// demoStale – próba rozpoznawania błędu ESTALE (BALDUR_DEMO_STALE=1); gaśnie po przeładowaniu usługi
var demoStale = os.Getenv("BALDUR_DEMO_STALE") == "1"

// demoPBS – udawany serwer kopii: jedna synchronizacja poza dom kończy się błędem, reszta jest w porządku
func demoPBS(cmd string, out func(string)) {
	now := time.Now().Unix()
	day := now - now%86400
	sec := func(name string, v any) {
		b, _ := json.Marshal(v)
		out("@@" + name)
		out(string(b))
		out("")
	}
	up := func(typ, id string, t int64) string {
		return "UPID:pbs:00000301:00000A5D:00000001:" + strings.ToUpper(strings.TrimLeft(time.Unix(t, 0).UTC().Format("20060102"), "0")) + ":" + typ + ":" + id + ":root@pam:"
	}
	if strings.Contains(cmd, "systemctl reload") {
		demoStale = false
		return
	}
	if strings.Contains(cmd, "proxmox-backup-manager") && strings.Contains(cmd, "update") {
		if m := reDemoSch.FindStringSubmatch(cmd); m != nil {
			demoSch[m[1]] = strings.Trim(strings.ReplaceAll(m[2], `'\''`, ""), "'")
		}
		return
	}
	if strings.Contains(cmd, "api create") {
		typ := "verificationjob"
		if strings.Contains(cmd, "/admin/sync/") {
			typ = "syncjob"
		}
		if strings.Contains(cmd, "/verify") {
			demoVerAt, demoVerStop, demoVerID = time.Now(), false, ""
			if m := reDemoVer.FindStringSubmatch(cmd); m != nil {
				demoVerID = "/" + m[1] + "/"
			}
		}
		out(`"` + up(typ, "run", now) + `"`)
		return
	}
	if strings.Contains(cmd, "/nodes/localhost/rrd") {
		step := map[string]int64{"hour": 60, "day": 1800, "week": 10800, "month": 43200, "year": 604800}[strings.Fields(cmd[strings.Index(cmd, "--timeframe ")+12:])[0]]
		var l, s1, s2 []map[string]any
		for i := int64(0); i < 70; i++ {
			w := 0.5 + 0.5*math.Sin(float64(i)/6) + 0.2*math.Sin(float64(i)/2.1)
			t := now - (70-i)*step
			l = append(l, map[string]any{"time": t, "cpu": 0.03 + 0.2*w*w, "iowait": 0.02 + 0.1*w, "loadavg": 0.2 + w, "memtotal": 16500576256.0, "memused": 0.8e9 + 0.2e9*w, "swaptotal": 8589930496.0, "swapused": 12288.0, "netin": 4e6 + 40e6*w*w, "netout": 3e5 * w, "read_bytes": 90.0, "write_bytes": 7000 + 90000*w})
			s1 = append(s1, map[string]any{"time": t, "total": 3.6e12, "used": 1.86e12 + float64(i)*6e8})
			s2 = append(s2, map[string]any{"time": t, "total": 208e9, "used": 53e9 + float64(i)*2e7})
		}
		sec("node", l)
		sec("store:nas", s1)
		sec("store:backup", s1)
		sec("store:offsite", s2)
		sec("s3", []string{"offsite"})
		out("@@end")
		return
	}
	if strings.Contains(cmd, "task stop") {
		demoVerStop = true
		return
	}
	if strings.Contains(cmd, "/nodes/localhost/tasks/UPID") && strings.Contains(cmd, ":verificationjob:run:") && !demoVerAt.IsZero() {
		lg, done := demoVerify()
		st := map[string]any{"status": "running", "starttime": demoVerAt.Unix()}
		if done {
			st["status"], st["exitstatus"] = "stopped", "OK"
			if demoVerStop {
				st["exitstatus"] = "task aborted"
			}
		}
		sec("status", st)
		sec("log", lg)
		out("@@end")
		return
	}
	if strings.Contains(cmd, "/nodes/localhost/tasks/UPID") {
		bad := strings.Contains(cmd, ":syncjob:")
		st := map[string]any{"status": "stopped", "exitstatus": "OK"}
		lg := []string{"Starting datastore verify job 'nas:v-1a2b3c4d-5e6f'", "verify datastore nas", "found 11 groups", "verify group nas:ct/101 (18 snapshots)", "  verified 212.40/1100.00 MiB in 4.20 seconds, speed 50.57/261.90 MiB/s (0 errors)", "TASK OK"}
		if bad {
			st["exitstatus"] = "client error (Connect): certificate verify failed"
			lg = []string{"Starting datastore sync job 'self:offsite:nas::s-bf81b544-df7b'", "task triggered by schedule '04:44'", "sync datastore 'nas' to 'self/offsite'", "WARNING: certificate fingerprint does not match expected fingerprint!",
				"certificate validation failed - Certificate fingerprint was not confirmed.", "TASK ERROR: client error (Connect): certificate verify failed"}
		}
		var l []map[string]any
		for i, t := range lg {
			l = append(l, map[string]any{"n": i + 1, "t": t})
		}
		sec("status", st)
		sec("log", l)
		out("@@end")
		return
	}
	syncEnd := day - 86400 + 4*3600 + 44*60
	sec("stores", []map[string]any{
		{"store": "nas", "total": 3.6e12, "used": 1.9e12, "avail": 1.7e12, "estimated-full-date": now + 420*86400, "history": []int{1, 2}},
		{"store": "offsite", "total": 0, "used": 56e9, "avail": 0},
	})
	sec("sync", []map[string]any{{"id": "s-bf81b544-df7b", "store": "nas", "remote": "self", "remote-store": "offsite", "schedule": "04:44", "sync-direction": "push", "owner": "root@pam",
		"next-run": day + 86400 + 4*3600 + 44*60, "last-run-state": "client error (Connect): certificate verify failed", "last-run-endtime": syncEnd, "last-run-upid": up("syncjob", "self", syncEnd)}})
	sec("verify", []map[string]any{
		{"id": "v-1a2b3c4d-5e6f", "store": "nas", "schedule": demoSched("v-1a2b3c4d-5e6f", "06:00"), "next-run": day + 86400 + 6*3600, "last-run-state": "OK", "last-run-endtime": day + 6*3600, "last-run-upid": up("verificationjob", "nas", day+6*3600)},
		{"id": "v-9f8e7d6c-5b4a", "store": "offsite", "schedule": "*-*-01 05:00", "next-run": now + 6*86400, "last-run-state": "OK", "last-run-endtime": now - 25*86400, "last-run-upid": up("verificationjob", "offsite", now-25*86400)},
	})
	sec("prune", []map[string]any{{"id": "p-0a1b2c3d-4e5f", "store": "nas", "schedule": "02:00", "keep-daily": 7, "next-run": day + 86400 + 2*3600, "last-run-state": "OK", "last-run-endtime": day + 2*3600, "last-run-upid": up("prunejob", "nas", day+2*3600)}})
	sec("gc", []map[string]any{{"store": "nas", "schedule": "sun 03:00", "next-run": now + 2*86400, "last-run-state": "OK", "last-run-endtime": now - 5*86400, "last-run-upid": up("garbage_collection", "nas", now-5*86400)}, {"store": "offsite"}})
	sec("tasks", []map[string]any{
		{"upid": up("verificationjob", "nas", day+6*3600), "worker_type": "verificationjob", "worker_id": "nas:v-1a2b3c4d-5e6f", "starttime": day + 6*3600, "endtime": day + 6*3600 + 720, "status": "OK", "user": "root@pam"},
		{"upid": up("syncjob", "self", syncEnd+86400), "worker_type": "syncjob", "worker_id": "self:offsite:nas::s-bf81b544-df7b", "starttime": day + 4*3600 + 44*60, "endtime": day + 4*3600 + 44*60 + 1, "status": "client error (Connect): certificate verify failed", "user": "root@pam"},
		{"upid": up("prunejob", "nas", day+2*3600), "worker_type": "prunejob", "worker_id": "nas:p-0a1b2c3d-4e5f", "starttime": day + 2*3600, "endtime": day + 2*3600 + 4, "status": "OK", "user": "root@pam"},
		{"upid": up("backup", "nas", day+3660), "worker_type": "backup", "worker_id": "nas:ct/107", "starttime": day + 3660, "endtime": day + 3698, "status": "OK", "user": "root@pam!pve"},
		{"upid": up("backup", "nas", day+3661), "worker_type": "backup", "worker_id": "nas:ct/111", "starttime": day + 3705, "endtime": day + 4065, "status": "OK", "user": "root@pam!pve"},
		{"upid": up("verify_snapshot", "nas", day+1800), "worker_type": "verify_snapshot", "worker_id": "nas:ct/107/6B2F94C5", "starttime": day + 1800, "endtime": day + 1840, "status": "OK", "user": "root@pam"},
		{"upid": up("verify_group", "nas", day+1700), "worker_type": "verify_group", "worker_id": "nas:ct/112", "starttime": day + 1700, "endtime": day + 1719, "status": "OK", "user": "root@pam"},
		{"upid": up("logrotate", "", day), "worker_type": "logrotate", "worker_id": "", "starttime": day, "endtime": day, "status": "OK", "user": "root@pam"},
	})
	if demoStale {
		out("@@tasks")
		out(`[{"upid":"UPID:pbs:00000301:00000A5D:00000001:20261226:backup:nas:root@pam:","worker_type":"backup","worker_id":"nas:ct/102","starttime":` + strconv.FormatInt(now-300, 10) + `,"endtime":` + strconv.FormatInt(now-299, 10) + `,"status":"unable to get shared lock - ESTALE: Stale file handle"}]`)
		out("")
	}
	sec("cert", []map[string]any{{"filename": "proxy.pem", "subject": "CN = *.example.com", "notafter": now + 157*86400, "notbefore": now - 8*86400, "fingerprint": "99:62:83", "pem": "-----BEGIN CERTIFICATE-----"}})
	out("@@end")
}

// harmonogramy zmienione w demo: numer zadania → zapis
var (
	demoSch   = map[string]string{}
	reDemoSch = regexp.MustCompile(`update '?([A-Za-z0-9_-]+)'? --(?:gc-)?(?:schedule|delete) (.*?) 2>&1`)
)

func demoSched(id, def string) string {
	if v, ok := demoSch[id]; ok {
		if strings.HasSuffix(v, "schedule") {
			return ""
		}
		return v
	}
	return def
}

// sprawdzanie kopii na żywo: co sekundę kolejna linia
var (
	demoVerAt   time.Time
	demoVerStop bool
	demoVerID   string
	reDemoVer   = regexp.MustCompile(`--backup-id \W*(\d+)`)
)

func demoVerify() ([]map[string]any, bool) {
	lg := []string{}
	ids := []string{"ct/101/2026-12-25T00:00:12Z", "ct/101/2026-12-26T00:00:09Z", "ct/107/2026-12-26T00:04:41Z", "vm/100/2026-12-26T00:21:03Z", "ct/111/2026-12-26T00:09:15Z", "ct/112/2026-12-26T00:12:30Z"}
	if demoVerID != "" {
		k := ids[:0]
		for _, x := range ids {
			if strings.Contains(x, demoVerID) {
				k = append(k, x)
			}
		}
		ids = k
	}
	lg = append(lg, "verify group nas:ct/101 (2 snapshots)")
	for i, id := range ids {
		if i == 3 {
			lg = append(lg, "SKIPPED: verify nas:"+id+" (recently verified)")
			continue
		}
		lg = append(lg, "verify nas:"+id, "  check pct.conf.blob", "  check root.pxar.didx", "  verified 2349.23/5234.23 MiB in 23.12 seconds, speed 101.62/226.40 MiB/s (0 errors)",
			"percentage done: "+strconv.Itoa((i+1)*100/len(ids))+".00% ("+strconv.Itoa(i+1)+"/"+strconv.Itoa(len(ids))+" snapshots)")
	}
	lg = append(lg, "TASK OK")
	n := int(time.Since(demoVerAt).Seconds()) + 1
	done := n >= len(lg)
	if !done {
		lg = lg[:n]
	}
	if demoVerStop {
		lg, done = append(lg, "TASK ERROR: task aborted"), true
	}
	var l []map[string]any
	for i, t := range lg {
		l = append(l, map[string]any{"n": i + 1, "t": demoVerAt.Add(time.Duration(i)*time.Second).Format(time.RFC3339) + ": " + t})
	}
	return l, done
}
