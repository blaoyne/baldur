package core

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Monitoring kontenerów i maszyn wirtualnych: jedno zapytanie do Proxmoxa
// (pvesh get /cluster/resources) przez stałe połączenie SSH. Woła je karta „Monitoring”
// co ~10 s, tylko gdy jest otwarta; Baldur trzyma ostatnie ~15 minut na wykresy.

const monKeep = 90 // punktów historii (90 × 10 s = 15 min)

type monRaw struct {
	VMID      json.Number `json:"vmid"`
	Name      string      `json:"name"`
	Node      string      `json:"node"`
	Type      string      `json:"type"`
	Status    string      `json:"status"`
	Template  json.Number `json:"template"`
	CPU       float64     `json:"cpu"`
	MaxCPU    float64     `json:"maxcpu"`
	Mem       float64     `json:"mem"`
	MaxMem    float64     `json:"maxmem"`
	Disk      float64     `json:"disk"`
	MaxDisk   float64     `json:"maxdisk"`
	NetIn     float64     `json:"netin"`
	NetOut    float64     `json:"netout"`
	DiskRead  float64     `json:"diskread"`
	DiskWrite float64     `json:"diskwrite"`
	Uptime    float64     `json:"uptime"`
	Storage   string      `json:"storage"`
	Plugin    string      `json:"plugintype"`
	Lock      string      `json:"lock"` // „backup” w trakcie kopii
	Tags      string      `json:"tags"`
}

// MonPoint – punkt wykresu: CPU (ułamek przydzielonych rdzeni), RAM (bajty), szybkości w B/s
type MonPoint struct {
	T      int64   `json:"t"`
	CPU    float64 `json:"cpu"`
	Mem    float64 `json:"mem"`
	NetIn  float64 `json:"netIn"`
	NetOut float64 `json:"netOut"`
	DiskR  float64 `json:"diskR"`
	DiskW  float64 `json:"diskW"`
}

// MonItem – kontener, VM albo sam host
type MonItem struct {
	ID      string     `json:"id"` // „node”, „101”…
	Name    string     `json:"name"`
	Type    string     `json:"type"` // node | lxc | qemu
	Status  string     `json:"status"`
	MaxCPU  float64    `json:"maxCpu"`
	MaxMem  float64    `json:"maxMem"`
	Disk    float64    `json:"disk"`
	MaxDisk float64    `json:"maxDisk"`
	Uptime  float64    `json:"uptime"`
	Now     MonPoint   `json:"now"`
	Hist    []MonPoint `json:"hist"`
	Backup  bool       `json:"backup,omitempty"` // trwa kopia zapasowa
	Tags    string     `json:"tags,omitempty"`   // znaczniki z Proxmoxa, rozdzielone średnikiem
}

// MonVault – magazyn Proxmox Backup Server podpięty do hosta (zajęte / całość w bajtach)
type MonVault struct {
	Name string  `json:"name"`
	Used float64 `json:"used"`
	Size float64 `json:"size"`
}

// MonState – wynik dla karty
type MonState struct {
	At    int64             `json:"at"`
	Items []*MonItem        `json:"items"`
	Error string            `json:"error,omitempty"`
	Vault *MonVault         `json:"vault,omitempty"`
	WAN   *float64          `json:"wan,omitempty"`  // ping hosta do Internetu w ms; -1 = brak odpowiedzi, brak pola = nie mierzono
	API   bool              `json:"api"`            // jest token – karta maszyny działa
	Tags  map[string]string `json:"tagc,omitempty"` // własne kolory znaczników: tło albo tło:tekst
}

type monPrev struct {
	t                         time.Time
	netIn, netOut, dRead, dWr float64
}

type monitor struct {
	last  time.Time
	state MonState
	prev  map[string]monPrev
	hist  map[string][]MonPoint
}

// Monitor – wan: zmierz też ping do Internetu (tylko nabrzeże go pokazuje). Świeży stan (najwyżej co 8 s naprawdę pyta Proxmoxa; częstsze wywołania dostają ostatni)
func (a *App) Monitor(wan bool) (MonState, error) {
	a.mu.Lock()
	if a.mon == nil {
		a.mon = &monitor{prev: map[string]monPrev{}, hist: map[string][]MonPoint{}}
	}
	m := a.mon
	pve := a.cfg.Pve
	if pve == "" {
		a.mu.Unlock()
		return MonState{}, errNoPve
	}
	if time.Since(m.last) < 8*time.Second && m.state.At != 0 {
		st := m.state
		a.mu.Unlock()
		return st, nil
	}
	m.last = time.Now()
	a.mu.Unlock()

	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	var body []byte
	if c := a.api(); c != nil {
		// z tokenem: prosto z API (szybciej niż przez SSH)
		r, err := c.Get(ctx, "/cluster/resources")
		if err != nil {
			return MonState{}, err
		}
		body = r
	} else {
		var out strings.Builder
		_, err := a.run.Run(ctx, pve, "pvesh get /cluster/resources --output-format json", nil, func(l string) { out.WriteString(l) })
		if err != nil {
			return MonState{}, err
		}
		body = []byte(out.String())
	}
	var raw []monRaw
	if err := json.Unmarshal(body, &raw); err != nil {
		return MonState{}, errors.New("Proxmox odpowiedział czymś, czego Baldur nie rozumie")
	}
	now := time.Now() // chwila odczytu liczników; ping niżej potrafi trwać kilka sekund i nie może jej przesuwać
	// ruch sieciowy hosta: /cluster/resources go nie podaje – liczniki fizycznych kart z /sys (to samo połączenie SSH)
	rx, tx, rtt, ok := a.nodeNet(ctx, pve, wan)
	if ok {
		for i := range raw {
			if raw[i].Type == "node" {
				raw[i].NetIn, raw[i].NetOut = rx, tx
			}
		}
	}

	tc := a.tagColors()
	a.mu.Lock()
	defer a.mu.Unlock()
	st := MonState{Tags: tc, At: now.Unix(), Items: []*MonItem{}, WAN: rtt, API: a.cfg.PveToken != "" || FakeAPI != nil}
	for _, r := range raw {
		if r.Template.String() == "1" {
			continue
		}
		var id, name string
		switch r.Type {
		case "node":
			id, name = "node:"+r.Node, r.Node
		case "lxc", "qemu":
			id, name = r.VMID.String(), r.Name
		case "storage":
			// kilka magazynów PBS: ten najbardziej zapełniony
			if r.Plugin == "pbs" && r.MaxDisk > 0 && (st.Vault == nil || r.Disk/r.MaxDisk > st.Vault.Used/st.Vault.Size) {
				st.Vault = &MonVault{Name: r.Storage, Used: r.Disk, Size: r.MaxDisk}
			}
			continue
		default:
			continue
		}
		it := &MonItem{ID: id, Name: name, Type: r.Type, Status: r.Status, MaxCPU: r.MaxCPU, MaxMem: r.MaxMem,
			Disk: r.Disk, MaxDisk: r.MaxDisk, Uptime: r.Uptime, Backup: r.Lock == "backup", Tags: r.Tags}
		p := MonPoint{T: now.Unix(), CPU: r.CPU, Mem: r.Mem}
		// sieć i dysk to liczniki od startu – szybkość z różnicy między odczytami
		if pr, ok := m.prev[id]; ok {
			if dt := now.Sub(pr.t).Seconds(); dt > 1 {
				rate := func(cur, old float64) float64 {
					if cur < old { // restart kontenera wyzerował licznik
						return 0
					}
					return (cur - old) / dt
				}
				p.NetIn, p.NetOut = rate(r.NetIn, pr.netIn), rate(r.NetOut, pr.netOut)
				p.DiskR, p.DiskW = rate(r.DiskRead, pr.dRead), rate(r.DiskWrite, pr.dWr)
			}
		}
		m.prev[id] = monPrev{t: now, netIn: r.NetIn, netOut: r.NetOut, dRead: r.DiskRead, dWr: r.DiskWrite}
		h := append(m.hist[id], p)
		if len(h) > monKeep {
			h = h[len(h)-monKeep:]
		}
		m.hist[id] = h
		it.Now = p
		it.Hist = append([]MonPoint(nil), h...)
		st.Items = append(st.Items, it)
	}
	order := map[string]int{"node": 0, "lxc": 1, "qemu": 2}
	sort.SliceStable(st.Items, func(i, k int) bool {
		a, b := st.Items[i], st.Items[k]
		if order[a.Type] != order[b.Type] {
			return order[a.Type] < order[b.Type]
		}
		return len(a.ID) < len(b.ID) || len(a.ID) == len(b.ID) && a.ID < b.ID
	})
	m.state = st
	return st, nil
}

const nodeNetCmd = `for i in /sys/class/net/*; do [ -e "$i/device" ] && echo "@net ${i##*/} $(cat $i/statistics/rx_bytes) $(cat $i/statistics/tx_bytes)"; done; true`

// pingCmd – trzy szybkie pingi z hosta do 1.1.1.1, a gdy milczy, do 8.8.8.8; bez programu ping nie wypisuje nic
const pingCmd = `
if command -v ping >/dev/null 2>&1; then
	p() { ping -n -q -c 3 -i 0.2 -W 1 "$1" 2>/dev/null | sed -n 's#^r[a-z-]* min/avg[^=]*= [^/]*/\([0-9.]*\)/.*#\1#p'; }
	r=$(p 1.1.1.1); [ -n "$r" ] || r=$(p 8.8.8.8)
	echo "@rtt ${r:--1}"
fi; true`

// nodeNet – suma bajtów odebranych i wysłanych przez fizyczne karty sieciowe hosta PVE
func (a *App) nodeNet(ctx context.Context, pve string, wan bool) (rx, tx float64, rtt *float64, ok bool) {
	if pve == "" {
		return 0, 0, nil, false
	}
	cmd := nodeNetCmd
	if wan {
		cmd += pingCmd
	}
	c, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	_, err := a.run.Run(c, pve, cmd, nil, func(l string) {
		f := strings.Fields(l)
		if len(f) == 2 && f[0] == "@rtt" {
			if v, err := strconv.ParseFloat(f[1], 64); err == nil {
				rtt = &v
			}
			return
		}
		if len(f) != 4 || f[0] != "@net" {
			return
		}
		r, e1 := strconv.ParseFloat(f[2], 64)
		t, e2 := strconv.ParseFloat(f[3], 64)
		if e1 == nil && e2 == nil {
			rx, tx, ok = rx+r, tx+t, true
		}
	})
	return rx, tx, rtt, ok && err == nil
}
