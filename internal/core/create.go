package core

// Kreator nowego kontenera LXC: wszystko przez SSH na hoście PVE jako root (pct, pvesh), więc nie potrzebuje
// dodatkowych uprawnień tokena API. Po utworzeniu: start, aktualizacja, Oh My Zsh, dopisanie do zadania backupu.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// CreateInfo – czym można wypełnić formularz: wolny numer, szablony, magazyny, mosty, zadania backupu, zajęte adresy.
type CreateInfo struct {
	NextID    int               `json:"nextid"`
	Templates []map[string]any  `json:"templates"`
	Storages  []map[string]any  `json:"storages"`
	Bridges   []map[string]any  `json:"bridges"`
	Jobs      []map[string]any  `json:"jobs"`
	Names     []string          `json:"names"`
	IDs       map[string]string `json:"ids"`    // zajęte numery → nazwa
	BakIDs    []int             `json:"bakIDs"` // numery, które mają kopie, choć maszyny już nie ma
	UsedIPs   []string          `json:"usedIPs"`
	SuggestIP string            `json:"suggestIP"`
	Gateway   string            `json:"gateway"`
	Prefix    int               `json:"prefix"`
	Nets      []*NetHint        `json:"nets"` // sieci, w których stoją już kontenery: VLAN → adres i brama
	Keys      string            `json:"keys"`
	Recipes   []*Recipe         `json:"recipes"`
	HasNtfy   bool              `json:"hasNtfy"` // Baldur ma już kanał ntfy
}

// wszystkie pvesh naraz: każdy startuje sekundę–dwie, a po kolei formularz otwierał się kilkanaście sekund
const createInfoCmd = `n=$(hostname); d=$(mktemp -d) || exit 1
j() { f=$1; shift; { printf '@j %s ' "${f%%.*}"; pvesh get "$@" --output-format json 2>/dev/null | tr -d '\n'; printf '\n'; } >"$d/$f"; }
j nextid /cluster/nextid &
j rstore /nodes/$n/storage --content rootdir --enabled 1 &
j bridges /nodes/$n/network --type any_bridge &
j jobs /cluster/backup &
j res /cluster/resources --type vm &
( i=0; for s in $(pvesh get /nodes/$n/storage --content vztmpl --enabled 1 --output-format json 2>/dev/null | grep -o '"storage":"[^"]*"' | cut -d'"' -f4); do
	i=$((i + 1)); j tmpl.$i /nodes/$n/storage/$s/content --content vztmpl &
done; wait ) &
( for s in $(pvesh get /nodes/$n/storage --content backup --enabled 1 --output-format json 2>/dev/null | grep -o '"storage":"[^"]*"' | cut -d'"' -f4); do
	timeout 15 pvesh get /nodes/$n/storage/$s/content --content backup --output-format json 2>/dev/null | tr '{,}' '\n\n\n' | sed -n 's/^ *"vmid" *: *"\{0,1\}\([0-9]\{1,9\}\).*/@bak \1/p' | sort -u >"$d/bak.$s" &
done; wait ) &
wait
cat "$d"/* 2>/dev/null; rm -rf "$d"
grep -h '^net[0-9]*:' /etc/pve/lxc/*.conf 2>/dev/null | grep -o 'ip=[0-9.]*' | sed 's/^ip=/@ip /'
for f in /etc/pve/lxc/*.conf; do sed -n '/^\[/q; s/^net[0-9]*: */@net /p' "$f"; done 2>/dev/null
true`

var reIPv4 = regexp.MustCompile(`^(\d{1,3}\.){3}\d{1,3}$`)

// CreateInfo – dane do formularza
func (a *App) CreateInfo() (*CreateInfo, error) {
	cfg := a.Config()
	if cfg.Pve == "" {
		return nil, errors.New("brak hosta Proxmox VE w ustawieniach")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 40*time.Second)
	defer cancel()
	info := &CreateInfo{Templates: []map[string]any{}, Storages: []map[string]any{}, Bridges: []map[string]any{}, Jobs: []map[string]any{}, Names: []string{}, IDs: map[string]string{}, BakIDs: []int{}, UsedIPs: []string{}, Keys: cfg.CtKeys, HasNtfy: cfg.NotifyNtfy != ""}
	info.Recipes, _ = Recipes()
	used := map[string]bool{}
	var nets []string
	bak := map[int]bool{}
	_, err := a.run.Run(ctx, cfg.Pve, createInfoCmd, nil, func(l string) {
		if ip, ok := strings.CutPrefix(l, "@ip "); ok && reIPv4.MatchString(ip) {
			used[ip] = true
			return
		}
		if n, ok := strings.CutPrefix(l, "@net "); ok {
			nets = append(nets, n)
			return
		}
		if n, ok := strings.CutPrefix(l, "@bak "); ok {
			if id, _ := strconv.Atoi(n); id > 0 {
				bak[id] = true
			}
			return
		}
		rest, ok := strings.CutPrefix(l, "@j ")
		if !ok {
			return
		}
		name, body, _ := strings.Cut(rest, " ")
		var list []map[string]any
		switch name {
		case "nextid":
			var s string
			if json.Unmarshal([]byte(body), &s) == nil {
				info.NextID, _ = strconv.Atoi(s)
			} else {
				var n int
				_ = json.Unmarshal([]byte(body), &n)
				info.NextID = n
			}
			return
		}
		if json.Unmarshal([]byte(body), &list) != nil {
			return
		}
		switch name {
		case "rstore":
			info.Storages = append(info.Storages, list...)
		case "bridges":
			info.Bridges = append(info.Bridges, list...)
		case "jobs":
			info.Jobs = append(info.Jobs, list...)
		case "tmpl":
			info.Templates = append(info.Templates, list...)
		case "res":
			for _, r := range list {
				if s, _ := r["name"].(string); s != "" {
					info.Names = append(info.Names, s)
				}
				if id, ok := r["vmid"].(float64); ok {
					info.IDs[strconv.Itoa(int(id))] = str(r["name"])
				}
			}
		}
	})
	if err != nil {
		return nil, err
	}
	if info.NextID == 0 && len(info.Bridges) == 0 {
		return nil, errors.New("host PVE nie odpowiedział na pvesh – czy " + cfg.Pve + " to Proxmox VE?")
	}
	for id := range bak {
		if _, ok := info.IDs[strconv.Itoa(id)]; !ok {
			info.BakIDs = append(info.BakIDs, id)
		}
	}
	sort.Ints(info.BakIDs)
	info.NextID = freeID(info.NextID, info.IDs, bak)
	sort.Slice(info.Templates, func(i, k int) bool { return str(info.Templates[i]["volid"]) > str(info.Templates[k]["volid"]) })
	sort.Slice(info.Bridges, func(i, k int) bool { return str(info.Bridges[i]["iface"]) < str(info.Bridges[k]["iface"]) })
	for ip := range used {
		info.UsedIPs = append(info.UsedIPs, ip)
	}
	sort.Strings(info.UsedIPs)
	// podpowiedź adresu: podsieć mostu z bramą (vmbr0), następny po najwyższym adresie kontenera w tej podsieci
	for _, b := range info.Bridges {
		cidr, gw := str(b["cidr"]), str(b["gateway"])
		if cidr == "" || gw == "" {
			continue
		}
		host, nw, err := net.ParseCIDR(cidr)
		if err != nil || host.To4() == nil {
			continue
		}
		info.Gateway = gw
		info.Prefix, _ = nw.Mask.Size()
		taken := map[string]bool{host.String(): true, gw: true}
		hi := 0
		for ip := range used {
			taken[ip] = true
			if p := net.ParseIP(ip); p != nil && nw.Contains(p) {
				hi = max(hi, int(p.To4()[3]))
			}
		}
		base := nw.IP.To4()
		for o := hi + 1; o < 255 && hi > 0; o++ {
			c := net.IPv4(base[0], base[1], base[2], byte(o)).String()
			if !taken[c] && nw.Contains(net.ParseIP(c)) {
				info.SuggestIP = c
				break
			}
		}
		break
	}
	taken := map[string]bool{}
	for ip := range used {
		taken[ip] = true
	}
	for _, b := range info.Bridges {
		if h, _, err := net.ParseCIDR(str(b["cidr"])); err == nil {
			taken[h.String()] = true
		}
	}
	info.Nets = netHints(nets, taken)
	return info, nil
}

// NetHint – sieć poznana z kontenerów, które już w niej stoją. Bez znacznika VLAN o sieci decyduje most.
type NetHint struct {
	Vlan    int    `json:"vlan"`
	Bridge  string `json:"bridge,omitempty"`
	Net     string `json:"net"` // np. 10.0.0.0/24
	Prefix  int    `json:"prefix"`
	Gateway string `json:"gw,omitempty"`
	Next    string `json:"next,omitempty"` // pierwszy wolny po najwyższym zajętym
	n       int
}

func netHints(lines []string, taken map[string]bool) []*NetHint {
	by := map[string]*NetHint{}
	gws := map[string]map[string]int{}
	res := []*NetHint{}
	for _, l := range lines {
		kv := map[string]string{}
		for _, p := range strings.Split(strings.TrimSpace(l), ",") {
			k, v, _ := strings.Cut(p, "=")
			kv[k] = v
		}
		host, nw, err := net.ParseCIDR(kv["ip"])
		if err != nil || host.To4() == nil {
			continue
		}
		vlan, _ := strconv.Atoi(kv["tag"])
		br := kv["bridge"]
		if vlan > 0 {
			br = ""
		}
		k := strconv.Itoa(vlan) + "|" + br + "|" + nw.String()
		h := by[k]
		if h == nil {
			pre, _ := nw.Mask.Size()
			h = &NetHint{Vlan: vlan, Bridge: br, Net: nw.String(), Prefix: pre}
			by[k], gws[k] = h, map[string]int{}
			res = append(res, h)
		}
		h.n++
		taken[host.String()] = true
		if g := kv["gw"]; g != "" {
			taken[g] = true
			if gws[k][g]++; h.Gateway == "" || gws[k][g] > gws[k][h.Gateway] {
				h.Gateway = g
			}
		}
	}
	for _, h := range res {
		_, nw, _ := net.ParseCIDR(h.Net)
		base := nw.IP.To4()
		hi := 1
		for ip := range taken {
			if p := net.ParseIP(ip).To4(); p != nil && nw.Contains(p) && p[2] == base[2] && ip != h.Gateway {
				hi = max(hi, int(p[3]))
			}
		}
		for _, r := range [][2]int{{hi + 1, 254}, {2, hi}} { // najpierw za ostatnim, a gdy tam nie ma miejsca, w lukach
			for o := r[0]; o <= r[1] && h.Next == ""; o++ {
				c := net.IPv4(base[0], base[1], base[2], byte(o))
				if nw.Contains(c) && !taken[c.String()] && !c.Equal(nw.IP) {
					h.Next = c.String()
				}
			}
		}
	}
	sort.SliceStable(res, func(i, k int) bool { return res[i].n > res[k].n }) // najczęstsza sieć danego VLAN-u pierwsza
	return res
}

func str(v any) string { s, _ := v.(string); return s }

// IPCheck – czy adres coś już zajmuje (ping i tablica ARP na hoście PVE; ARP widzi też urządzenia bez ping)
func (a *App) IPCheck(ip string) (map[string]any, error) {
	if !reIPv4.MatchString(ip) || net.ParseIP(ip) == nil {
		return nil, errors.New("to nie jest adres IPv4")
	}
	cfg := a.Config()
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
	defer cancel()
	busy := false
	_, err := a.run.Run(ctx, cfg.Pve, "ping -c1 -W1 "+ip+" >/dev/null 2>&1 && echo @busy; ip neigh show "+ip+" | grep -q lladdr && echo @busy; true", nil, func(l string) {
		if l == "@busy" {
			busy = true
		}
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"ip": ip, "busy": busy}, nil
}

// freeID – pierwszy numer, którego nie ma żadna maszyna ani żadna stara kopia: kopie nowego kontenera trafiłyby
// do tej samej listy co kopie dawnego i retencja usuwałaby tamte.
func freeID(id int, used map[string]string, bak map[int]bool) int {
	if id == 0 {
		return 0
	}
	for i := id; i < id+10000; i++ {
		if _, ok := used[strconv.Itoa(i)]; !ok && !bak[i] {
			return i
		}
	}
	return id
}

// kandydaci po kolei, po 16 naraz: adres jest wolny, gdy nie ma go konfiguracja żadnego kontenera (także wyłączonego),
// nie odpowiada na ping i nie widać go w tablicy ARP hosta
const ipFreeCmd = `used=" $(grep -h '^net[0-9]*:' /etc/pve/lxc/*.conf 2>/dev/null | grep -o 'ip=[0-9.]*' | cut -c4- | tr '\n' ' ') "
l=; n=0
try() {
	for i in $l; do ping -c1 -W1 "$i" >/dev/null 2>&1 & done; wait
	for i in $l; do ip neigh show "$i" | grep -q lladdr && continue; ping -c1 -W1 "$i" >/dev/null 2>&1 && continue; echo "@free $i"; exit 0; done
	l=; n=0
}
for i in $LIST; do
	case $used in *" $i "*) continue ;; esac
	l="$l $i"; n=$((n + 1)); [ $n -lt 16 ] || try
done
[ -z "$l" ] || try
echo "@none"`

// ipCands – adresy tej samej podsieci od podanego w górę, potem te przed nim
func ipCands(cidr string) ([]string, error) {
	host, nw, err := net.ParseCIDR(cidr)
	if err != nil || host.To4() == nil {
		return nil, errors.New("to nie jest adres IPv4 z maską")
	}
	h := host.To4()
	pre, _ := nw.Mask.Size()
	last := h[3] | ^nw.Mask[3] // rozgłoszeniowy, gdy podsieć jest /24 albo mniejsza
	var out []string
	add := func(o int) {
		c := net.IPv4(h[0], h[1], h[2], byte(o))
		if !nw.Contains(c) || c.Equal(nw.IP) || pre >= 24 && byte(o) == last {
			return
		}
		out = append(out, c.String())
	}
	for o := int(h[3]); o < 255; o++ {
		add(o)
	}
	for o := 2; o < int(h[3]); o++ {
		add(o)
	}
	return out, nil
}

// IPFree – pierwszy naprawdę wolny adres, licząc od podanego (a.b.c.d/nn)
func (a *App) IPFree(cidr string) (map[string]any, error) {
	l, err := ipCands(cidr)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(a.ctx, 60*time.Second)
	defer cancel()
	free, none := "", false
	if _, err = a.run.Run(ctx, a.Config().Pve, "LIST='"+strings.Join(l, " ")+"'\n"+ipFreeCmd, nil, func(s string) {
		if ip, ok := strings.CutPrefix(s, "@free "); ok && reIPv4.MatchString(ip) {
			free = ip
		}
		none = none || s == "@none"
	}); err != nil {
		return nil, err
	}
	if none {
		return nil, errors.New("w tej sieci nie ma wolnego adresu")
	}
	if free == "" {
		return nil, errors.New("nie udało się sprawdzić adresów")
	}
	return map[string]any{"ip": free}, nil
}

// NewCT – parametry z formularza
type NewCT struct {
	ID       int         `json:"id"`
	Hostname string      `json:"hostname"`
	Template string      `json:"template"`
	Storage  string      `json:"storage"`
	Disk     int         `json:"disk"` // GB
	Cores    int         `json:"cores"`
	Memory   int         `json:"memory"` // MB
	Swap     int         `json:"swap"`
	Bridge   string      `json:"bridge"`
	Vlan     int         `json:"vlan"` // 0 = bez VLAN-u
	IP       string      `json:"ip"`   // „dhcp” albo a.b.c.d/nn
	Gateway  string      `json:"gateway"`
	NoFw     bool        `json:"noFw"`       // karta bez zapory Proxmoxa
	Net2     *NewNet     `json:"net2"`       // druga karta (eth1), zawsze bez bramy
	DNS      string      `json:"nameserver"` // puste = jak host
	Search   string      `json:"searchdomain"`
	Tags     string      `json:"tags"` // rozdzielone spacją
	Order    string      `json:"order"`
	Unpriv   bool        `json:"unpriv"`
	Nesting  bool        `json:"nesting"`
	OnBoot   bool        `json:"onboot"`
	Start    bool        `json:"start"`
	Update   bool        `json:"update"`
	OhMyZsh  bool        `json:"ohmyzsh"`
	Job      string      `json:"job"` // zadanie backupu, do którego dopisać
	Keys     string      `json:"keys"`
	Recipe   *RecipeOpts `json:"recipe"` // usługa do zainstalowania; nil = pusty kontener
}

// NewNet – druga karta nowego kontenera
type NewNet struct {
	Bridge string `json:"bridge"`
	Vlan   int    `json:"vlan"`
	IP     string `json:"ip"` // „dhcp” albo a.b.c.d/nn
}

// newNet – wpis netN dla pct create
func newNet(name, bridge string, vlan int, ip, gw string, fw bool) string {
	s := "name=" + name + ",bridge=" + bridge
	if fw {
		s += ",firewall=1"
	}
	if vlan > 0 {
		s += ",tag=" + strconv.Itoa(vlan)
	}
	s += ",ip=" + ip
	if ip != "dhcp" && gw != "" {
		s += ",gw=" + gw
	}
	return s
}

var (
	reHost   = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	reVolid  = regexp.MustCompile(`^[A-Za-z0-9_.-]+:vztmpl/[A-Za-z0-9_.+-]+$`)
	reName   = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	reJobID  = regexp.MustCompile(`^[A-Za-z0-9_:-]{1,64}$`)
	reSSHKey = regexp.MustCompile(`^(ssh-(ed25519|rsa|dss)|ecdsa-sha2-nistp(256|384|521)|sk-(ssh-ed25519|ecdsa-sha2-nistp256)@openssh\.com) [A-Za-z0-9+/=]+( [^\n]*)?$`)
)

func (p *NewCT) check() error {
	switch {
	case p.ID < 100 || p.ID > 999999999:
		return errors.New("numer kontenera: 100–999999999")
	case !reHost.MatchString(p.Hostname):
		return errors.New("nazwa: małe litery, cyfry i myślniki (np. nowy-ct)")
	case !reVolid.MatchString(p.Template):
		return errors.New("wybierz szablon")
	case !reName.MatchString(p.Storage) || !reName.MatchString(p.Bridge):
		return errors.New("wybierz magazyn i most")
	case p.Vlan < 0 || p.Vlan > maxVlan:
		return errVlan
	case p.Disk < 1 || p.Disk > 8192:
		return errors.New("dysk: 1–8192 GB")
	case p.Cores < 1 || p.Cores > 128:
		return errors.New("rdzenie: 1–128")
	case p.Memory < 64 || p.Memory > 1048576 || p.Swap < 0 || p.Swap > 1048576:
		return errors.New("RAM od 64 MB, swap od 0")
	case p.Job != "" && !reJobID.MatchString(p.Job):
		return errors.New("złe zadanie backupu")
	}
	if p.IP != "dhcp" {
		ip, nw, err := net.ParseCIDR(p.IP)
		if err != nil || ip.To4() == nil {
			return errors.New("adres: a.b.c.d/24 albo dhcp")
		}
		if p.Gateway != "" {
			if g := net.ParseIP(p.Gateway); g == nil || g.To4() == nil || !nw.Contains(g) {
				return errors.New("brama musi być w tej samej podsieci co adres")
			}
		}
	}
	if n := p.Net2; n != nil {
		if !reName.MatchString(n.Bridge) {
			return errors.New("druga karta: wybierz most")
		}
		if n.Vlan < 0 || n.Vlan > maxVlan {
			return errVlan
		}
		if n.IP != "dhcp" {
			ip, nw, err := net.ParseCIDR(n.IP)
			if err != nil || ip.To4() == nil {
				return errors.New("druga karta: adres a.b.c.d/24 albo dhcp")
			}
			if ip1, _, e := net.ParseCIDR(p.IP); e == nil && nw.Contains(ip1) {
				return errors.New("druga karta: ta sama podsieć co pierwsza")
			}
		}
	}
	for _, ip := range strings.Fields(p.DNS) {
		if net.ParseIP(ip) == nil {
			return errors.New("DNS: adresy IP rozdzielone spacją (puste = jak host)")
		}
	}
	if p.Search != "" && !reDomain.MatchString(p.Search) {
		return errors.New("domena wyszukiwania: np. example.com (puste = jak host)")
	}
	for _, t := range strings.Fields(p.Tags) {
		if !reTag.MatchString(t) {
			return errors.New("tagi: małe litery, cyfry, _ - . (rozdzielone spacją)")
		}
	}
	if p.Order != "" {
		if n, err := strconv.Atoi(p.Order); err != nil || n < 0 || n > 86400 {
			return errors.New("kolejność i opóźnienie startu: liczby od 0 (albo puste)")
		}
	}
	for _, k := range strings.Split(strings.TrimSpace(p.Keys), "\n") {
		if k = strings.TrimSpace(k); k != "" && !reSSHKey.MatchString(k) {
			return fmt.Errorf("to nie wygląda na klucz publiczny SSH: %.40s…", k)
		}
	}
	return nil
}

func b01(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// CreateCT – zadanie „Nowy kontener” (widać je jak aktualizację: kroki i log)
func (a *App) CreateCT(p NewCT) error {
	p.Hostname = strings.ToLower(strings.TrimSpace(p.Hostname))
	p.IP, p.Gateway, p.Keys = strings.TrimSpace(p.IP), strings.TrimSpace(p.Gateway), strings.TrimSpace(strings.ReplaceAll(p.Keys, "\r", ""))
	p.DNS, p.Search, p.Order = strings.Join(strings.Fields(p.DNS), " "), strings.TrimSpace(p.Search), strings.TrimSpace(p.Order)
	p.Tags = strings.Join(strings.Fields(strings.ToLower(strings.NewReplacer(",", " ", ";", " ").Replace(p.Tags))), " ")
	if p.Net2 != nil {
		n := *p.Net2
		n.IP = strings.ToLower(strings.TrimSpace(n.IP))
		p.Net2 = &n
	}
	if err := p.check(); err != nil {
		return err
	}
	rcp, err := p.checkRecipe()
	if err != nil {
		return err
	}
	cfg := a.Config()
	if cfg.Pve == "" {
		return errors.New("brak hosta Proxmox VE w ustawieniach")
	}
	j, err := a.startJob("create", fmt.Sprintf("Nowy kontener %d %s", p.ID, p.Hostname))
	if err != nil {
		return err
	}
	id := strconv.Itoa(p.ID)
	key := MachineKey("CT", cfg.Pve, id)
	a.mu.Lock()
	q := &QItem{Key: key, Kind: "CT", ID: id, Name: p.Hostname, State: "run", Steps: []Step{}, Log: []string{}, Count: -1, Started: time.Now().Unix()}
	j.Queue = append(j.Queue, q)
	a.recipeRes = nil
	if p.Keys != "" && p.Keys != a.cfg.CtKeys { // klucze zapamiętane na następny raz
		a.cfg.CtKeys = p.Keys
		c := a.cfg
		go c.Save()
	}
	a.mu.Unlock()
	a.changed()
	go a.doCreate(j, q, p, rcp, cfg.Pve)
	return nil
}

func (a *App) doCreate(j *Job, q *QItem, p NewCT, rcp *Recipe, pve string) {
	id := strconv.Itoa(p.ID)
	step := func(t string) int {
		a.mu.Lock()
		q.Steps = append(q.Steps, Step{Text: t, State: "run"})
		n := len(q.Steps) - 1
		a.mu.Unlock()
		a.jobLine(j, t)
		a.log.Line("@@ " + t)
		return n
	}
	done := func(n int, ok bool) {
		a.mu.Lock()
		q.Steps[n].State = map[bool]string{true: "ok", false: "err"}[ok]
		a.mu.Unlock()
		a.changed()
	}
	logl := func(l string) {
		l = strings.TrimRight(l, "\r")
		a.log.Line(l)
		a.mu.Lock()
		q.Log = append(q.Log, time.Now().Format("15:04:05")+" "+l)
		if len(q.Log) > logLines {
			q.Log = q.Log[len(q.Log)-logLines:]
		}
		a.mu.Unlock()
		a.changed()
	}
	run := func(cmd string, stdin []byte, min time.Duration) bool {
		ctx, cancel := context.WithTimeout(a.ctx, min)
		defer cancel()
		code, err := a.run.Run(ctx, pve, cmd, stdin, logl)
		if err != nil {
			logl("błąd: " + err.Error())
			return false
		}
		if code != 0 {
			logl(fmt.Sprintf("zakończone kodem %d", code))
		}
		return code == 0
	}
	fail := func(msg string) {
		a.mu.Lock()
		q.State, q.Note, q.Finished = "err", msg, time.Now().Unix()
		a.mu.Unlock()
		a.endJob(j, false, msg)
		go a.Refresh()
	}

	net0 := newNet("eth0", p.Bridge, p.Vlan, p.IP, p.Gateway, !p.NoFw)
	args := []string{"pct create", id, quote(p.Template), "--hostname", quote(p.Hostname),
		"--cores", strconv.Itoa(p.Cores), "--memory", strconv.Itoa(p.Memory), "--swap", strconv.Itoa(p.Swap),
		"--rootfs", quote(p.Storage + ":" + strconv.Itoa(p.Disk)), "--net0", quote(net0),
		"--unprivileged", b01(p.Unpriv), "--onboot", b01(p.OnBoot), "--timezone host", "--description", quote("utworzony przez Baldura " + time.Now().Format("2006-01-02"))}
	if n := p.Net2; n != nil {
		args = append(args, "--net1", quote(newNet("eth1", n.Bridge, n.Vlan, n.IP, "", !p.NoFw)))
	}
	if p.DNS != "" {
		args = append(args, "--nameserver", quote(p.DNS))
	}
	if p.Search != "" {
		args = append(args, "--searchdomain", quote(p.Search))
	}
	if p.Tags != "" {
		args = append(args, "--tags", quote(strings.ReplaceAll(p.Tags, " ", ";")))
	}
	if p.Order != "" {
		args = append(args, "--startup", quote("order="+p.Order))
	}
	if p.Nesting && p.Unpriv && rcp != nil && rcp.Docker { // Docker w nieuprzywilejowanym kontenerze potrzebuje też keyctl
		args = append(args, "--features nesting=1,keyctl=1")
	} else if p.Nesting {
		args = append(args, "--features nesting=1")
	}
	cmd := strings.Join(args, " ")
	var stdin []byte
	if p.Keys != "" {
		cmd = `f=$(mktemp); trap 'rm -f "$f"' EXIT; cat > "$f"; ` + cmd + ` --ssh-public-keys "$f"`
		stdin = []byte(p.Keys + "\n")
	} else {
		cmd += " </dev/null"
	}
	n := step(fmt.Sprintf("Tworzenie CT %s (%s, %d GB na %s)", id, p.Template[strings.LastIndex(p.Template, "/")+1:], p.Disk, p.Storage))
	if !run(cmd, stdin, 10*time.Minute) {
		done(n, false)
		fail("nie udało się utworzyć kontenera – szczegóły w logu")
		return
	}
	done(n, true)
	warn := []string{}
	if p.Job != "" {
		n = step("Dopisanie do zadania backupu " + p.Job)
		ok := run(`cur=$(pvesh get /cluster/backup/`+p.Job+` --output-format json | grep -o '"vmid":"[^"]*"' | cut -d'"' -f4)
if [ -z "$cur" ]; then echo "zadanie obejmuje wszystkie maszyny albo pulę – nic do dopisania"; exit 0; fi
case ",$cur," in *,`+id+`,*) echo "już jest"; exit 0;; esac
pvesh set /cluster/backup/`+p.Job+` --vmid "$cur,`+id+`" && echo "maszyny: $cur,`+id+`"`, nil, time.Minute)
		done(n, ok)
		if !ok {
			warn = append(warn, "nie dopisano do backupu")
		}
	}
	if !p.Start {
		a.mu.Lock()
		q.State, q.Note, q.Finished = "ok", "utworzony (nie uruchomiony)", time.Now().Unix()
		a.mu.Unlock()
		a.endJob(j, true, "Utworzono CT "+id+" "+p.Hostname+tail(warn))
		go a.Refresh()
		return
	}
	n = step("Uruchomienie i czekanie na sieć")
	ok := run(`pct start `+id+` && for i in $(seq 1 40); do
  if pct exec `+id+` -- sh -c 'ip -4 route | grep -q default && getent hosts deb.debian.org >/dev/null 2>&1' 2>/dev/null; then echo "sieć działa po ${i} s"; exit 0; fi; sleep 1; done
echo "sieć nie wstała w 40 s"; exit 1`, nil, 2*time.Minute)
	done(n, ok)
	if !ok {
		fail("kontener utworzony, ale bez sieci – sprawdź adres i bramę")
		return
	}
	if p.Update {
		n = step("Aktualizacja pakietów")
		ok = run(`pct exec `+id+` -- env DEBIAN_FRONTEND=noninteractive LC_ALL=C sh -c 'apt-get update -q && apt-get -y -q -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold dist-upgrade' </dev/null`, nil, 20*time.Minute)
		done(n, ok)
		if !ok {
			warn = append(warn, "aktualizacja z błędem")
		}
	}
	if p.OhMyZsh {
		n = step("Oh My Zsh")
		a.loadP10k(nil)
		r, _, _ := a.invokePkgs(pve, "PVE", "run tool ct:"+id, "TOOL=ohmyzsh", Events{Line: func(_ *Machine, l string) { logl(l) }, Step: func(_ *Machine, l string) { logl("» " + l) }, Warn: func(_ *Machine, l string) { logl("! " + l) }, Error: func(_ *Machine, l string) { logl("błąd: " + l) }})
		ok = len(r) > 0 && !r[0].Failed
		done(n, ok)
		if !ok {
			warn = append(warn, "Oh My Zsh z błędem")
		}
	}
	if rcp != nil {
		res, bad := a.runRecipe(pve, &p, rcp, step, done, logl)
		if bad != "" {
			warn = append(warn, bad)
		}
		if res != nil {
			a.mu.Lock()
			a.recipeRes, j.Recipe = res, res.Name
			a.mu.Unlock()
		}
	}
	a.mu.Lock()
	q.State, q.Finished = "ok", time.Now().Unix()
	q.Note = "gotowy"
	if len(warn) > 0 {
		q.State, q.Note = "err", strings.Join(warn, ", ")
	}
	a.mu.Unlock()
	a.endJob(j, len(warn) == 0, "Utworzono CT "+id+" "+p.Hostname+tail(warn))
	go a.Refresh()
}

func tail(w []string) string {
	if len(w) == 0 {
		return ""
	}
	return " · " + strings.Join(w, ", ")
}
