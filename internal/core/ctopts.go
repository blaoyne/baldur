package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Opcje kontenera LXC: odczyt (pvesh … /config) i zmiana (pct set / pct resize) przez SSH na hoście PVE.
// Świadomie bez: typu uprzywilejowany/nieuprzywilejowany, punktów montowania i surowych wpisów lxc.* –
// to zostaje w Proxmoxie.

type CtOpts struct {
	ID        int    `json:"id"`
	Hostname  string `json:"hostname"`
	Cores     int    `json:"cores"`  // 0 = bez limitu
	Memory    int    `json:"memory"` // MB
	Swap      int    `json:"swap"`   // MB
	OnBoot    bool   `json:"onboot"`
	Order     string `json:"order"` // kolejność startu ("" = brak)
	UpDelay   string `json:"up"`    // opóźnienie po starcie, s
	Protect   bool   `json:"protection"`
	Desc      string `json:"description"`
	Tags      string `json:"tags"`   // rozdzielone spacją
	DiskGB    int    `json:"diskGB"` // rootfs
	DiskOther string `json:"diskOther,omitempty"`
	IP        string `json:"ip"` // "dhcp" albo a.b.c.d/nn
	Gateway   string `json:"gw"`
	Bridge    string `json:"bridge"`
	Vlan      *int   `json:"vlan"` // 0 = bez VLAN-u, brak pola = zostaje jak jest
	DNS       string `json:"nameserver"`
	Search    string `json:"searchdomain"`
	Nesting   bool   `json:"nesting"`
	Keyctl    bool   `json:"keyctl"`
	Fuse      bool   `json:"fuse"`

	Unprivileged bool     `json:"unprivileged"`
	Running      bool     `json:"running"`
	Bridges      []string `json:"bridges"`
	HostCPUs     int      `json:"hostCpus"`
	net0         string
	Nets         []CtNet `json:"nets,omitempty"` // karty net1 i dalsze
	features     string
	startup      string
}

// CtNet – dodatkowa karta sieciowa kontenera (net1, net2…)
type CtNet struct {
	N       int    `json:"n"`
	Name    string `json:"name"` // nazwa w kontenerze, np. eth1
	IP      string `json:"ip"`
	Gateway string `json:"gw"`
	Bridge  string `json:"bridge"`
	Vlan    *int   `json:"vlan"`
	raw     string
}

const maxVlan = 4094

var errVlan = errors.New("VLAN ID: 1–4094 albo puste")

// vlanOf – numer VLAN-u z wpisu netN; 0 = bez VLAN-u
func vlanOf(s string) *int { n, _ := strconv.Atoi(s); return &n }

// vlanNew – VLAN po zmianie: brak pola znaczy bez zmian
func vlanNew(cur, w *int) *int {
	if w == nil {
		return cur
	}
	return w
}

var reNetKey = regexp.MustCompile(`^net([1-9][0-9]?)$`)

func kvSplit(s string) (first string, kv map[string]string, order []string) {
	kv = map[string]string{}
	for i, p := range strings.Split(s, ",") {
		k, v, ok := strings.Cut(p, "=")
		if !ok {
			if i == 0 {
				first = p
			}
			continue
		}
		kv[k] = v
		order = append(order, k)
	}
	return
}

func kvJoin(first string, kv map[string]string, order []string) string {
	var out []string
	if first != "" {
		out = append(out, first)
	}
	seen := map[string]bool{}
	for _, k := range order {
		if v, ok := kv[k]; ok && !seen[k] {
			out = append(out, k+"="+v)
			seen[k] = true
		}
	}
	var rest []string
	for k := range kv {
		if !seen[k] {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	for _, k := range rest {
		out = append(out, k+"="+kv[k])
	}
	return strings.Join(out, ",")
}

func ctParts(id int) []pvePart {
	p := "/lxc/" + strconv.Itoa(id)
	return []pvePart{{name: "config", path: p + "/config"}, {name: "status", path: p + "/status/current"},
		{name: "bridges", path: "/network"}, {name: "node", path: "/status", extra: true}}
}

func parseCtOpts(id int, lines []string) (*CtOpts, error) {
	o := &CtOpts{ID: id, Bridges: []string{}}
	got := false
	for _, l := range lines {
		if v, ok := strings.CutPrefix(l, "@cpus "); ok {
			o.HostCPUs, _ = strconv.Atoi(strings.TrimSpace(v))
			continue
		}
		rest, ok := strings.CutPrefix(l, "@j ")
		if !ok {
			continue
		}
		name, js, _ := strings.Cut(rest, " ")
		switch name {
		case "config":
			var c map[string]any
			if err := json.Unmarshal([]byte(js), &c); err != nil {
				return nil, errors.New("Proxmox nie podał konfiguracji: " + strings.TrimSpace(js))
			}
			got = true
			s := func(k string) string {
				switch v := c[k].(type) {
				case string:
					return v
				case float64:
					return strconv.FormatFloat(v, 'f', -1, 64)
				}
				return ""
			}
			n := func(k string) int { v, _ := strconv.Atoi(s(k)); return v }
			o.Hostname, o.Cores, o.Memory, o.Swap = s("hostname"), n("cores"), n("memory"), n("swap")
			if _, ok := c["memory"]; !ok {
				o.Memory = 512
			}
			if _, ok := c["swap"]; !ok {
				o.Swap = 512
			}
			o.OnBoot, o.Protect, o.Unprivileged = n("onboot") == 1, n("protection") == 1, n("unprivileged") == 1
			o.Desc = strings.TrimRight(s("description"), "\n")
			o.Tags = strings.Join(strings.FieldsFunc(s("tags"), func(r rune) bool { return r == ';' || r == ',' || r == ' ' }), " ")
			o.DNS, o.Search = s("nameserver"), s("searchdomain")
			o.startup = s("startup")
			_, st, _ := kvSplit(o.startup)
			o.Order, o.UpDelay = st["order"], st["up"]
			o.features = s("features")
			_, f, _ := kvSplit(o.features)
			o.Nesting, o.Keyctl, o.Fuse = f["nesting"] == "1", f["keyctl"] == "1", f["fuse"] == "1"
			o.net0 = s("net0")
			_, nt, _ := kvSplit(o.net0)
			o.IP, o.Gateway, o.Bridge, o.Vlan = nt["ip"], nt["gw"], nt["bridge"], vlanOf(nt["tag"])
			for k := range c {
				m := reNetKey.FindStringSubmatch(k)
				if m == nil {
					continue
				}
				_, x, _ := kvSplit(s(k))
				if x["bridge"] == "" {
					continue
				}
				n, _ := strconv.Atoi(m[1])
				o.Nets = append(o.Nets, CtNet{N: n, Name: x["name"], IP: x["ip"], Gateway: x["gw"], Bridge: x["bridge"], Vlan: vlanOf(x["tag"]), raw: s(k)})
			}
			sort.Slice(o.Nets, func(i, j int) bool { return o.Nets[i].N < o.Nets[j].N })
			_, rf, _ := kvSplit(s("rootfs"))
			if sz := rf["size"]; strings.HasSuffix(sz, "G") {
				o.DiskGB, _ = strconv.Atoi(strings.TrimSuffix(sz, "G"))
			} else {
				o.DiskOther = sz
			}
		case "status":
			var c map[string]any
			if json.Unmarshal([]byte(js), &c) == nil {
				o.Running = c["status"] == "running"
			}
		case "node":
			var c struct {
				CPU struct {
					CPUs int `json:"cpus"`
				} `json:"cpuinfo"`
			}
			if json.Unmarshal([]byte(js), &c) == nil && c.CPU.CPUs > 0 {
				o.HostCPUs = c.CPU.CPUs
			}
		case "bridges":
			var b []map[string]any
			if json.Unmarshal([]byte(js), &b) == nil {
				for _, x := range b {
					// karty fizyczne, bondy i VLAN-y nie nadają się na bridge kontenera
					if ty, _ := x["type"].(string); ty != "" && ty != "bridge" && ty != "OVSBridge" && ty != "vnet" {
						continue
					}
					if i, _ := x["iface"].(string); i != "" {
						o.Bridges = append(o.Bridges, i)
					}
				}
				sort.Strings(o.Bridges)
			}
		}
	}
	if !got {
		return nil, errors.New("brak odpowiedzi z hosta Proxmox")
	}
	// obecne muszą być na liście, nawet gdy hosta nie udało się o nią zapytać
	for _, b := range append([]string{o.Bridge}, func() (r []string) {
		for _, n := range o.Nets {
			r = append(r, n.Bridge)
		}
		return
	}()...) {
		if b != "" && !slices.Contains(o.Bridges, b) {
			o.Bridges = append(o.Bridges, b)
		}
	}
	sort.Strings(o.Bridges)
	return o, nil
}

func (a *App) ctOptsRead(id int) (*CtOpts, error) {
	if id < 100 || id > 999999999 {
		return nil, errors.New("nieprawidłowy numer kontenera")
	}
	lines, err := a.pveRead(ctParts(id))
	if err != nil {
		return nil, err
	}
	return parseCtOpts(id, lines)
}

// CtOptions – bieżące opcje kontenera
func (a *App) CtOptions(id int) (*CtOpts, error) { return a.ctOptsRead(id) }

var (
	reTag    = regexp.MustCompile(`^[a-z0-9_][a-z0-9_.+-]{0,39}$`)
	reDomain = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)
)

// CtChange – jedna zmiana do pokazania przed zapisem i po nim
type CtChange struct {
	Name    string `json:"name"`
	Old     string `json:"old"`
	New     string `json:"new"`
	Restart bool   `json:"restart,omitempty"` // zadziała po restarcie kontenera
	Risk    string `json:"risk,omitempty"`
}

// ctPlan – porównuje chciane opcje z bieżącymi; zwraca listę zmian i polecenia do wykonania
func ctPlan(cur, w *CtOpts) ([]CtChange, []string, error) {
	var ch []CtChange
	var set, del []string
	var cmds []string
	onoff := func(b bool) string {
		if b {
			return "tak"
		}
		return "nie"
	}
	b01 := func(b bool) string {
		if b {
			return "1"
		}
		return "0"
	}
	add := func(name, o, n string, restart bool, risk string) {
		ch = append(ch, CtChange{Name: name, Old: o, New: n, Restart: restart && cur.Running, Risk: risk})
	}
	if w.Hostname != cur.Hostname {
		if !reHost.MatchString(w.Hostname) {
			return nil, nil, errors.New("nazwa hosta: małe litery, cyfry i myślnik (do 63 znaków)")
		}
		add("nazwa hosta", cur.Hostname, w.Hostname, true, "")
		set = append(set, "--hostname "+quote(w.Hostname))
	}
	if w.Cores != cur.Cores {
		max := cur.HostCPUs
		if max <= 0 {
			max = 512
		}
		if w.Cores < 0 || w.Cores > max {
			return nil, nil, fmt.Errorf("rdzenie: od 1 do %d (host ma tyle wątków); 0 = bez limitu", max)
		}
		o, n := strconv.Itoa(cur.Cores), strconv.Itoa(w.Cores)
		if cur.Cores == 0 {
			o = "bez limitu"
		}
		if w.Cores == 0 {
			n = "bez limitu"
			del = append(del, "cores")
		} else {
			set = append(set, "--cores "+n)
		}
		add("rdzenie", o, n, false, "")
	}
	if w.Memory != cur.Memory {
		if w.Memory < 16 || w.Memory > 4<<20 {
			return nil, nil, errors.New("RAM: od 16 MB")
		}
		risk := ""
		if w.Memory < cur.Memory && cur.Running {
			risk = "mniej RAM-u przy działającym kontenerze – jeśli programy zajmują więcej, jądro zacznie je ubijać"
		}
		add("RAM", fmt.Sprintf("%d MB", cur.Memory), fmt.Sprintf("%d MB", w.Memory), false, risk)
		set = append(set, "--memory "+strconv.Itoa(w.Memory))
	}
	if w.Swap != cur.Swap {
		if w.Swap < 0 || w.Swap > 4<<20 {
			return nil, nil, errors.New("swap: od 0 MB")
		}
		add("swap", fmt.Sprintf("%d MB", cur.Swap), fmt.Sprintf("%d MB", w.Swap), false, "")
		set = append(set, "--swap "+strconv.Itoa(w.Swap))
	}
	if w.OnBoot != cur.OnBoot {
		add("start razem z hostem", onoff(cur.OnBoot), onoff(w.OnBoot), false, "")
		set = append(set, "--onboot "+b01(w.OnBoot))
	}
	if w.Order != cur.Order || w.UpDelay != cur.UpDelay {
		for _, v := range []string{w.Order, w.UpDelay} {
			if v != "" {
				if n, err := strconv.Atoi(v); err != nil || n < 0 || n > 86400 {
					return nil, nil, errors.New("kolejność i opóźnienie startu: liczby od 0 (albo puste)")
				}
			}
		}
		first, kv, ord := kvSplit(cur.startup)
		for k, v := range map[string]string{"order": w.Order, "up": w.UpDelay} {
			if v == "" {
				delete(kv, k)
			} else {
				kv[k] = v
			}
		}
		ns := kvJoin(first, kv, append(ord, "order", "up"))
		show := func(o, u string) string {
			if o == "" && u == "" {
				return "domyślnie"
			}
			s := "kolejność " + o
			if o == "" {
				s = "kolejność dowolna"
			}
			if u != "" {
				s += ", potem " + u + " s przerwy"
			}
			return s
		}
		add("kolejność startu", show(cur.Order, cur.UpDelay), show(w.Order, w.UpDelay), false, "")
		if ns == "" {
			del = append(del, "startup")
		} else {
			set = append(set, "--startup "+quote(ns))
		}
	}
	if w.Protect != cur.Protect {
		add("ochrona przed usunięciem", onoff(cur.Protect), onoff(w.Protect), false, "")
		set = append(set, "--protection "+b01(w.Protect))
	}
	if w.Desc != cur.Desc {
		if len(w.Desc) > 4000 || strings.ContainsAny(w.Desc, "\x00") {
			return nil, nil, errors.New("notatka: najwyżej 4000 znaków")
		}
		short := func(s string) string {
			s = strings.ReplaceAll(s, "\n", " ⏎ ")
			if len([]rune(s)) > 70 {
				s = string([]rune(s)[:70]) + "…"
			}
			if s == "" {
				return "(pusta)"
			}
			return s
		}
		add("notatka", short(cur.Desc), short(w.Desc), false, "")
		if w.Desc == "" {
			del = append(del, "description")
		} else {
			set = append(set, "--description "+quote(w.Desc))
		}
	}
	wt := strings.Fields(strings.ToLower(w.Tags))
	if strings.Join(wt, " ") != cur.Tags {
		for _, t := range wt {
			if !reTag.MatchString(t) {
				return nil, nil, errors.New("tagi: małe litery, cyfry, _ - . (rozdzielone spacją)")
			}
		}
		o, n := cur.Tags, strings.Join(wt, " ")
		if o == "" {
			o = "(brak)"
		}
		if n == "" {
			n = "(brak)"
			del = append(del, "tags")
		} else {
			set = append(set, "--tags "+quote(strings.Join(wt, ";")))
		}
		add("tagi", o, n, false, "")
	}
	if w.DNS != cur.DNS {
		for _, ip := range strings.Fields(w.DNS) {
			if net.ParseIP(ip) == nil {
				return nil, nil, errors.New("DNS: adresy IP rozdzielone spacją (puste = jak host)")
			}
		}
		n := strings.Join(strings.Fields(w.DNS), " ")
		show := func(s string) string {
			if s == "" {
				return "jak host"
			}
			return s
		}
		add("serwery DNS", show(cur.DNS), show(n), true, "")
		if n == "" {
			del = append(del, "nameserver")
		} else {
			set = append(set, "--nameserver "+quote(n))
		}
	}
	if w.Search != cur.Search {
		if w.Search != "" && !reDomain.MatchString(w.Search) {
			return nil, nil, errors.New("domena wyszukiwania: np. example.com (puste = jak host)")
		}
		show := func(s string) string {
			if s == "" {
				return "jak host"
			}
			return s
		}
		add("domena wyszukiwania", show(cur.Search), show(w.Search), true, "")
		if w.Search == "" {
			del = append(del, "searchdomain")
		} else {
			set = append(set, "--searchdomain "+quote(w.Search))
		}
	}
	if w.Nesting != cur.Nesting || w.Keyctl != cur.Keyctl || w.Fuse != cur.Fuse {
		first, kv, ord := kvSplit(cur.features)
		for k, v := range map[string]bool{"nesting": w.Nesting, "keyctl": w.Keyctl, "fuse": w.Fuse} {
			if v {
				kv[k] = "1"
			} else {
				delete(kv, k)
			}
		}
		show := func(n, k, f bool) string {
			var p []string
			for _, x := range []struct {
				on   bool
				name string
			}{{n, "nesting"}, {k, "keyctl"}, {f, "FUSE"}} {
				if x.on {
					p = append(p, x.name)
				}
			}
			if len(p) == 0 {
				return "(żadne)"
			}
			return strings.Join(p, ", ")
		}
		add("funkcje", show(cur.Nesting, cur.Keyctl, cur.Fuse), show(w.Nesting, w.Keyctl, w.Fuse), true, "")
		if ns := kvJoin(first, kv, append(ord, "nesting", "keyctl", "fuse")); ns == "" {
			del = append(del, "features")
		} else {
			set = append(set, "--features "+quote(ns))
		}
	}
	netShow := func(ip, gw, br string, vlan *int) string {
		s := ip
		if s == "" {
			s = "bez IPv4"
		}
		if gw != "" {
			s += ", brama " + gw
		}
		if vlan != nil && *vlan > 0 {
			br += ", VLAN " + strconv.Itoa(*vlan)
		}
		return s + ", " + br
	}
	const netRisk = "zmiana działa od razu – pomyłka w adresie, bramie albo bridge'u odcina kontener od sieci (wtedy poprawka tylko z konsoli Proxmoxa albo stąd)"
	gws := 0 // ile kart będzie miało bramę po zmianie
	if cur.Vlan == nil {
		cur.Vlan = new(int)
	}
	vl := vlanNew(cur.Vlan, w.Vlan)
	if w.IP != cur.IP || w.Gateway != cur.Gateway || w.Bridge != cur.Bridge || *vl != *cur.Vlan {
		if cur.net0 == "" {
			return nil, nil, errors.New("kontener nie ma karty net0 – sieć ustaw w Proxmoxie")
		}
		raw, err := netPlan(cur.net0, &w.IP, &w.Gateway, w.Bridge, cur.Bridges, *vl)
		if err != nil {
			return nil, nil, err
		}
		add("sieć (net0)", netShow(cur.IP, cur.Gateway, cur.Bridge, cur.Vlan), netShow(w.IP, w.Gateway, w.Bridge, vl), false, netRisk)
		set = append(set, "--net0 "+quote(raw))
	}
	if w.Gateway != "" {
		gws++
	}
	gwNew := false
	for _, c := range cur.Nets {
		x := c
		for _, n := range w.Nets {
			if n.N == c.N {
				x.IP, x.Gateway, x.Bridge, x.Vlan = n.IP, n.Gateway, n.Bridge, vlanNew(c.Vlan, n.Vlan)
			}
		}
		if x.IP != c.IP || x.Gateway != c.Gateway || x.Bridge != c.Bridge || *x.Vlan != *c.Vlan {
			raw, err := netPlan(c.raw, &x.IP, &x.Gateway, x.Bridge, cur.Bridges, *x.Vlan)
			if err != nil {
				return nil, nil, fmt.Errorf("net%d: %w", c.N, err)
			}
			add(fmt.Sprintf("sieć (net%d)", c.N), netShow(c.IP, c.Gateway, c.Bridge, c.Vlan), netShow(x.IP, x.Gateway, x.Bridge, x.Vlan), false, netRisk)
			set = append(set, fmt.Sprintf("--net%d %s", c.N, quote(raw)))
			gwNew = gwNew || (x.Gateway != "" && x.Gateway != c.Gateway)
		}
		if x.Gateway != "" {
			gws++
		}
	}
	if gws > 1 && (gwNew || (w.Gateway != "" && w.Gateway != cur.Gateway)) {
		for i := len(ch) - 1; i >= 0; i-- {
			if strings.HasPrefix(ch[i].Name, "sieć (") {
				ch[i].Risk = "brama na więcej niż jednej karcie – system ma jedną trasę domyślną, więc druga może się nie ustawić i start kontenera będzie czekał na sieć"
				break
			}
		}
	}
	if len(set)+len(del) > 0 {
		c := fmt.Sprintf("pct set %d %s", cur.ID, strings.Join(set, " "))
		if len(del) > 0 {
			c += " --delete " + quote(strings.Join(del, ","))
		}
		cmds = append(cmds, c)
	}
	if w.DiskGB != cur.DiskGB && w.DiskGB != 0 {
		if cur.DiskGB == 0 {
			return nil, nil, errors.New("rozmiar dysku nie jest w pełnych GB (" + cur.DiskOther + ") – zmień w Proxmoxie")
		}
		if w.DiskGB < cur.DiskGB {
			return nil, nil, errors.New("dysk można tylko powiększyć")
		}
		if w.DiskGB > cur.DiskGB+4096 {
			return nil, nil, errors.New("dysk: najwyżej o 4 TB naraz")
		}
		add("dysk (rootfs)", fmt.Sprintf("%d GB", cur.DiskGB), fmt.Sprintf("%d GB", w.DiskGB), false, "powiększenia nie da się cofnąć")
		cmds = append(cmds, fmt.Sprintf("pct resize %d rootfs %dG", cur.ID, w.DiskGB))
	}
	return ch, cmds, nil
}

// CtPlan – co się zmieni (bez wykonywania)
func (a *App) CtPlan(w *CtOpts) ([]CtChange, error) {
	cur, err := a.ctOptsRead(w.ID)
	if err != nil {
		return nil, err
	}
	ch, _, err := ctPlan(cur, w)
	return ch, err
}

// CtApply – zapis opcji; konfiguracja czytana na świeżo, więc zmiana zrobiona w międzyczasie w Proxmoxie nie zginie
func (a *App) CtApply(w *CtOpts) (map[string]any, error) {
	if a.Busy() {
		return nil, ErrBusy
	}
	cur, err := a.ctOptsRead(w.ID)
	if err != nil {
		return nil, err
	}
	ch, cmds, err := ctPlan(cur, w)
	if err != nil {
		return nil, err
	}
	return a.applyOpts(fmt.Sprintf("opcje CT %d %s", cur.ID, cur.Hostname), ch, cmds)
}

// netPlan – nowy wpis netN z bieżącego: zmienia tylko adres, bramę, bridge i VLAN, reszta (MAC, firewall) zostaje.
// Przy dhcp/manual albo braku adresu brama jest czyszczona.
func netPlan(raw string, ip, gw *string, bridge string, bridges []string, vlan int) (string, error) {
	first, kv, ord := kvSplit(raw)
	static := *ip != "dhcp" && *ip != "manual" && *ip != ""
	if static {
		a, _, err := net.ParseCIDR(*ip)
		if err != nil || a.To4() == nil {
			return "", errors.New("adres IP: w postaci 192.168.50.50/24 albo dhcp")
		}
	} else if *ip == "" && kv["ip"] != "" {
		return "", errors.New("adres IP: w postaci 192.168.50.50/24 albo dhcp")
	}
	if !static {
		*gw = ""
	} else if *gw != "" {
		g := net.ParseIP(*gw)
		_, nw, _ := net.ParseCIDR(*ip)
		if g == nil || g.To4() == nil {
			return "", errors.New("brama: adres IP albo puste")
		}
		if !nw.Contains(g) {
			return "", errors.New("brama " + *gw + " nie leży w sieci " + nw.String())
		}
	}
	if !slices.Contains(bridges, bridge) || !reName.MatchString(bridge) {
		return "", errors.New("bridge: wybierz z listy")
	}
	if vlan < 0 || vlan > maxVlan {
		return "", errVlan
	}
	if kv["bridge"] = bridge; vlan > 0 {
		kv["tag"] = strconv.Itoa(vlan)
	} else {
		delete(kv, "tag")
	}
	if *ip != "" {
		kv["ip"] = *ip
	}
	if *gw == "" {
		delete(kv, "gw")
	} else {
		kv["gw"] = *gw
	}
	return kvJoin(first, kv, append(ord, "ip", "gw", "bridge", "tag")), nil
}
