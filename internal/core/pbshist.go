package core

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
)

// PbsHist – historia serwera kopii, którą PBS sam zapisuje (RRD), w kształcie jak historia hosta Proxmoxa,
// oraz zajętość każdego magazynu w tym samym okresie.
func (a *App) PbsHist(rng string) (map[string]any, error) {
	spec := a.Config().Pbs
	if spec == "" {
		return nil, errors.New("brak serwera kopii – wpisz adres PBS w Ustawieniach")
	}
	if !ranges[rng] {
		rng = "hour"
	}
	arg := " --cf AVERAGE --timeframe " + rng + " --output-format json 2>/dev/null"
	cmd := `echo "@@node"; proxmox-backup-debug api get /nodes/localhost/rrd` + arg + ` || echo "@@ERR"; echo
for s in $(sed -n 's/^datastore: *\([A-Za-z0-9_.-]*\) *$/\1/p' /etc/proxmox-backup/datastore.cfg 2>/dev/null); do echo "@@store:$s"; proxmox-backup-debug api get "/admin/datastore/$s/rrd"` + arg + ` || echo "@@ERR"; echo; done
echo "@@s3"; sed -n 's/^datastore: *\([A-Za-z0-9_.-]*\) *$/@ds \1/p; s/^[[:space:]]*backend .*type=s3.*/@s3/p' /etc/proxmox-backup/datastore.cfg 2>/dev/null | awk '$1 == "@ds" { n = $2 } $1 == "@s3" { print "\"" n "\"" }' | paste -sd, - | sed 's/^/[/; s/$/]/'
echo "@@end"`
	ctx, cancel := context.WithTimeout(a.ctx, 40*time.Second)
	defer cancel()
	var out []string
	if _, err := a.run.Run(ctx, spec, "sh -c "+shq(cmd), nil, func(l string) { out = append(out, strings.TrimRight(l, "\r")) }); err != nil {
		return nil, err
	}
	return parsePbsHist(out)
}

var rePbsName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)

func parsePbsHist(out []string) (map[string]any, error) {
	sec := parseSections(out)
	pts := func(raw json.RawMessage, keys map[string]string) []map[string]float64 {
		var in []map[string]any
		res := []map[string]float64{}
		if json.Unmarshal(raw, &in) != nil {
			return res
		}
		for _, p := range in {
			t, ok := p["time"].(float64)
			if !ok {
				continue
			}
			o := map[string]float64{"time": t}
			for from, to := range keys {
				if v, ok := p[from].(float64); ok && v >= 0 { // po restarcie liczniki ruszają od zera i RRD zapisuje ujemną prędkość
					o[to] = v
				}
			}
			res = append(res, o)
		}
		return res
	}
	if sec["node"] == nil {
		return nil, errors.New("serwer kopii nie oddał historii")
	}
	stores := map[string]any{}
	for k, raw := range sec {
		if n, ok := strings.CutPrefix(k, "store:"); ok && rePbsName.MatchString(n) {
			stores[n] = mounted(pts(raw, map[string]string{"used": "used", "total": "total", "available": "avail"}))
		}
	}
	s3 := []string{}
	_ = json.Unmarshal(sec["s3"], &s3)
	return map[string]any{"s3": s3, "stores": stores, "rrd": pts(sec["node"], map[string]string{"cpu": "cpu", "iowait": "iowait", "loadavg": "loadavg", "memtotal": "memtotal", "memused": "memused",
		"swaptotal": "swaptotal", "swapused": "swapused", "netin": "netin", "netout": "netout", "read_bytes": "diskread", "write_bytes": "diskwrite"})}, nil
}

// mounted – bez punktów sprzed zamontowania udziału: tuż po starcie PBS mierzy w tym miejscu dysk systemowy,
// więc pojemność jest nagle inna niż zwykle, a zajętość bez sensu
func mounted(l []map[string]float64) []map[string]float64 {
	var t []float64
	for _, p := range l {
		if v := p["total"]; v > 0 {
			t = append(t, v)
		}
	}
	if len(t) < 3 {
		return l
	}
	slices.Sort(t)
	mid := t[len(t)/2]
	for _, p := range l {
		if v, ok := p["total"]; ok && (v < mid*0.9 || v > mid*1.1) {
			delete(p, "used")
			delete(p, "avail")
			delete(p, "total")
		}
	}
	return l
}
