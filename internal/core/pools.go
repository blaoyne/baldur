package core

// Pule LVM-thin hosta Proxmox VE (np. local-lvm): nie mają katalogu ani plików, więc „df” i „du” ich nie widzą.
// Zajętość puli i dysków maszyn podaje „lvs”. Tylko odczyt.

import (
	"context"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type PoolVol struct {
	Name string `json:"name"`
	Used int64  `json:"used"`
	Size int64  `json:"size"`
}

type PoolVM struct {
	ID   string    `json:"id"`
	Kind string    `json:"kind"` // CT, VM albo "" (dysk bez maszyny)
	Name string    `json:"name"`
	Used int64     `json:"used"`
	Size int64     `json:"size"`
	Vols []PoolVol `json:"vols"`
}

type Pool struct {
	Name  string   `json:"name"` // nazwa magazynu w Proxmoxie, a bez niego – grupa/pula
	Dev   string   `json:"dev"`
	Size  int64    `json:"size"`
	Used  int64    `json:"used"`
	Meta  float64  `json:"meta"`  // zajęte metadane puli w procentach
	Snaps int64    `json:"snaps"` // migawki i dane wspólne: reszta, której nie zajmują same dyski
	NSnap int      `json:"nsnap"`
	VMs   []PoolVM `json:"vms"`
}

const poolsCmd = `echo "##lvs"; LC_ALL=C lvs --noheadings --units b --nosuffix --separator '|' -o vg_name,lv_name,lv_attr,lv_size,data_percent,metadata_percent,pool_lv 2>/dev/null
echo "##sto"; awk '/^[a-z]+:/{t=$1; n=$2} t=="lvmthin:" && ($1=="vgname" || $1=="thinpool"){print n "|" $1 "|" $2}' /etc/pve/storage.cfg 2>/dev/null
echo "##vm"; awk 'FNR==1{d=0} !d && /^(hostname|name):/{print FILENAME "|" $2; d=1}' /etc/pve/lxc/*.conf /etc/pve/qemu-server/*.conf 2>/dev/null; echo "##end"`

var (
	reVol    = regexp.MustCompile(`^(?:vm|base)-(\d+)-`)
	reVMConf = regexp.MustCompile(`/(lxc|qemu-server)/(\d+)\.conf$`)
)

// DiskPools – pule LVM-thin z dyskami maszyn; pusta lista na innych hostach i w kontenerach
func (a *App) DiskPools(target string) ([]Pool, error) {
	spec, _, _, err := a.termTarget(target)
	if err != nil {
		return nil, err
	}
	if spec != a.Config().Pve || !strings.HasPrefix(target, "host:") {
		return []Pool{}, nil
	}
	ctx, cancel := context.WithTimeout(a.ctx, 25*time.Second)
	defer cancel()
	var out []string
	if _, err := a.run.Run(ctx, spec, poolsCmd, nil, func(l string) {
		if len(out) < 5000 {
			out = append(out, l)
		}
	}); err != nil {
		return nil, err
	}
	return parsePools(out), nil
}

func parsePools(lines []string) []Pool {
	type thin struct {
		pool *Pool
		vms  map[string]*PoolVM
		sum  int64
	}
	pools, order := map[string]*thin{}, []string{}
	sto := map[string]map[string]string{}
	kind, name := map[string]string{}, map[string]string{}
	var vols [][]string
	sec := ""
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if s, ok := strings.CutPrefix(l, "##"); ok {
			sec = s
			continue
		}
		f := strings.Split(l, "|")
		switch {
		case sec == "lvs" && len(f) == 7:
			if strings.HasPrefix(f[2], "t") {
				k := f[0] + "/" + f[1]
				p := &Pool{Name: k, Dev: k, Size: num64(f[3]), VMs: []PoolVM{}}
				p.Used = share(p.Size, f[4])
				p.Meta, _ = strconv.ParseFloat(f[5], 64)
				pools[k] = &thin{pool: p, vms: map[string]*PoolVM{}}
				order = append(order, k)
			} else if f[6] != "" {
				vols = append(vols, f)
			}
		case sec == "sto" && len(f) == 3:
			if sto[f[0]] == nil {
				sto[f[0]] = map[string]string{}
			}
			sto[f[0]][f[1]] = f[2]
		case sec == "vm" && len(f) == 2:
			if m := reVMConf.FindStringSubmatch(f[0]); m != nil {
				kind[m[2]], name[m[2]] = map[string]string{"lxc": "CT", "qemu-server": "VM"}[m[1]], f[1]
			}
		}
	}
	for n, s := range sto {
		if t := pools[s["vgname"]+"/"+s["thinpool"]]; t != nil {
			t.pool.Name = n
		}
	}
	for _, f := range vols {
		t := pools[f[0]+"/"+f[6]]
		if t == nil {
			continue
		}
		if strings.HasPrefix(f[1], "snap_") {
			t.pool.NSnap++
			continue
		}
		v := PoolVol{Name: f[1], Size: num64(f[3])}
		v.Used = share(v.Size, f[4])
		id := ""
		if m := reVol.FindStringSubmatch(f[1]); m != nil {
			id = m[1]
		}
		key := id
		if kind[id] == "" { // dysk, którego maszyny już nie ma: osobno, pod własną nazwą
			key = f[1]
		}
		x := t.vms[key]
		if x == nil {
			x = &PoolVM{ID: id, Kind: kind[id], Name: name[id]}
			if x.Kind == "" {
				x.Name = f[1]
			}
			t.vms[key] = x
		}
		x.Used, x.Size, x.Vols = x.Used+v.Used, x.Size+v.Size, append(x.Vols, v)
		t.sum += v.Used
	}
	res := []Pool{}
	for _, k := range order {
		t := pools[k]
		for _, x := range t.vms {
			t.pool.VMs = append(t.pool.VMs, *x)
		}
		sort.Slice(t.pool.VMs, func(i, j int) bool {
			a, b := t.pool.VMs[i], t.pool.VMs[j]
			return a.Used > b.Used || a.Used == b.Used && a.Name < b.Name
		})
		t.pool.Snaps = max(0, t.pool.Used-t.sum)
		res = append(res, *t.pool)
	}
	return res
}

func num64(s string) int64 { f, _ := strconv.ParseFloat(s, 64); return int64(f) }

func share(size int64, pct string) int64 {
	p, _ := strconv.ParseFloat(pct, 64)
	return int64(float64(size) * p / 100)
}
