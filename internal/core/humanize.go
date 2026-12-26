package core

import "strings"

var kvNames = map[string]string{
	"count": "do aktualizacji", "security": "w tym bezpieczeństwa", "reboot": "potrzebny restart",
	"snapshot": "snapshot", "upgraded": "zaktualizowano", "hostname": "nazwa", "os": "system",
	"product": "wersja", "skipped": "pominięty", "log": "log na serwerze",
	"willboot": "po aktualizacji przyda się restart", "note": "wynik", "free": "do zwolnienia (bajty)", "trimmed": "odzyskane (bajty)",
}

// humanize – linia protokołu baldur.sh → czytelna linia logu.
func humanize(l string) (string, bool) {
	switch {
	case l == "@done":
		return "", false
	case strings.HasPrefix(l, "@# "):
		f := strings.SplitN(l[3:], " ", 2)
		name := ""
		if len(f) > 1 {
			name = f[1]
		}
		if f[0] == "self" {
			return "▸ " + name, true
		}
		return "▸ CT " + strings.TrimPrefix(f[0], "ct") + " " + name, true
	case strings.HasPrefix(l, "@@ "):
		return "  • " + l[3:], true
	case strings.HasPrefix(l, "@:"):
		return "      " + strings.TrimPrefix(strings.TrimPrefix(l, "@:"), " "), true
	case strings.HasPrefix(l, "@= "):
		f := strings.SplitN(l[3:], " ", 2)
		v := ""
		if len(f) > 1 {
			v = f[1]
		}
		if n, ok := kvNames[f[0]]; ok {
			return "    " + n + ": " + v, true
		}
		return "    " + f[0] + ": " + v, true
	case strings.HasPrefix(l, "@p "):
		f := strings.SplitN(l[3:], "|", 4)
		for len(f) < 4 {
			f = append(f, "")
		}
		old := f[1]
		if old == "" {
			old = "(nowy)"
		}
		s := "    pakiet " + f[0] + "  " + old + " → " + f[2]
		if f[3] != "" {
			s += "  (" + f[3] + ")"
		}
		return s, true
	case strings.HasPrefix(l, "@n "):
		return "    używa aktualizowanych plików: " + l[3:], true
	case strings.HasPrefix(l, "@! "):
		return "  ✗ " + l[3:], true
	case strings.HasPrefix(l, "@w "):
		return "  ! " + l[3:], true
	case strings.HasPrefix(l, "@ct "), strings.HasPrefix(l, "@vm "):
		f := strings.SplitN(l[1:], " ", 4)
		for len(f) < 4 {
			f = append(f, "")
		}
		return "  " + strings.ToUpper(f[0]) + " " + f[1] + " " + f[3] + " (" + f[2] + ")", true
	case strings.HasPrefix(l, "@end"):
		n := strings.TrimSpace(strings.TrimPrefix(l, "@end"))
		if n == "" || n == "0" {
			return "koniec ✓", true
		}
		return "koniec – błędów: " + n, true
	}
	return l, true
}
