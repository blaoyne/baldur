package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/blaoyne/baldur/internal/applog"
)

// Opcje hosta Proxmox VE – to, co Proxmox ma w Węzeł → System → DNS / Czas / Opcje:
// serwery DNS i domena, strefa czasowa, notatka, opóźnienie startu maszyn po uruchomieniu hosta, adres do Wake-on-LAN.

type NodeOpts struct {
	Name      string `json:"name"`
	DNS1      string `json:"dns1"`
	DNS2      string `json:"dns2"`
	DNS3      string `json:"dns3"`
	Search    string `json:"search"`
	Timezone  string `json:"timezone"`
	Desc      string `json:"description"`
	BootDelay string `json:"bootDelay"` // s, "" = 0
	WOL       string `json:"wakeonlan"`
}

const nodeOptsCmd = `n=$(hostname)
echo "@name $n"
echo "@j dns $(pvesh get /nodes/$n/dns --output-format json 2>&1)"
echo "@j time $(pvesh get /nodes/$n/time --output-format json 2>/dev/null)"
echo "@j config $(pvesh get /nodes/$n/config --output-format json 2>/dev/null)"`

func parseNodeOpts(lines []string) (*NodeOpts, error) {
	o := &NodeOpts{}
	got := false
	for _, l := range lines {
		if v, ok := strings.CutPrefix(l, "@name "); ok {
			o.Name = strings.TrimSpace(v)
			continue
		}
		rest, ok := strings.CutPrefix(l, "@j ")
		if !ok {
			continue
		}
		name, js, _ := strings.Cut(rest, " ")
		var c map[string]any
		if json.Unmarshal([]byte(js), &c) != nil {
			if name == "dns" {
				return nil, errors.New("Proxmox nie podał ustawień: " + strings.TrimSpace(js))
			}
			continue
		}
		s := func(k string) string {
			switch v := c[k].(type) {
			case string:
				return v
			case float64:
				return strconv.FormatFloat(v, 'f', -1, 64)
			}
			return ""
		}
		switch name {
		case "dns":
			got = true
			o.DNS1, o.DNS2, o.DNS3, o.Search = s("dns1"), s("dns2"), s("dns3"), s("search")
		case "time":
			o.Timezone = s("timezone")
		case "config":
			o.Desc, o.BootDelay, o.WOL = strings.TrimRight(s("description"), "\n"), s("startall-onboot-delay"), s("wakeonlan")
			if o.BootDelay == "0" {
				o.BootDelay = ""
			}
		}
	}
	if !got || !reName.MatchString(o.Name) {
		return nil, errors.New("brak odpowiedzi z hosta Proxmox")
	}
	return o, nil
}

func (a *App) nodeOptsRead() (*NodeOpts, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 25*time.Second)
	defer cancel()
	var lines []string
	if _, err := a.run.Run(ctx, a.cfg.Pve, nodeOptsCmd, nil, func(l string) { lines = append(lines, l) }); err != nil {
		return nil, err
	}
	return parseNodeOpts(lines)
}

// NodeOptions – bieżące opcje hosta
func (a *App) NodeOptions() (*NodeOpts, error) { return a.nodeOptsRead() }

var (
	reTZ  = regexp.MustCompile(`^[A-Za-z0-9_+-]+(/[A-Za-z0-9_+-]+){0,2}$`)
	reMAC = regexp.MustCompile(`^([0-9A-Fa-f]{2}:){5}[0-9A-Fa-f]{2}$`)
)

func nodePlan(cur, w *NodeOpts) ([]CtChange, []string, error) {
	var ch []CtChange
	var cmds []string
	n := "/nodes/" + cur.Name
	show := func(s, empty string) string {
		if s == "" {
			return empty
		}
		return s
	}
	dns := func(o *NodeOpts) string {
		return strings.Join(strings.Fields(o.DNS1+" "+o.DNS2+" "+o.DNS3), ", ")
	}
	if w.DNS1 != cur.DNS1 || w.DNS2 != cur.DNS2 || w.DNS3 != cur.DNS3 || w.Search != cur.Search {
		// bez dziur: puste pola na koniec
		list := strings.Fields(w.DNS1 + " " + w.DNS2 + " " + w.DNS3)
		for _, ip := range list {
			if net.ParseIP(ip) == nil {
				return nil, nil, errors.New("DNS: adresy IP")
			}
		}
		if len(list) == 0 {
			return nil, nil, errors.New("DNS: potrzebny co najmniej jeden serwer – bez niego host nie znajdzie repozytoriów ani PBS po nazwie")
		}
		if !reDomain.MatchString(w.Search) {
			return nil, nil, errors.New("domena wyszukiwania: np. example.com (Proxmox jej wymaga)")
		}
		c := "pvesh set " + n + "/dns --search " + quote(w.Search)
		for i, ip := range list {
			c += fmt.Sprintf(" --dns%d %s", i+1, quote(ip))
		}
		if dns(w) != dns(cur) {
			ch = append(ch, CtChange{Name: "serwery DNS", Old: show(dns(cur), "(brak)"), New: dns(w),
				Risk: "zły serwer DNS = host nie rozwiąże nazw: aktualizacje, backupy na PBS po nazwie i powiadomienia przestaną działać, dopóki go nie poprawisz"})
		}
		if w.Search != cur.Search {
			ch = append(ch, CtChange{Name: "domena wyszukiwania", Old: show(cur.Search, "(brak)"), New: w.Search})
		}
		cmds = append(cmds, c)
	}
	if w.Timezone != cur.Timezone {
		if !reTZ.MatchString(w.Timezone) || strings.Contains(w.Timezone, "..") {
			return nil, nil, errors.New("strefa czasowa: np. Europe/Berlin")
		}
		ch = append(ch, CtChange{Name: "strefa czasowa", Old: show(cur.Timezone, "?"), New: w.Timezone, Risk: "godziny zadań (backupy, harmonogramy) przesuną się razem ze strefą"})
		cmds = append(cmds, "test -f /usr/share/zoneinfo/"+w.Timezone+" || { echo 'nie ma takiej strefy czasowej'; exit 1; }; pvesh set "+n+"/time --timezone "+quote(w.Timezone))
	}
	var set, del []string
	if w.Desc != cur.Desc {
		if len(w.Desc) > 4000 || strings.ContainsAny(w.Desc, "\x00") {
			return nil, nil, errors.New("notatka: najwyżej 4000 znaków")
		}
		short := func(s string) string {
			s = strings.ReplaceAll(s, "\n", " ⏎ ")
			if r := []rune(s); len(r) > 70 {
				s = string(r[:70]) + "…"
			}
			return show(s, "(pusta)")
		}
		ch = append(ch, CtChange{Name: "notatka", Old: short(cur.Desc), New: short(w.Desc)})
		if w.Desc == "" {
			del = append(del, "description")
		} else {
			set = append(set, "--description "+quote(w.Desc))
		}
	}
	if w.BootDelay != cur.BootDelay {
		v := 0
		if w.BootDelay != "" {
			var err error
			if v, err = strconv.Atoi(w.BootDelay); err != nil || v < 0 || v > 300 {
				return nil, nil, errors.New("opóźnienie startu maszyn: 0–300 s")
			}
		}
		ch = append(ch, CtChange{Name: "opóźnienie startu maszyn po uruchomieniu hosta", Old: show(cur.BootDelay, "0") + " s", New: strconv.Itoa(v) + " s"})
		if v == 0 {
			del = append(del, "startall-onboot-delay")
		} else {
			set = append(set, "--startall-onboot-delay "+strconv.Itoa(v))
		}
	}
	if !strings.EqualFold(w.WOL, cur.WOL) {
		if w.WOL != "" && !reMAC.MatchString(w.WOL) {
			return nil, nil, errors.New("Wake-on-LAN: adres MAC w postaci AA:BB:CC:DD:EE:FF (albo puste)")
		}
		ch = append(ch, CtChange{Name: "adres MAC do Wake-on-LAN", Old: show(cur.WOL, "(brak)"), New: show(w.WOL, "(brak)")})
		if w.WOL == "" {
			del = append(del, "wakeonlan")
		} else {
			set = append(set, "--wakeonlan "+quote(w.WOL))
		}
	}
	if len(set)+len(del) > 0 {
		c := "pvesh set " + n + "/config " + strings.Join(set, " ")
		if len(del) > 0 {
			c += " --delete " + quote(strings.Join(del, ","))
		}
		cmds = append(cmds, c)
	}
	return ch, cmds, nil
}

// NodePlan – co się zmieni (bez wykonywania)
func (a *App) NodePlan(w *NodeOpts) ([]CtChange, error) {
	cur, err := a.nodeOptsRead()
	if err != nil {
		return nil, err
	}
	ch, _, err := nodePlan(cur, w)
	return ch, err
}

// NodeApply – zapis opcji hosta
func (a *App) NodeApply(w *NodeOpts) (map[string]any, error) {
	if a.Busy() {
		return nil, ErrBusy
	}
	cur, err := a.nodeOptsRead()
	if err != nil {
		return nil, err
	}
	ch, cmds, err := nodePlan(cur, w)
	if err != nil {
		return nil, err
	}
	title := "opcje hosta " + cur.Name
	return a.applyOpts(title, ch, cmds)
}

// applyOpts – wykonanie poleceń zmiany opcji na hoście PVE z wpisem w logach
func (a *App) applyOpts(title string, ch []CtChange, cmds []string) (map[string]any, error) {
	out := []string{}
	if len(cmds) == 0 {
		return map[string]any{"changes": ch, "output": out}, nil
	}
	ctx, cancel := context.WithTimeout(a.ctx, 3*time.Minute)
	defer cancel()
	buf := []string{applog.Stamp("── " + title)}
	for _, c := range ch {
		buf = append(buf, applog.Stamp(fmt.Sprintf("    %s: %s → %s", c.Name, c.Old, c.New)))
	}
	var fail error
	for _, c := range cmds {
		code, err := a.run.Run(ctx, a.cfg.Pve, "{ "+c+"; } 2>&1", nil, func(l string) {
			out = append(out, l)
			buf = append(buf, applog.Stamp("      "+l))
		})
		if err == nil && code != 0 {
			err = fmt.Errorf("polecenie zakończone kodem %d", code)
		}
		if err != nil {
			tail := ""
			if len(out) > 0 {
				tail = ": " + out[len(out)-1]
			}
			fail = errors.New("Proxmox odrzucił zmianę" + tail)
			buf = append(buf, applog.Stamp("  ✗ "+err.Error()))
			break
		}
	}
	a.log.Start("opcje")
	a.log.Block(buf)
	a.log.End()
	if fail != nil {
		return nil, fail
	}
	return map[string]any{"changes": ch, "output": out}, nil
}
