package core

import (
	"encoding/json"
	"net"
	"regexp"
	"strconv"
	"strings"
)

// Pkg – jeden pakiet do aktualizacji.
type Pkg struct {
	Name string `json:"name"`
	Old  string `json:"old"`
	New  string `json:"new"`
	Src  string `json:"src"`
}

// Machine – wynik sprawdzenia albo aktualizacji jednej maszyny.
type Machine struct {
	Key      string   `json:"key"`    // "PVE|root@pve1…|" albo "CT|root@pve1…|101"
	Target   string   `json:"target"` // ssh, przez który się do niej dostajemy
	Kind     string   `json:"kind"`   // PVE PBS HOST CT
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Os       string   `json:"os"`
	Product  string   `json:"product"`
	Count    int      `json:"count"` // -1 = nie wiadomo
	Security int      `json:"security"`
	Packages []Pkg    `json:"packages"`
	Removes  []Pkg    `json:"removes,omitempty"`  // pakiety, które aktualizacja usunie (Name, Old)
	Restarts []string `json:"restarts,omitempty"` // usługi używające plików, które aktualizacja wymieni (tylko po sprawdzeniu)
	WillBoot string   `json:"willBoot,omitempty"` // „jądro” albo „system”: po aktualizacji przyda się restart maszyny
	Reboot   string   `json:"reboot"`
	Skipped  string   `json:"skipped"`
	Errors   []string `json:"errors"`
	Warn     []string `json:"warn"`
	Upgraded int      `json:"upgraded"`
	Snapshot string   `json:"snapshot"`
	Hostname string   `json:"hostname"`
	Failed   bool     `json:"failed"`
	LogPath  string   `json:"logPath"`
	// Note, Free – wynik narzędzia (np. „zwolni 412 MB”, rozmiar pamięci podręcznej apt w bajtach)
	Note string `json:"note,omitempty"`
	Free int64  `json:"free,omitempty"`
}

func MachineKey(kind, target, id string) string { return kind + "|" + target + "|" + id }

func newMachine(target, kind, id, name string) *Machine {
	return &Machine{Key: MachineKey(kind, target, id), Target: target, Kind: kind, ID: id, Name: name,
		Count: -1, Upgraded: -1, Packages: []Pkg{}, Errors: []string{}, Warn: []string{}}
}

func (m *Machine) Label() string {
	if m.Kind == "CT" {
		return "CT " + m.ID + " " + m.Name
	}
	return m.Kind + " " + m.Name
}

func (m *Machine) fail(msg string) {
	m.Errors = append(m.Errors, msg)
	m.Failed = true
}

// VM – maszyna wirtualna (Baldur jej nie aktualizuje, tylko pokazuje).
type VM struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Name   string `json:"name"`
}

// ---------------------------------------------------------------- parser protokołu baldur.sh

// Events – co parser zgłasza w trakcie (do widoku zadania na żywo).
type Events struct {
	Machine func(m *Machine)           // "@# …" – zaczyna się maszyna
	Step    func(m *Machine, s string) // "@@ …" – nowy krok
	Line    func(m *Machine, s string) // "@: …" – linia z apt
	Warn    func(m *Machine, s string) // "@w …"
	Error   func(m *Machine, s string) // "@! …"
	Done    func(m *Machine)           // "@done"
	Info    func(k, v string)          // "@= log …" itp. poza maszyną
}

type parser struct {
	target, kindSelf string
	ev               Events
	res              []*Machine
	cur              *Machine
	cts, vms         []VM
	other            []string
	ended            bool
	endCode          int
}

func newParser(target, kindSelf string, ev Events) *parser {
	return &parser{target: target, kindSelf: kindSelf, ev: ev}
}

var (
	reMach = regexp.MustCompile(`^@# (\S+) ?(.*)$`)
	reKV   = regexp.MustCompile(`^@= (\S+) ?(.*)$`)
	reList = regexp.MustCompile(`^@(ct|vm) (\d+) (\S+) ?(.*)$`)
)

func (p *parser) feed(l string) {
	m := p.cur
	switch {
	case reMach.MatchString(l):
		g := reMach.FindStringSubmatch(l)
		if g[1] == "self" {
			m = newMachine(p.target, p.kindSelf, "", g[2])
		} else {
			m = newMachine(p.target, "CT", strings.TrimPrefix(g[1], "ct"), g[2])
		}
		p.res = append(p.res, m)
		p.cur = m
		if p.ev.Machine != nil {
			p.ev.Machine(m)
		}
	case strings.HasPrefix(l, "@@ "):
		if p.ev.Step != nil {
			p.ev.Step(m, l[3:])
		}
	case strings.HasPrefix(l, "@:"):
		if p.ev.Line != nil {
			p.ev.Line(m, strings.TrimPrefix(strings.TrimPrefix(l, "@:"), " "))
		}
	case reKV.MatchString(l):
		g := reKV.FindStringSubmatch(l)
		k, v := g[1], g[2]
		if m != nil {
			switch k {
			case "os":
				m.Os = v
			case "product":
				m.Product = v
			case "count":
				m.Count, _ = strconv.Atoi(v)
			case "security":
				m.Security, _ = strconv.Atoi(v)
			case "reboot":
				m.Reboot = v
			case "willboot":
				if m.WillBoot == "" { // jądro idzie pierwsze i jest ważniejsze
					m.WillBoot = v
				}
			case "skipped":
				m.Skipped = v
			case "upgraded":
				m.Upgraded, _ = strconv.Atoi(v)
			case "snapshot":
				m.Snapshot = v
			case "hostname":
				m.Hostname = v
			case "log":
				m.LogPath = v
			case "note":
				m.Note = v
			case "free", "trimmed": // do odzyskania, a po wykonaniu – odzyskane
				m.Free, _ = strconv.ParseInt(v, 10, 64)
			}
		}
		if p.ev.Info != nil {
			p.ev.Info(k, v)
		}
	case strings.HasPrefix(l, "@p "):
		if m != nil {
			pk := Pkg{}
			if strings.Contains(l, "|") {
				f := strings.SplitN(l[3:], "|", 4)
				for len(f) < 4 {
					f = append(f, "")
				}
				pk = Pkg{Name: f[0], Old: f[1], New: f[2], Src: strings.TrimSpace(f[3])}
				if pk.Name != "" {
					m.Packages = append(m.Packages, pk)
				}
				break
			}
			f := strings.Fields(l[3:])
			switch len(f) {
			case 0:
			case 1:
				pk.Name = f[0]
			case 2:
				pk.Name, pk.New = f[0], f[1]
			default:
				pk.Name, pk.Old, pk.New = f[0], f[1], f[2]
			}
			if pk.Name != "" {
				m.Packages = append(m.Packages, pk)
			}
		}
	case strings.HasPrefix(l, "@n "):
		if v := strings.TrimSpace(l[3:]); m != nil && v != "" && len(m.Restarts) < 200 {
			m.Restarts = append(m.Restarts, v)
		}
	case strings.HasPrefix(l, "@r "):
		if m != nil {
			n, v, _ := strings.Cut(l[3:], "|")
			if n = strings.TrimSpace(n); n != "" {
				m.Removes = append(m.Removes, Pkg{Name: n, Old: strings.TrimSpace(v)})
			}
		}
	case strings.HasPrefix(l, "@! "):
		if m != nil {
			m.fail(l[3:])
		} else {
			p.other = append(p.other, l[3:])
		}
		if p.ev.Error != nil {
			p.ev.Error(m, l[3:])
		}
	case strings.HasPrefix(l, "@w "):
		if m != nil {
			m.Warn = append(m.Warn, l[3:])
		}
		if p.ev.Warn != nil {
			p.ev.Warn(m, l[3:])
		}
	case l == "@done":
		if p.ev.Done != nil && m != nil {
			p.ev.Done(m)
		}
	case reList.MatchString(l):
		g := reList.FindStringSubmatch(l)
		v := VM{ID: g[2], Status: g[3], Name: g[4]}
		if g[1] == "ct" {
			p.cts = append(p.cts, v)
		} else {
			p.vms = append(p.vms, v)
		}
	case strings.HasPrefix(l, "@end"):
		p.ended = true
		p.endCode, _ = strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(l, "@end")))
	default:
		p.other = append(p.other, l)
	}
}

// finish – połączenie się skończyło; gdy nie było "@end", to błąd połączenia/klucza.
func (p *parser) finish(err error, code int) []*Machine {
	if p.ended {
		return p.res
	}
	var msg string
	if err != nil {
		msg = err.Error()
	}
	if msg == "" {
		var tail []string
		for _, o := range p.other {
			if strings.TrimSpace(o) != "" {
				tail = append(tail, strings.TrimSpace(o))
			}
		}
		if len(tail) > 3 {
			tail = tail[len(tail)-3:]
		}
		msg = strings.Join(tail, " | ")
	}
	if msg == "" {
		msg = "połączenie skończyło się kodem " + strconv.Itoa(code)
	}
	if len(p.res) == 0 {
		m := newMachine(p.target, p.kindSelf, "", hostOf(p.target))
		m.fail(msg)
		p.res = append(p.res, m)
		if p.ev.Error != nil {
			p.ev.Error(m, msg)
		}
	} else {
		last := p.res[len(p.res)-1]
		last.fail("połączenie przerwane: " + msg)
		if p.ev.Error != nil {
			p.ev.Error(last, "połączenie przerwane: "+msg)
		}
	}
	return p.res
}

// hostOf – „root@nas.example.com” → „nas”; adres IP zostaje cały
func hostOf(target string) string {
	h := target
	if i := strings.LastIndex(h, "@"); i >= 0 {
		h = h[i+1:]
	}
	ip := h
	if x, _, err := net.SplitHostPort(h); err == nil {
		ip = x
	}
	if ip = strings.Trim(ip, "[]"); net.ParseIP(ip) != nil {
		return ip
	}
	if i := strings.Index(h, "."); i > 0 {
		h = h[:i]
	}
	return h
}

// ---------------------------------------------------------------- stan (pulpit)

type Res struct {
	VMID    json.Number `json:"vmid"`
	Name    string      `json:"name"`
	Type    string      `json:"type"`
	Status  string      `json:"status"`
	CPU     float64     `json:"cpu"`
	Mem     float64     `json:"mem"`
	MaxMem  float64     `json:"maxmem"`
	Uptime  float64     `json:"uptime"`
	Onboot  *bool       `json:"onboot,omitempty"`
	Updates *CtUp       `json:"updates,omitempty"`
}

type CtUp struct {
	N       int   `json:"n"`
	Sec     int   `json:"sec"`
	Reboot  bool  `json:"reboot"`
	LastApt int64 `json:"lastApt"`
}

type Stor struct {
	Name  string  `json:"name"`
	Type  string  `json:"type"`
	Total float64 `json:"total"`
	Used  float64 `json:"used"`
}

// Temp – czujnik temperatury (°C); Crit – próg z czujnika (0 = brak)
type Temp struct {
	Chip  string  `json:"chip"`
	Label string  `json:"label"`
	C     float64 `json:"c"`
	Crit  float64 `json:"crit"`
}

type HostStatus struct {
	Target string              `json:"target"`
	Kind   string              `json:"kind"`
	Kv     map[string]string   `json:"kv"`
	Res    []*Res              `json:"res"`
	Stor   []Stor              `json:"stor"`
	Ds     []Stor              `json:"ds"`
	Temps  []Temp              `json:"temps"`
	Snaps  map[string][]string `json:"snaps,omitempty"` // kontener → migawki Baldura sprzed aktualizacji, od najnowszej
	Stale  bool                `json:"stale,omitempty"` // wczytany z dysku po restarcie Baldura
	Err    string              `json:"err"`
	RttMs  float64             `json:"rttMs"` // czas odpowiedzi stałego połączenia SSH
	At     int64               `json:"at"`
	ctUp   map[string]*CtUp
	onboot map[string]bool
}

var (
	reStor   = regexp.MustCompile(`^@stor (\S+) (\S+) (\d+) (\d+)$`)
	reDs     = regexp.MustCompile(`^@ds (\S+) (\d+) (\d+)$`)
	reCtUp   = regexp.MustCompile(`^@ctup (\d+) (\d+) (\d)(?: (\d+))?(?: (\d+))?$`)
	reSnapL  = regexp.MustCompile(`^@snap (\d+) (baldur\d{12})$`)
	reOnboot = regexp.MustCompile(`^@onboot (\d+) ?(\d*)$`)
)

func parseStatus(target, kind string, lines []string) *HostStatus {
	s := &HostStatus{Target: target, Kind: kind, Kv: map[string]string{}, Res: []*Res{}, Stor: []Stor{}, Ds: []Stor{}, Temps: []Temp{},
		ctUp: map[string]*CtUp{}, onboot: map[string]bool{}}
	ended := false
	var other []string
	for _, l := range lines {
		switch {
		case reKV.MatchString(l):
			g := reKV.FindStringSubmatch(l)
			s.Kv[g[1]] = g[2]
		case strings.HasPrefix(l, "@res "):
			var rs []*Res
			if json.Unmarshal([]byte(l[5:]), &rs) == nil {
				s.Res = rs
			}
		case reStor.MatchString(l):
			g := reStor.FindStringSubmatch(l)
			t, _ := strconv.ParseFloat(g[3], 64)
			u, _ := strconv.ParseFloat(g[4], 64)
			s.Stor = append(s.Stor, Stor{Name: g[1], Type: g[2], Total: t, Used: u})
		case reDs.MatchString(l):
			g := reDs.FindStringSubmatch(l)
			u, _ := strconv.ParseFloat(g[2], 64)
			t, _ := strconv.ParseFloat(g[3], 64)
			s.Ds = append(s.Ds, Stor{Name: g[1], Total: t, Used: u})
		case reCtUp.MatchString(l):
			g := reCtUp.FindStringSubmatch(l)
			u := &CtUp{Reboot: g[3] == "1"}
			u.N, _ = strconv.Atoi(g[2])
			u.Sec, _ = strconv.Atoi(g[4])
			u.LastApt, _ = strconv.ParseInt(g[5], 10, 64)
			s.ctUp[g[1]] = u
		case reOnboot.MatchString(l):
			g := reOnboot.FindStringSubmatch(l)
			s.onboot[g[1]] = g[2] == "1"
		case reSnapL.MatchString(l):
			g := reSnapL.FindStringSubmatch(l)
			if s.Snaps == nil {
				s.Snaps = map[string][]string{}
			}
			s.Snaps[g[1]] = append(s.Snaps[g[1]], g[2])
		case strings.HasPrefix(l, "@tmp "):
			f := strings.Split(l[5:], "|")
			if len(f) >= 3 {
				v, err := strconv.ParseFloat(strings.TrimSpace(f[2]), 64)
				if err == nil && v > 0 && v < 150000 {
					t := Temp{Chip: f[0], Label: f[1], C: v / 1000}
					if len(f) > 3 {
						if c, err := strconv.ParseFloat(strings.TrimSpace(f[3]), 64); err == nil && c > 0 && c < 200000 {
							t.Crit = c / 1000
						}
					}
					s.Temps = append(s.Temps, t)
				}
			}
		case strings.HasPrefix(l, "@end"):
			ended = true
		default:
			if strings.TrimSpace(l) != "" {
				other = append(other, strings.TrimSpace(l))
			}
		}
	}
	for _, r := range s.Res {
		id := r.VMID.String()
		if u, ok := s.ctUp[id]; ok {
			r.Updates = u
		}
		if ob, ok := s.onboot[id]; ok {
			b := ob
			r.Onboot = &b
		}
	}
	if !ended {
		if len(other) > 0 {
			s.Err = other[len(other)-1]
		} else {
			s.Err = "brak odpowiedzi"
		}
	}
	return s
}
