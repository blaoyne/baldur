package core

import (
	"context"
	"errors"
	"net"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Co działa na maszynie: kontenery Dockera i usługi systemd z portami. Czytane dopiero po rozwinięciu maszyny, sam odczyt.

// AppCt – kontener Dockera
type AppCt struct {
	Name   string `json:"name"`
	State  string `json:"state"` // running exited restarting paused created dead
	Health string `json:"health,omitempty"`
	Code   int    `json:"code,omitempty"`
	Since  int64  `json:"since,omitempty"` // od kiedy działa albo od kiedy stoi
	Ports  []int  `json:"ports,omitempty"`
	Image  string `json:"image,omitempty"`
	Proj   string `json:"proj,omitempty"` // stack; puste = kontener bez pliku compose
}

// AppUnit – usługa systemd
type AppUnit struct {
	Name   string `json:"name"`
	Desc   string `json:"desc,omitempty"`
	Failed bool   `json:"failed,omitempty"`
	Sys    bool   `json:"sys,omitempty"` // zwykła usługa systemu, w interfejsie zwinięta
	Ports  []int  `json:"ports,omitempty"`
}

// Apps – wynik dla jednej maszyny. Docker: "" (nie ma), "ok" albo "err" (jest, ale nie odpowiada temu użytkownikowi)
type Apps struct {
	Docker string     `json:"docker"`
	Cts    []AppCt    `json:"cts"`
	Stacks []AppStack `json:"stacks,omitempty"`
	Units  []AppUnit  `json:"units"`
	Nets   []GuestNet `json:"nets,omitempty"` // tylko maszyny łączone po SSH
	At     int64      `json:"at"`
}

// Zdrowie osobno, z „docker ps”: w inspect kontener bez healthchecka nie ma pola Health i Docker pomija wtedy całą linię.
const appsCmd = `PATH="$PATH:/usr/local/bin:/usr/sbin:/sbin"
if command -v docker >/dev/null 2>&1; then
	if ids=$(timeout 15 docker ps -aq --no-trunc 2>/dev/null); then echo "@docker ok"; else echo "@docker err"; ids=; fi
	[ -z "$ids" ] || timeout 20 docker inspect --format 'C|{{.Id}}|{{.Name}}|{{.State.Status}}|{{.State.ExitCode}}|{{.State.StartedAt}}|{{.State.FinishedAt}}||{{range $p, $b := .NetworkSettings.Ports}}{{range $b}}{{.HostIp}}#{{.HostPort}},{{end}}{{end}}|{{.Config.Image}}|{{index .Config.Labels "com.docker.compose.project"}}|{{index .Config.Labels "com.docker.compose.project.working_dir"}}|{{index .Config.Labels "com.docker.compose.project.config_files"}}|{{index .Config.Labels "com.docker.compose.project.environment_file"}}' $ids 2>/dev/null
	[ -z "$ids" ] || timeout 20 docker inspect --format '{{index .Config.Labels "com.docker.compose.project.config_files"}}' $ids 2>/dev/null | sort -u | while read -r f; do [ -n "$f" ] && [ -f "$f" ] && echo "F|$f"; done
	[ -z "$ids" ] || timeout 15 docker ps -a --no-trunc --format 'H|{{.ID}}|{{.Status}}' 2>/dev/null
fi
for s in running failed; do timeout 10 systemctl list-units --type=service --state=$s --no-legend --plain --no-pager 2>/dev/null | head -200 | sed "s/^/U|$s|/"; done
ss -Htlnp 2>/dev/null | head -300 | while read -r a b c la pa rest; do
	pid=$(printf '%s' "$rest" | sed -nE 's/.*pid=([0-9]+).*/\1/p'); [ -n "$pid" ] || continue
	echo "P|$la|$(sed -nE 's#.*/(docker[-/][0-9a-f]{12,64}|[^/]+\.service).*#\1#p' "/proc/$pid/cgroup" 2>/dev/null | head -1)"
done
echo "@end"`

// reSysUnit – usługi, które ma prawie każda maszyna; reszta to to, co ktoś na niej postawił
var reSysUnit = regexp.MustCompile(`^(systemd-|user(-runtime-dir)?@|(serial-|container-|console-)?getty|dbus|cron$|anacron|ssh|rsyslog|polkit|udisks|upower|networking$|ifup|NetworkManager|ModemManager|wpa_supplicant|networkd-|postfix|exim4|unattended-upgrades|apt-|dpkg-|man-db|logrotate|accounts-daemon|multipathd|snapd|irqbalance|qemu-guest-agent|qmeventd|lvm2|dm-event|blk-|keyboard-setup|console-setup|kmod|apparmor|chrony|ntp|smart|zfs|zed$|rpc|nfs|nfsdcld|gssproxy|lxc|pve-|pvedaemon|pvestatd|pvescheduler|pvefw|pvebanner|spiceproxy|watchdog-mux|corosync|rrdcached|ksmtuned|iscsid|open-iscsi|containerd|docker$|e2scrub|fstrim|thermald|avahi|bluetooth|gpm|mdmonitor|sysstat|proxmox-firewall|proxmox-network|proxmox-regenerate|proxmox-boot|sysfsutils|lm-sensors|fancontrol|rsync$|rtkit|colord|packagekit|cloud-|finalrd|ufw|nftables|haveged|rng)`)

// „Up 3 hours (healthy)”, „(unhealthy)”, „(health: starting)”
var reHealth = regexp.MustCompile(`\((?:health: )?(healthy|unhealthy|starting)\)$`)

func parseApps(lines []string) (*Apps, error) {
	r := &Apps{Cts: []AppCt{}, Units: []AppUnit{}, At: time.Now().Unix()}
	ids := []string{}
	unit := map[string]int{}
	end := false
	add := func(l []int, p int) []int {
		if p > 0 && !slices.Contains(l, p) {
			l = append(l, p)
			sort.Ints(l)
		}
		return l
	}
	type port struct {
		p  int
		by string
	}
	var ports []port
	have, seen := map[string]bool{}, map[string]bool{}
	type proj struct{ name, dir, files, env string }
	var projs []proj
	for _, l := range lines {
		l = strings.TrimSpace(l)
		switch {
		case l == "@end":
			end = true
		case strings.HasPrefix(l, "@docker "):
			r.Docker = l[8:]
		case strings.HasPrefix(l, "C|"):
			f := strings.Split(l, "|")
			if len(f) < 9 {
				continue
			}
			c := AppCt{Name: strings.TrimPrefix(f[2], "/"), State: f[3], Health: f[7]}
			c.Code, _ = strconv.Atoi(f[4])
			when := f[5]
			if c.State != "running" {
				when = f[6]
			} else {
				c.Code = 0
			}
			if t, err := time.Parse(time.RFC3339Nano, when); err == nil && t.Year() > 2000 {
				c.Since = t.Unix()
			}
			for _, x := range strings.Split(f[8], ",") {
				if ip, p, ok := strings.Cut(x, "#"); ok && !loopback(ip) {
					n, _ := strconv.Atoi(p)
					c.Ports = add(c.Ports, n)
				}
			}
			if len(f) >= 14 {
				c.Image, c.Proj = f[9], strings.TrimPrefix(f[10], "<no value>")
				if c.Proj != "" && !seen[c.Proj] {
					seen[c.Proj] = true
					projs = append(projs, proj{c.Proj, f[11], f[12], strings.TrimPrefix(f[13], "<no value>")})
				}
			}
			r.Cts, ids = append(r.Cts, c), append(ids, f[1])
		case strings.HasPrefix(l, "F|"):
			have[l[2:]] = true
		case strings.HasPrefix(l, "H|"):
			if f := strings.SplitN(l, "|", 3); len(f) == 3 {
				if i := slices.Index(ids, f[1]); i >= 0 {
					if h := reHealth.FindStringSubmatch(f[2]); h != nil {
						r.Cts[i].Health = h[1]
					}
				}
			}
		case strings.HasPrefix(l, "U|"):
			f := strings.SplitN(l, "|", 3)
			w := strings.Fields(f[2])
			if len(f) < 3 || len(w) < 4 || !strings.HasSuffix(w[0], ".service") {
				continue
			}
			n := strings.TrimSuffix(w[0], ".service")
			if _, ok := unit[n]; ok {
				continue
			}
			unit[n] = len(r.Units)
			r.Units = append(r.Units, AppUnit{Name: unescUnit(n), Desc: strings.Join(w[4:], " "), Failed: f[1] == "failed", Sys: reSysUnit.MatchString(n)})
		case strings.HasPrefix(l, "N|"), strings.HasPrefix(l, "G|"):
			r.Nets = hostNetLine(r.Nets, l)
		case strings.HasPrefix(l, "P|"):
			f := strings.Split(l, "|")
			i := -1
			if len(f) == 3 {
				i = strings.LastIndex(f[1], ":")
			}
			if i < 0 || loopback(strings.Trim(f[1][:i], "[]")) {
				continue
			}
			if p, err := strconv.Atoi(f[1][i+1:]); err == nil {
				ports = append(ports, port{p, f[2]})
			}
		}
	}
	if !end {
		return nil, errors.New("maszyna nie odpowiedziała")
	}
	for _, p := range projs {
		r.Stacks = append(r.Stacks, AppStack{Name: p.name, Dir: p.dir, Why: stackWhy(p.files, p.env, have)})
	}
	sort.Slice(r.Stacks, func(i, k int) bool { return r.Stacks[i].Name < r.Stacks[k].Name })
	for _, p := range ports {
		if id, ok := strings.CutPrefix(p.by, "docker"); ok && len(id) > 12 { // kontener w sieci hosta
			for i := range ids {
				if strings.HasPrefix(ids[i], id[1:]) {
					r.Cts[i].Ports = add(r.Cts[i].Ports, p.p)
				}
			}
			continue
		}
		n := strings.TrimSuffix(p.by, ".service")
		if i, ok := unit[n]; ok && n != "docker" && n != "containerd" {
			r.Units[i].Ports = add(r.Units[i].Ports, p.p)
		}
	}
	sort.SliceStable(r.Cts, func(i, k int) bool {
		a, b := r.Cts[i].State != "running", r.Cts[k].State != "running"
		if a != b {
			return a
		}
		return strings.ToLower(r.Cts[i].Name) < strings.ToLower(r.Cts[k].Name)
	})
	sort.SliceStable(r.Units, func(i, k int) bool {
		if r.Units[i].Failed != r.Units[k].Failed {
			return r.Units[i].Failed
		}
		return strings.ToLower(r.Units[i].Name) < strings.ToLower(r.Units[k].Name)
	})
	return r, nil
}

var reUnitEsc = regexp.MustCompile(`\\x[0-9a-fA-F]{2}`)

// unescUnit – systemd zapisuje w nazwach „-” jako „\x2d”
func unescUnit(n string) string {
	return reUnitEsc.ReplaceAllStringFunc(n, func(s string) string {
		b, _ := strconv.ParseUint(s[2:], 16, 8)
		if b < 32 || b > 126 {
			return s
		}
		return string(rune(b))
	})
}

func loopback(ip string) bool {
	if i := strings.IndexByte(ip, '%'); i >= 0 { // „127.0.0.53%lo”
		ip = ip[:i]
	}
	x := net.ParseIP(ip)
	return x != nil && x.IsLoopback()
}

// Apps – kontenery i usługi jednej maszyny („ct:101” albo „host:<spec>”)
func (a *App) Apps(target string) (*Apps, error) {
	spec, _, _, err := a.termTarget(target)
	if err != nil {
		return nil, err
	}
	cmd := "sh -c " + quote(hostNetCmd+"\n"+appsCmd)
	if id, ok := strings.CutPrefix(target, "ct:"); ok {
		cmd = "pct exec " + id + " -- sh -c " + quote(appsCmd) + " </dev/null"
	}
	ctx, cancel := context.WithTimeout(a.ctx, 60*time.Second)
	defer cancel()
	var out []string
	if _, err := a.run.Run(ctx, spec, cmd, nil, func(l string) {
		if len(out) < 1000 {
			out = append(out, l)
		}
	}); err != nil {
		return nil, err
	}
	return parseApps(out)
}

// viewApps – to samo dla konta podglądu: nazwy i stan, bez portów i opisów
func viewApps(r *Apps) *Apps {
	o := &Apps{Docker: r.Docker, Cts: []AppCt{}, Units: []AppUnit{}, At: r.At}
	for _, c := range r.Cts {
		c.Ports, c.Image = nil, ""
		o.Cts = append(o.Cts, c)
	}
	for _, u := range r.Units {
		u.Ports, u.Desc = nil, ""
		o.Units = append(o.Units, u)
	}
	return o
}

// destPort – port, na który reverse proxy kieruje adres; sam „http://host” to 80, „https://host” 443, bez schematu nie wiadomo
func destPort(d string) int {
	def := 0
	if i := strings.Index(d, "://"); i >= 0 {
		def = map[string]int{"http": 80, "https": 443}[strings.ToLower(d[:i])]
		d = d[i+3:]
	}
	d, _, _ = strings.Cut(d, "/")
	if _, p, err := net.SplitHostPort(d); err == nil {
		if n, err := strconv.Atoi(p); err == nil {
			return n
		}
	}
	return def
}
