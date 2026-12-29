package core

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Znaczniki Proxmoxa: nazwa i kolor. Kolory leżą w ustawieniach centrum danych (tag-style), więc są takie same tu i tam.

var reHex = regexp.MustCompile(`^[0-9a-f]{6}$`)
var reTagName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.+-]{0,63}$`)

// TagUse – znacznik i maszyny, które go mają
type TagUse struct {
	Name string   `json:"name"`
	Bg   string   `json:"bg,omitempty"` // własny kolor, puste = z nazwy
	Fg   string   `json:"fg,omitempty"`
	On   []string `json:"on"` // „lxc:101”, „qemu:1001”
}

const tagsCmd = `sed -n 's/^tag-style: */@style /p' /etc/pve/datacenter.cfg 2>/dev/null
for f in /etc/pve/lxc/*.conf /etc/pve/qemu-server/*.conf; do [ -f "$f" ] || continue; k=lxc; case $f in */qemu-server/*) k=qemu ;; esac; i=${f##*/}
sed -n '/^\[/q; s/^tags: */@t '"$k:${i%.conf}"' /p' "$f"; done; echo "@end"`

type tagData struct {
	style map[string]string // pola tag-style poza color-map
	order []string
	color map[string][2]string
	names []string // kolejność w color-map
	on    map[string][]string
	ids   []string
}

func parseTags(lines []string) (*tagData, error) {
	d := &tagData{style: map[string]string{}, color: map[string][2]string{}, on: map[string][]string{}}
	end := false
	for _, l := range lines {
		k, v, _ := strings.Cut(strings.TrimSpace(l), " ")
		switch k {
		case "@end":
			end = true
		case "@style":
			for _, p := range strings.Split(v, ",") {
				n, x, _ := strings.Cut(p, "=")
				if n != "color-map" {
					if n != "" {
						d.style[n] = x
						d.order = append(d.order, n)
					}
					continue
				}
				for _, c := range strings.Split(x, ";") {
					f := strings.Split(c, ":")
					if len(f) >= 2 && f[0] != "" {
						fg := ""
						if len(f) > 2 {
							fg = strings.ToLower(f[2])
						}
						d.color[f[0]] = [2]string{strings.ToLower(f[1]), fg}
						d.names = append(d.names, f[0])
					}
				}
			}
		case "@t":
			id, t, _ := strings.Cut(v, " ")
			d.ids = append(d.ids, id)
			d.on[id] = strings.FieldsFunc(t, func(r rune) bool { return r == ';' || r == ',' || r == ' ' })
		}
	}
	if !end {
		return nil, errors.New("Proxmox nie odpowiedział")
	}
	return d, nil
}

func (d *tagData) styleStr() string {
	var p []string
	for _, k := range d.order {
		p = append(p, k+"="+d.style[k])
	}
	var c []string
	for _, n := range d.names {
		x, ok := d.color[n]
		if !ok {
			continue
		}
		s := n + ":" + x[0]
		if x[1] != "" {
			s += ":" + x[1]
		}
		c = append(c, s)
	}
	if len(c) > 0 {
		p = append(p, "color-map="+strings.Join(c, ";"))
	}
	return strings.Join(p, ",")
}

func (a *App) tagsRead() (*tagData, error) {
	pve := a.Config().Pve
	if pve == "" { // same hosty: kolory z nazwy
		return &tagData{style: map[string]string{}, color: map[string][2]string{}, on: map[string][]string{}}, nil
	}
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	var out []string
	if _, err := a.run.Run(ctx, pve, tagsCmd, nil, func(l string) { out = append(out, l) }); err != nil {
		return nil, err
	}
	d, err := parseTags(out)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	a.tagCol, a.tagAt = map[string]string{}, time.Now()
	for n, c := range d.color {
		a.tagCol[n] = strings.TrimSuffix(c[0]+":"+c[1], ":")
	}
	a.mu.Unlock()
	return d, nil
}

// Tags – wszystkie znaczniki
func (a *App) Tags() ([]TagUse, error) {
	d, err := a.tagsRead()
	if err != nil {
		return nil, err
	}
	a.addHostTags(d)
	res := []TagUse{}
	ix := map[string]int{}
	for _, id := range d.ids {
		for _, t := range d.on[id] {
			i, ok := ix[t]
			if !ok {
				i = len(res)
				ix[t] = i
				res = append(res, TagUse{Name: t, Bg: d.color[t][0], Fg: d.color[t][1], On: []string{}})
			}
			res[i].On = append(res[i].On, id)
		}
	}
	slices.SortFunc(res, func(x, y TagUse) int { return strings.Compare(x.Name, y.Name) })
	return res, nil
}

func (a *App) tagRun(cmds []string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(a.ctx), 2*time.Minute)
	defer cancel()
	last := ""
	code, err := a.run.Run(ctx, a.Config().Pve, strings.Join(cmds, " && ")+" 2>&1", nil, func(l string) {
		if l = strings.TrimSpace(l); l != "" {
			last = l
		}
	})
	if err != nil {
		return err
	}
	if code != 0 {
		return errors.New("Proxmox odmówił: " + last)
	}
	a.mu.Lock()
	if a.mon != nil {
		a.mon.last = time.Time{}
	}
	a.mu.Unlock()
	return nil
}

func tagSet(id string, tags []string) string {
	k, n, _ := strings.Cut(id, ":")
	c := "pct"
	if k == "qemu" {
		c = "qm"
	}
	if len(tags) == 0 {
		return "{ " + c + " set " + n + " --delete tags; }"
	}
	return "{ " + c + " set " + n + " --tags " + quote(strings.Join(tags, ";")) + "; }"
}

// TagSave – zmiana nazwy (na wszystkich maszynach, które mają ten znacznik) i koloru; bg puste = kolor z nazwy
func (a *App) TagSave(old, name, bg, fg string) error {
	bg, fg = strings.ToLower(strings.TrimPrefix(bg, "#")), strings.ToLower(strings.TrimPrefix(fg, "#"))
	if !reTagName.MatchString(old) || !reTagName.MatchString(name) {
		return errors.New("znacznik: litery bez polskich znaków, cyfry, _ - . + (bez spacji)")
	}
	if bg != "" && !reHex.MatchString(bg) || fg != "" && !reHex.MatchString(fg) {
		return errors.New("nieprawidłowy kolor")
	}
	d, err := a.tagsRead()
	if err != nil {
		return err
	}
	if name != strings.ToLower(name) && d.style["case-sensitive"] != "1" {
		return errors.New("znacznik: małe litery")
	}
	var cmds []string
	if name != old {
		for _, id := range d.ids {
			l := d.on[id]
			if !slices.Contains(l, old) {
				continue
			}
			var n []string
			for _, t := range l {
				if t == old {
					t = name
				}
				if !slices.Contains(n, t) {
					n = append(n, t)
				}
			}
			cmds = append(cmds, tagSet(id, n))
		}
	}
	before := d.styleStr()
	if name != old {
		delete(d.color, old)
	}
	if bg == "" {
		delete(d.color, name)
	} else {
		if !slices.Contains(d.names, name) {
			d.names = append(d.names, name)
		}
		d.color[name] = [2]string{bg, fg}
	}
	if now := d.styleStr(); now != before {
		if now == "" {
			cmds = append(cmds, "pvesh set /cluster/options --delete tag-style")
		} else {
			cmds = append(cmds, "pvesh set /cluster/options --tag-style "+quote(now))
		}
	}
	if len(cmds) > 0 && a.Config().Pve != "" {
		if err := a.tagRun(cmds); err != nil {
			return err
		}
		_, _ = a.tagsRead()
	}
	if name == old {
		return nil
	}
	return a.editHostTags(func(_ string, l []string) []string {
		for i, t := range l {
			if t == old {
				l[i] = name
			}
		}
		return l
	})
}

// Hosty spoza PVE (serwer kopii, zwykłe maszyny) nie mają znaczników w Proxmoxie, więc trzyma je sam Baldur.
// Kolory są wspólne: ten sam znacznik wygląda tak samo na kontenerze i na hoście.

func (a *App) tagHosts() []string {
	return slices.DeleteFunc(a.cfg.Targets(), func(t string) bool { return t == a.cfg.Pve })
}

// hostTagsLocked – host → „a;b”; tylko hosty, które są w ustawieniach
func (a *App) hostTagsLocked() map[string]string {
	out, ok := map[string]string{}, a.tagHosts()
	for _, l := range strings.Split(a.cfg.HostTags, "\n") {
		if t, v, cut := strings.Cut(l, " "); cut && v != "" && slices.Contains(ok, t) {
			out[t] = v
		}
	}
	return out
}

func (a *App) addHostTags(d *tagData) {
	a.mu.Lock()
	defer a.mu.Unlock()
	m := a.hostTagsLocked()
	for _, t := range a.tagHosts() {
		if m[t] != "" {
			d.ids = append(d.ids, "host:"+t)
			d.on["host:"+t] = strings.Split(m[t], ";")
		}
	}
}

func (a *App) editHostTags(f func(host string, l []string) []string) error {
	a.mu.Lock()
	m := a.hostTagsLocked()
	var out []string
	for _, t := range a.tagHosts() {
		var l, n []string
		if m[t] != "" {
			l = strings.Split(m[t], ";")
		}
		for _, x := range f(t, l) {
			if !slices.Contains(n, x) {
				n = append(n, x)
			}
		}
		if len(n) > 0 {
			out = append(out, t+" "+strings.Join(n, ";"))
		}
	}
	if s := strings.Join(out, "\n"); s != a.cfg.HostTags {
		a.cfg.HostTags = s
		c := a.cfg
		a.mu.Unlock()
		a.changed()
		return c.Save()
	}
	a.mu.Unlock()
	return nil
}

// HostTag – dodaje albo zdejmuje znacznik z hosta spoza PVE
func (a *App) HostTag(target, name string, on bool) error {
	a.mu.Lock()
	known := slices.Contains(a.tagHosts(), target)
	a.mu.Unlock()
	if !known {
		return errors.New("nieznana maszyna")
	}
	if !reTagName.MatchString(name) {
		return errors.New("znacznik: litery bez polskich znaków, cyfry, _ - . + (bez spacji)")
	}
	if on {
		name = strings.ToLower(name)
	}
	return a.editHostTags(func(t string, l []string) []string {
		if t != target {
			return l
		}
		l = slices.DeleteFunc(l, func(x string) bool { return x == name })
		if on {
			l = append(l, name)
		}
		return l
	})
}

// TagPut – dodaje albo zdejmuje znacznik z jednej maszyny
func (a *App) TagPut(kind string, id int, name string, on bool) error {
	if kind != "lxc" && kind != "qemu" || id < 100 {
		return errors.New("nieprawidłowa maszyna")
	}
	if !reTagName.MatchString(name) {
		return errors.New("znacznik: litery bez polskich znaków, cyfry, _ - . + (bez spacji)")
	}
	d, err := a.tagsRead()
	if err != nil {
		return err
	}
	if on && d.style["case-sensitive"] != "1" {
		name = strings.ToLower(name)
	}
	key := kind + ":" + strconv.Itoa(id)
	l := slices.DeleteFunc(slices.Clone(d.on[key]), func(t string) bool { return t == name })
	if on {
		l = append(l, name)
	}
	return a.tagRun([]string{tagSet(key, l)})
}

// tagColors – kolory do pastylek; czytane w tle najwyżej co 10 minut
func (a *App) tagColors() map[string]string {
	a.mu.Lock()
	c, old := a.tagCol, time.Since(a.tagAt) > 10*time.Minute
	if old {
		a.tagAt = time.Now()
	}
	a.mu.Unlock()
	if old {
		go func() { _, _ = a.tagsRead() }()
	}
	return c
}
