package core

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Harmonogramy Proxmoxa (podzbiór zdarzeń kalendarzowych systemd): dni tygodnia, dni miesiąca i jedna godzina,
// np. „01:30”, „sun 03:30”, „mon..fri 02:00”, „*-*-01 04:00”, „tue *-*-1..7,15..21 07:05”, „daily”, „weekly”, „monthly”.

type schedule struct {
	h, m int
	days []int // 0 = niedziela; puste = każdy
	doms []int // puste = każdy
}

var (
	reCalTime = regexp.MustCompile(`^(\d{1,2}):(\d{2})(?::00)?$`)
	reCalDow  = regexp.MustCompile(`^[a-z.,]+$`)
	reCalDom  = regexp.MustCompile(`^\*(?:-\*)?-([\d.,]+)$`)
	calDow    = []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}
)

// calList – „a,b..c” na numery; ring > 0: zakres może przejść przez koniec (fri..mon)
func calList(s string, idx func(string) int, ring int) []int {
	var out []int
	for _, p := range strings.Split(s, ",") {
		a, b, ok := strings.Cut(p, "..")
		if !ok {
			b = a
		}
		x, y := idx(a), idx(b)
		if x < 0 || y < 0 {
			return nil
		}
		if y < x {
			if ring == 0 {
				return nil
			}
			y += ring
		}
		for i := x; i <= y; i++ {
			v := i
			if ring > 0 {
				v = i % ring
			}
			if !slices.Contains(out, v) {
				out = append(out, v)
			}
		}
	}
	return out
}

// parseSchedule – ok=false: zapis spoza podzbioru, Baldur go nie ocenia
func parseSchedule(s string) (c schedule, ok bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case "daily":
		return schedule{}, true
	case "weekly":
		return schedule{days: []int{1}}, true
	case "monthly":
		return schedule{doms: []int{1}}, true
	}
	f := strings.Fields(s)
	if len(f) == 0 || len(f) > 3 {
		return c, false
	}
	t := reCalTime.FindStringSubmatch(f[len(f)-1])
	if t == nil {
		return c, false
	}
	c.h, _ = strconv.Atoi(t[1])
	c.m, _ = strconv.Atoi(t[2])
	if c.h > 23 || c.m > 59 {
		return c, false
	}
	for _, x := range f[:len(f)-1] {
		switch {
		case reCalDow.MatchString(x) && c.days == nil:
			c.days = calList(x, func(n string) int {
				if len(n) < 3 {
					return -1
				}
				return slices.Index(calDow, n[:3])
			}, 7)
			if c.days == nil {
				return c, false
			}
		case reCalDom.MatchString(x) && c.doms == nil:
			c.doms = calList(reCalDom.FindStringSubmatch(x)[1], func(n string) int {
				v, err := strconv.Atoi(n)
				if err != nil || v < 1 || v > 31 {
					return -1
				}
				return v
			}, 0)
			if c.doms == nil {
				return c, false
			}
		default:
			return c, false
		}
	}
	return c, true
}

// prev – ostatni termin nie późniejszy niż t (zero, gdy przez ponad rok żadnego nie było)
func (c schedule) prev(t time.Time) time.Time {
	for d := 0; d < 400; d++ {
		x := time.Date(t.Year(), t.Month(), t.Day()-d, c.h, c.m, 0, 0, t.Location())
		if x.After(t) || c.days != nil && !slices.Contains(c.days, int(x.Weekday())) || c.doms != nil && !slices.Contains(c.doms, x.Day()) {
			continue
		}
		return x
	}
	return time.Time{}
}
