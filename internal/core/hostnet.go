package core

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Sieć hosta: które maszyny wiszą na której karcie i moście, z VLAN-em, adresem i MAC-iem. Jeden odczyt przez SSH.

// HostIf – karta, most, bond albo VLAN hosta
type HostIf struct {
	Name  string   `json:"name"`
	Kind  string   `json:"kind"` // eth bridge bond vlan
	Up    bool     `json:"up"`   // jest łącze
	Speed int      `json:"speed,omitempty"`
	MAC   string   `json:"mac,omitempty"`
	In    string   `json:"in,omitempty"`    // most albo bond, do którego należy
	Aware bool     `json:"aware,omitempty"` // most rozróżnia VLAN-y
	IPs   []string `json:"ips,omitempty"`
	GW    string   `json:"gw,omitempty"`
}

// HostGuest – maszyna i jej karty
type HostGuest struct {
	Kind string     `json:"kind"`
	ID   int        `json:"id"`
	Name string     `json:"name"`
	Run  bool       `json:"run"`
	Nets []GuestNet `json:"nets"`
}

// HostNet – cała sieć hosta
type HostNet struct {
	Ifs    []HostIf    `json:"ifs"`
	Guests []HostGuest `json:"guests"`
	At     int64       `json:"at"`
}

const hostNetMapCmd = `cd /sys/class/net || exit 1
for n in *; do case $n in lo|veth*|tap*|fwbr*|fwpr*|fwln*|bonding_masters) continue ;; esac
k=; [ ! -e "$n/device" ] || k=eth; [ ! -d "$n/bonding" ] || k=bond; [ ! -e "/proc/net/vlan/$n" ] || k=vlan; [ ! -d "$n/bridge" ] || k=bridge
[ -n "$k" ] || continue
m=$(readlink "$n/master" 2>/dev/null); echo "I|$n|$k|$(cat "$n/carrier" 2>/dev/null)|$(cat "$n/speed" 2>/dev/null)|$(cat "$n/address")|${m##*/}|$(cat "$n/bridge/vlan_filtering" 2>/dev/null)"; done
ip -o -4 addr show scope global 2>/dev/null | awk '{ print "A|" $2 "|" $4 }'
ip -4 route show default 2>/dev/null | awk '{ g = d = ""; for (i = 1; i < NF; i++) { if ($i == "via") g = $(i+1); if ($i == "dev") d = $(i+1) } print "R|" d "|" g }'
for f in /etc/pve/lxc/*.conf /etc/pve/qemu-server/*.conf; do [ -f "$f" ] || continue
k=lxc; case $f in */qemu-server/*) k=qemu ;; esac; i=${f##*/}; i=${i%.conf}; c=$(sed '/^\[/,$d' "$f"); r=0; p=
if [ $k = lxc ]; then p=$(lxc-info -n "$i" -pH 2>/dev/null); [ -z "$p" ] || r=1
else p=$(cat "/run/qemu-server/$i.pid" 2>/dev/null); [ -z "$p" ] || [ ! -d "/proc/$p" ] || r=1; fi
echo "M|$k|$i|$r|$(printf '%s\n' "$c" | sed -nE 's/^(hostname|name): *//p' | head -1)"
printf '%s\n' "$c" | sed -nE 's/^(net|ipconfig)([0-9]+): */C|\1\2|/p'
[ $r = 1 ] || continue
if [ $k = lxc ]; then printf '%s\n' "$c" | grep '^net[0-9]' | grep -qvE '[,=]ip=[0-9]|,ip=[0-9]' && nsenter -t "$p" -n ip -o -4 addr show scope global 2>/dev/null | awk '{ print "L|" $2 "|" $4 }'
else printf '%s\n' "$c" | grep -qE '^agent:.*(^agent: *1|enabled=1)' && printf 'J|%s\n' "$(timeout 6 qm guest cmd "$i" network-get-interfaces 2>/dev/null | tr -d '\n')"; fi
done
echo "@end"`

func parseHostNet(lines []string) (*HostNet, error) {
	r := &HostNet{Ifs: []HostIf{}, Guests: []HostGuest{}, At: time.Now().Unix()}
	find := func(n string) *HostIf {
		n, _, _ = strings.Cut(n, "@")
		if i := slices.IndexFunc(r.Ifs, func(x HostIf) bool { return x.Name == n }); i >= 0 {
			return &r.Ifs[i]
		}
		return nil
	}
	end := false
	conf := map[string]string{}
	var g *HostGuest
	fill := func() { // koniec opisu maszyny
		if g != nil {
			g.Nets = confNetMap(conf)
		}
		conf = map[string]string{}
	}
	type live struct {
		at      int
		name    string
		ip, raw string
	}
	var lv []live
	for _, l := range lines {
		l = strings.TrimSpace(l)
		if l == "@end" {
			end = true
			continue
		}
		k, v, _ := strings.Cut(l, "|")
		f := strings.Split(v, "|")
		switch {
		case k == "I" && len(f) == 7:
			x := HostIf{Name: f[0], Kind: f[1], Up: f[2] == "1", MAC: f[4], In: f[5], Aware: f[6] == "1"}
			if n, _ := strconv.Atoi(f[3]); n > 0 && x.Up && x.Kind != "bridge" {
				x.Speed = n
			}
			r.Ifs = append(r.Ifs, x)
		case k == "A" && len(f) == 2:
			if x := find(f[0]); x != nil {
				x.IPs = append(x.IPs, f[1])
			}
		case k == "R" && len(f) == 2:
			if x := find(f[0]); x != nil && x.GW == "" {
				x.GW = f[1]
			}
		case k == "M" && len(f) >= 4:
			fill()
			id, _ := strconv.Atoi(f[1])
			r.Guests = append(r.Guests, HostGuest{Kind: f[0], ID: id, Run: f[2] == "1", Name: f[3]})
			g = &r.Guests[len(r.Guests)-1]
		case k == "C" && len(f) >= 2:
			conf[f[0]] = f[1]
		case k == "L" && len(f) == 2:
			n, _, _ := strings.Cut(f[0], "@")
			lv = append(lv, live{at: len(r.Guests) - 1, name: n, ip: f[1]})
		case k == "J" && v != "":
			lv = append(lv, live{at: len(r.Guests) - 1, raw: v})
		}
	}
	fill()
	if !end {
		return nil, errors.New("host nie odpowiedział")
	}
	for _, x := range lv {
		if x.at < 0 {
			continue
		}
		ips := liveIPs([]byte(x.raw))
		for i := range r.Guests[x.at].Nets {
			n := &r.Guests[x.at].Nets[i]
			if n.IP != "" {
				continue
			}
			if x.raw == "" && n.Name == x.name {
				n.IP = x.ip
			} else if x.raw != "" {
				n.IP = ips[n.MAC]
			}
		}
	}
	slices.SortStableFunc(r.Guests, func(a, b HostGuest) int { return a.ID - b.ID })
	return r, nil
}

// HostNet – odczyt; starszy niż minuta odświeża się sam
func (a *App) HostNet(force bool) (*HostNet, error) {
	pve := a.Config().Pve
	if pve == "" {
		return nil, errNoPve
	}
	a.mu.Lock()
	old := a.hostNet
	a.mu.Unlock()
	if old != nil && !force && time.Now().Unix()-old.At < 60 {
		return old, nil
	}
	ctx, cancel := context.WithTimeout(a.ctx, 90*time.Second)
	defer cancel()
	var out []string
	if _, err := a.run.Run(ctx, pve, "sh -c "+quote(hostNetMapCmd), nil, func(l string) {
		if len(out) < 5000 {
			out = append(out, l)
		}
	}); err != nil {
		return nil, err
	}
	r, err := parseHostNet(out)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	a.hostNet = r
	a.mu.Unlock()
	return r, nil
}
