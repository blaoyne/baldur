package core

import (
	"context"
	"encoding/json"
	"net/netip"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/blaoyne/baldur/internal/pveapi"
)

// Adresy maszyny na jej karcie: każda karta sieciowa z adresem, VLAN-em, bramą i mostem.

// GuestNet – jedna karta sieciowa
type GuestNet struct {
	Name string `json:"name"` // eth0, net0
	IP   string `json:"ip,omitempty"`
	DHCP bool   `json:"dhcp,omitempty"`
	VLAN int    `json:"vlan,omitempty"`
	GW   string `json:"gw,omitempty"`
	Br   string `json:"br,omitempty"`
	MAC  string `json:"mac,omitempty"`
	Off  bool   `json:"off,omitempty"` // karta odłączona w Proxmoxie (link_down)
	N    int    `json:"n"`             // numer karty: net0 → 0
}

var reNetNum = regexp.MustCompile(`^net(\d+)$`)
var reHwAddr = regexp.MustCompile(`(?i)^([0-9a-f]{2}:){5}[0-9a-f]{2}$`)

// confNets – karty z konfiguracji LXC albo VM
func confNets(raw json.RawMessage) []GuestNet {
	var c map[string]any
	if json.Unmarshal(raw, &c) != nil {
		return nil
	}
	m := map[string]string{}
	for k, v := range c {
		if s, ok := v.(string); ok {
			m[k] = s
		}
	}
	return confNetMap(m)
}

func confNetMap(c map[string]string) []GuestNet {
	type kv struct {
		n int
		v string
	}
	var l []kv
	for k, v := range c {
		if m := reNetNum.FindStringSubmatch(k); m != nil {
			n, _ := strconv.Atoi(m[1])
			l = append(l, kv{n, v})
		}
	}
	sort.Slice(l, func(i, j int) bool { return l[i].n < l[j].n })
	out := []GuestNet{}
	for _, x := range l {
		g := GuestNet{Name: "net" + strconv.Itoa(x.n), N: x.n}
		ci := c["ipconfig"+strconv.Itoa(x.n)] // cloud-init w maszynie wirtualnej
		for _, p := range strings.Split(x.v+","+ci, ",") {
			k, v, _ := strings.Cut(p, "=")
			switch {
			case k == "name":
				g.Name = v
			case k == "bridge":
				g.Br = v
			case k == "link_down":
				g.Off = v == "1"
			case k == "gw":
				g.GW = v
			case k == "tag":
				g.VLAN, _ = strconv.Atoi(v)
			case k == "ip" && v == "dhcp":
				g.DHCP = true
			case k == "ip" && v != "manual":
				g.IP = v
			case reHwAddr.MatchString(v):
				g.MAC = strings.ToLower(v)
			}
		}
		out = append(out, g)
	}
	return out
}

// liveIPs – adres MAC → pierwszy adres IPv4; rozumie listę z kontenera i odpowiedź agenta maszyny wirtualnej
func liveIPs(raw []byte) map[string]string {
	type addr struct {
		IP     string `json:"ip-address"`
		Type   string `json:"ip-address-type"`
		Prefix any    `json:"prefix"`
	}
	type iface struct {
		MAC   string `json:"hwaddr"`
		MAC2  string `json:"hardware-address"`
		Inet  string `json:"inet"`
		Addrs []addr `json:"ip-addresses"`
	}
	var l []iface
	if json.Unmarshal(raw, &l) != nil {
		var w struct{ Result []iface }
		if json.Unmarshal(raw, &w) != nil {
			return nil
		}
		l = w.Result
	}
	out := map[string]string{}
	for _, x := range l {
		mac := strings.ToLower(x.MAC + x.MAC2)
		if len(mac) > 17 {
			mac = mac[:17]
		}
		ip := x.Inet
		for _, a := range x.Addrs {
			if v, err := netip.ParseAddr(a.IP); err == nil && v.Is4() && ip == "" {
				ip = a.IP
				if p, _ := json.Marshal(a.Prefix); len(p) > 0 && string(p) != "null" {
					ip += "/" + strings.Trim(string(p), `"`)
				}
			}
		}
		if mac != "" && ip != "" && out[mac] == "" {
			out[mac] = ip
		}
	}
	return out
}

// guestNets – adresy stałe z konfiguracji, pozostałe z działającej maszyny (kontener: API, maszyna wirtualna: agent)
func (a *App) guestNets(c *pveapi.Client, path, kind string, id int) ([]GuestNet, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	raw, err := c.Get(ctx, path+"/config")
	if err != nil {
		return nil, err
	}
	l := confNets(raw)
	need := false
	for _, x := range l {
		need = need || x.IP == ""
	}
	if !need {
		return l, nil
	}
	var live map[string]string
	if kind == "lxc" {
		if raw, err := c.Get(ctx, path+"/interfaces"); err == nil {
			live = liveIPs(raw)
		}
	} else if pve := a.Config().Pve; pve != "" {
		var b strings.Builder
		if code, err := a.run.Run(ctx, pve, "timeout 8 qm guest cmd "+strconv.Itoa(id)+" network-get-interfaces 2>/dev/null", nil, func(s string) { b.WriteString(s + "\n") }); err == nil && code == 0 {
			live = liveIPs([]byte(b.String()))
		}
	}
	for i := range l {
		if l[i].IP == "" {
			l[i].IP = live[l[i].MAC]
		}
	}
	return l, nil
}

// hostNetCmd – adresy maszyny, z którą Baldur łączy się po SSH; bez kart, które tworzy Docker
const hostNetCmd = `ip -o -4 addr show scope global 2>/dev/null | awk '{ print "N|" $2 "|" $4 "|" (/ dynamic /) }'
ip -4 route show default 2>/dev/null | awk '{ g = d = ""; for (i = 1; i < NF; i++) { if ($i == "via") g = $(i+1); if ($i == "dev") d = $(i+1) } print "G|" d "|" g }'`

var reVirtIf = regexp.MustCompile(`^(docker|br-|veth|virbr|lxc|cni|flannel|cali|podman)`)
var reVlanIf = regexp.MustCompile(`\.(\d{1,4})$`)

func hostNetLine(l []GuestNet, s string) []GuestNet {
	f := strings.Split(s, "|")
	switch {
	case f[0] == "N" && len(f) == 4 && !reVirtIf.MatchString(f[1]):
		g := GuestNet{Name: f[1], IP: f[2], DHCP: f[3] == "1"}
		if m := reVlanIf.FindStringSubmatch(f[1]); m != nil {
			g.VLAN, _ = strconv.Atoi(m[1])
		}
		l = append(l, g)
	case f[0] == "G" && len(f) == 3:
		for i := range l {
			if l[i].Name == f[1] && l[i].GW == "" {
				l[i].GW = f[2]
				break
			}
		}
	}
	return l
}
