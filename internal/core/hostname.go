package core

import (
	"errors"
	"log"
	"regexp"
	"slices"
	"strings"
)

// Własna nazwa hosta spoza Proxmoxa. Baldur podstawia ją w chwili odczytu, więc obowiązuje na wszystkich ekranach,
// w powiadomieniach i w logach. Na samej maszynie nic się nie zmienia. PVE i PBS zostają przy swoich nazwach,
// bo po nazwie węzła Baldur pyta API Proxmoxa.

var reHostLabel = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} ._-]{0,31}$`)

// alias – własna nazwa hosta albo ""
func (a *App) alias(target string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.aliasLocked(target)
}

func (a *App) aliasLocked(target string) string {
	if target == a.cfg.Pve || target == a.cfg.Pbs {
		return ""
	}
	for _, l := range strings.Split(a.cfg.HostNames, "\n") {
		if t, n, ok := strings.Cut(l, " "); ok && t == target {
			return n
		}
	}
	return ""
}

func (a *App) hostLabel(target string) string {
	if n := a.alias(target); n != "" {
		return n
	}
	return hostOf(target)
}

func (s *HostStatus) rename(name string) {
	if name == "" || s.Kv["hostname"] == "" {
		return
	}
	s.Kv["host"], s.Kv["hostname"] = s.Kv["hostname"], name
}

// SetHostName – zmienia nazwę widoczną w Baldurze; pusta wraca do nazwy z maszyny
func (a *App) SetHostName(target, name string) error {
	name = strings.TrimSpace(name)
	if name != "" && !reHostLabel.MatchString(name) {
		return errors.New("nazwa: litery, cyfry, spacje, kropki i myślniki, najwyżej 32 znaki")
	}
	a.mu.Lock()
	if !slices.Contains(a.cfg.ExtraHosts(), target) {
		a.mu.Unlock()
		return errors.New("nieznana maszyna")
	}
	var keep []string
	for _, l := range strings.Split(a.cfg.HostNames, "\n") {
		// przy okazji znikają nazwy maszyn, których już nie ma w ustawieniach
		if t, _, ok := strings.Cut(l, " "); ok && t != target && slices.Contains(a.cfg.ExtraHosts(), t) {
			keep = append(keep, l)
		}
	}
	if name != "" {
		keep = append(keep, target+" "+name)
	}
	a.cfg.HostNames = strings.Join(keep, "\n")
	c, shown := a.cfg, name
	if s := a.status[target]; s != nil {
		cp := *s
		cp.Kv = map[string]string{}
		for k, v := range s.Kv {
			cp.Kv[k] = v
		}
		if h := cp.Kv["host"]; h != "" {
			cp.Kv["hostname"] = h
			delete(cp.Kv, "host")
		}
		if shown == "" {
			shown = cp.Kv["hostname"]
		}
		cp.rename(name)
		a.status[target] = &cp
	}
	last := slices.Clone(a.last)
	for i, m := range last {
		if m.Target == target && m.Kind == "HOST" {
			cp := *m
			if cp.Name = shown; shown == "" {
				cp.Name = hostOf(target)
			}
			last[i] = &cp
		}
	}
	a.last = last
	a.saveSnapLocked()
	a.mu.Unlock()
	log.Printf("host name for %s changed", target)
	a.changed()
	return c.Save()
}
