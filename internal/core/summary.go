package core

import (
	"fmt"
	"strings"
)

// Summary – treść powiadomienia po sprawdzeniu: tytuł, treść, priorytet (3/4), czy jest coś do zrobienia.
func Summary(ms []Machine) (title, body string, prio int, todo bool) {
	var up, rb, bad []string
	n, sec := 0, 0
	for _, m := range ms {
		switch {
		case m.Failed:
			e := ""
			if len(m.Errors) > 0 {
				e = " – " + m.Errors[0]
			}
			bad = append(bad, m.Name+e)
		case m.Count > 0:
			n++
			sec += m.Security
			s := fmt.Sprintf("%s: %s", m.Name, pakiety(m.Count))
			if m.Security > 0 {
				s += fmt.Sprintf(" (%d bezp.)", m.Security)
			}
			up = append(up, s)
		}
		if m.Reboot != "" {
			rb = append(rb, m.Name)
		}
	}
	var lines []string
	lines = append(lines, up...)
	if len(rb) > 0 {
		lines = append(lines, "czeka na restart: "+strings.Join(rb, ", "))
	}
	for _, b := range bad {
		lines = append(lines, "błąd: "+b)
	}
	if len(ms) == 0 {
		return "Baldur: jeszcze nie sprawdzano", "Wynik pojawi się po pierwszym sprawdzeniu.", 3, false
	}
	prio = 3
	if sec > 0 || len(bad) > 0 {
		prio = 4
	}
	switch {
	case n > 0:
		title = fmt.Sprintf("Baldur: %d %s do aktualizacji", n, plMaszyn(n))
		if sec > 0 {
			title += fmt.Sprintf(" · %d bezp.", sec)
		}
	case len(bad) > 0:
		title = "Baldur: błąd przy sprawdzaniu"
	case len(rb) > 0:
		title = "Baldur: wszystko aktualne, czeka restart"
	default:
		title = "Baldur: wszystko aktualne ✓"
		lines = append(lines, fmt.Sprintf("%d %s sprawdzonych, nic do zrobienia", len(ms), plMaszyn(len(ms))))
	}
	return title, strings.Join(lines, "\n"), prio, n > 0 || len(rb) > 0 || len(bad) > 0
}

func plMaszyn(n int) string {
	switch {
	case n == 1:
		return "maszyna"
	case n%10 >= 2 && n%10 <= 4 && (n%100 < 10 || n%100 >= 20):
		return "maszyny"
	}
	return "maszyn"
}
