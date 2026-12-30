package core

import (
	"context"
	"errors"
	"strings"
	"time"
)

// Prog – program z listy „Narzędzia” w terminalu
type Prog struct {
	Pkg  string `json:"pkg"`
	Hw   bool   `json:"hw,omitempty"`   // tylko na fizycznych maszynach
	Have bool   `json:"have,omitempty"` // już jest
	None bool   `json:"none,omitempty"` // repozytorium tej maszyny go nie ma
}

// progList – pakiet i program, po którym widać, że już jest; hw: ma sens tylko na prawdziwym sprzęcie
var progList = []struct {
	pkg, bin string
	hw       bool
}{
	{"btop", "btop", false}, {"ncdu", "ncdu", false}, {"mc", "mc", false}, {"tmux", "tmux", false}, {"lsof", "lsof", false},
	{"curl", "curl", false}, {"jq", "jq", false}, {"mtr-tiny", "mtr", false}, {"bind9-dnsutils", "dig", false}, {"ripgrep", "rg", false},
	{"inxi", "inxi", true}, {"smartmontools", "smartctl", true}, {"nvme-cli", "nvme", true}, {"lm-sensors", "sensors", true}, {"s-tui", "s-tui", true},
	{"iotop-c", "iotop-c", true}, {"iptraf-ng", "iptraf-ng", true}, {"nethogs", "nethogs", true}, {"ethtool", "ethtool", true}, {"iperf3", "iperf3", true},
}

// progCheck – sam odczyt: czy jest apt, czy to maszyna wirtualna, co już jest i czego nie ma w repozytorium
func progCheck() string {
	var l []string
	for _, p := range progList {
		l = append(l, p.pkg+":"+p.bin)
	}
	return `PATH="$PATH:/usr/local/sbin:/usr/sbin:/sbin"; command -v apt-get >/dev/null 2>&1 || { echo "@noapt"; exit 0; }
v=$(systemd-detect-virt 2>/dev/null); echo "@virt ${v:-none}"
[ "$(id -u)" = 0 ] || sudo -n /usr/bin/apt-get --version >/dev/null 2>&1 || echo "@nosudo"
c=$(apt-cache policy coreutils 2>/dev/null | grep -cE "^ *Candidate: [^(]")
for x in ` + strings.Join(l, " ") + `; do p=${x%%:*}; b=${x#*:}
if command -v "$b" >/dev/null 2>&1 || dpkg-query -W -f "\${Status}" "$p" 2>/dev/null | grep -q "ok installed"; then echo "@have $p"
elif [ "$c" != 0 ] && ! apt-cache policy "$p" 2>/dev/null | grep -qE "^ *Candidate: [^(]"; then echo "@none $p"; fi; done; echo "@end"`
}

// Progs – stan programów na maszynie. Niczego nie zmienia; maszyna bez apt (np. Home Assistant) nie dostaje listy.
func (a *App) Progs(target string) (map[string]any, error) {
	spec, _, _, err := a.termTarget(target)
	if err != nil {
		return nil, err
	}
	cmd := "sh -c " + quote(progCheck())
	if id, ok := strings.CutPrefix(target, "ct:"); ok {
		cmd = "pct exec " + id + " -- " + cmd + " </dev/null"
	}
	ctx, cancel := context.WithTimeout(a.ctx, 40*time.Second)
	defer cancel()
	var out []string
	if _, err := a.run.Run(ctx, spec, cmd, nil, func(l string) {
		if len(out) < 200 {
			out = append(out, strings.TrimSpace(l))
		}
	}); err != nil {
		return nil, err
	}
	return parseProgs(out, spec == a.Config().Pve && !strings.HasPrefix(target, "ct:"))
}

func parseProgs(out []string, pve bool) (map[string]any, error) {
	have, none := map[string]bool{}, map[string]bool{}
	virt, sudo, end := "", true, false
	for _, l := range out {
		k, v, _ := strings.Cut(l, " ")
		switch k {
		case "@noapt":
			return map[string]any{"apt": false}, nil
		case "@virt":
			virt = v
		case "@nosudo":
			sudo = false
		case "@have":
			have[v] = true
		case "@none":
			none[v] = true
		case "@end":
			end = true
		}
	}
	if !end {
		return nil, errors.New("maszyna nie odpowiedziała na sprawdzenie programów")
	}
	list := []Prog{}
	for _, p := range progList {
		if p.hw && virt != "none" {
			continue
		}
		list = append(list, Prog{Pkg: p.pkg, Hw: p.hw, Have: have[p.pkg], None: none[p.pkg]})
	}
	return map[string]any{"apt": true, "virt": virt, "sudo": sudo, "pve": pve, "list": list}, nil
}

// ProgsInstall – dokłada zaznaczone programy na jednej maszynie; przebieg w okienku na dole, jak przy aktualizacji
func (a *App) ProgsInstall(target string, pkgs []string) error {
	spec, _, title, err := a.termTarget(target)
	if err != nil {
		return err
	}
	var want []string
	for _, p := range progList { // tylko programy z listy, każdy raz
		for _, x := range pkgs {
			if x == p.pkg {
				want = append(want, x)
				break
			}
		}
	}
	if len(want) == 0 {
		return errors.New("nic nie zaznaczono")
	}
	return a.toolOn(target, spec, title, "Instalacja programów", "progs|"+strings.Join(want, " "))
}

// ComposeInstall – dokłada polecenie docker compose tam, gdzie go nie ma (Portainer nosi własne w sobie)
func (a *App) ComposeInstall(target string) error {
	spec, _, title, err := a.termTarget(target)
	if err != nil {
		return err
	}
	return a.toolOn(target, spec, title, "Instalacja docker compose", "compose")
}

func (a *App) toolOn(target, spec, title, name, tool string) error {
	id, ct := strings.CutPrefix(target, "ct:")
	kind := "CT"
	if !ct {
		id, kind = "", a.kindOf(spec)
	}
	var m *Machine
	for _, x := range a.Machines() {
		x := x
		if x.Kind == kind && x.ID == id && (ct || x.Target == spec) {
			m = &x
		}
	}
	if m == nil { // jeszcze nie sprawdzana
		m = newMachine(spec, kind, id, strings.TrimPrefix(title, "CT "+id+" "))
	}
	j, err := a.startJob("tool", name)
	if err != nil {
		return err
	}
	a.mu.Lock()
	j.Queue = append(j.Queue, &QItem{Key: m.Key, Kind: m.Kind, ID: m.ID, Name: m.Name, State: "wait", Steps: []Step{}, Log: []string{}, Count: -1})
	a.mu.Unlock()
	go a.doUpgrade(j, []*Machine{m}, "tool", map[string]string{m.Key: "TOOL=" + tool})
	a.changed()
	return nil
}
