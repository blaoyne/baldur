// Package i18n – tłumaczenia interfejsu i powiadomień.
//
// Tekstem źródłowym jest polski. Pliki *.txt mają w każdej linii: polski ¦ angielski ¦ niemiecki ¦ hiszpański;
// {0} to dowolny tekst, {#0} – liczba. Ten sam sposób dopasowania ma ui/app.js (sekcja „język”).
package i18n

import (
	"embed"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"sync"
)

//go:embed *.txt
var files embed.FS

// Langs – obsługiwane języki, w kolejności kolumn w plikach.
var Langs = []string{"pl", "en", "de", "es"}

const sep = " ¦ "

func Valid(l string) bool { return index(l) >= 0 }

func index(l string) int {
	for i, x := range Langs {
		if x == l {
			return i
		}
	}
	return -1
}

// rows – wszystkie linie słownika: [pl, en, de, es]
var rows = sync.OnceValue(func() [][]string {
	var out [][]string
	es, _ := files.ReadDir(".")
	for _, e := range es {
		b, _ := files.ReadFile(e.Name())
		for _, l := range strings.Split(string(b), "\n") {
			if f := strings.Split(strings.TrimRight(l, "\r"), sep); len(f) == len(Langs) {
				out = append(out, f)
			}
		}
	}
	return out
})

// Dict – słownik jednego języka jako JSON [[pl, tłumaczenie], …] (dla przeglądarki); dla polskiego pusty.
func Dict(lang string) json.RawMessage {
	k, out := index(lang), [][2]string{}
	if k > 0 {
		for _, r := range rows() {
			out = append(out, [2]string{r[0], r[k]})
		}
	}
	b, _ := json.Marshal(out)
	return b
}

type pattern struct {
	re   *regexp.Regexp
	lit  string // najdłuższy stały kawałek – szybkie odsianie
	size int
	to   string
	open bool // zaczyna się od {0} i nie ma „ · ” – nie łapie całego wiersza z kilku części
}

type table struct {
	exact map[string]string
	pats  []pattern
}

var (
	reHole = regexp.MustCompile(`\{#?(\d)\}`)
	reCore = regexp.MustCompile(`(?s)^([\s·●✓✗▸•+!(,;:–…-]*)(.*?)([\s·✓)…:,.;?–-]*)$`)
	reLead = regexp.MustCompile(`(?s)^([\s·●✓✗▸•+!,;:–…-]+)(.+)$`)
	reNum  = regexp.MustCompile(`^([\d.,]+)\s(.+)$`)
	reWS   = regexp.MustCompile(`\s+`)
	mu     sync.Mutex
	tabs   = map[string]*table{}
)

func load(lang string) *table {
	mu.Lock()
	defer mu.Unlock()
	if t := tabs[lang]; t != nil {
		return t
	}
	k, t := index(lang), &table{exact: map[string]string{}}
	for _, r := range rows() {
		if !reHole.MatchString(r[0]) {
			t.exact[r[0]] = r[k]
			continue
		}
		p, last := pattern{to: r[k], open: strings.HasPrefix(r[0], "{") && r[0][1] != '#' && !strings.Contains(r[0], " · ")}, 0
		var re strings.Builder
		re.WriteString("(?s)^")
		lit := func(s string) {
			re.WriteString(regexp.QuoteMeta(s))
			p.size += len(s)
			if len(s) > len(p.lit) {
				p.lit = s
			}
		}
		for _, m := range reHole.FindAllStringIndex(r[0], -1) {
			lit(r[0][last:m[0]])
			if r[0][m[0]+1] == '#' {
				re.WriteString(`([\d.,]+)`)
			} else {
				re.WriteString(`(.+?)`)
			}
			last = m[1]
		}
		lit(r[0][last:])
		re.WriteString("$")
		p.re = regexp.MustCompile(re.String())
		t.pats = append(t.pats, p)
	}
	sort.SliceStable(t.pats, func(i, j int) bool { return t.pats[i].size > t.pats[j].size })
	tabs[lang] = t
	return t
}

// T – tłumaczy tekst (każdą linię osobno); czego nie zna, zostawia bez zmian.
func T(lang, s string) string {
	if index(lang) <= 0 {
		return s
	}
	t, ls := load(lang), strings.Split(s, "\n")
	for i, l := range ls {
		if r, ok := t.tr(l, 0); ok {
			ls[i] = r
		}
	}
	return strings.Join(ls, "\n")
}

func (t *table) or(s string, d int) string {
	if r, ok := t.tr(s, d); ok {
		return r
	}
	return s
}

func (t *table) direct(s string, d int) (string, bool) {
	if r, ok := t.exact[s]; ok {
		return r, true
	}
	for _, p := range t.pats {
		if !strings.Contains(s, p.lit) {
			continue
		}
		if m := p.re.FindStringSubmatch(s); m != nil && !(p.open && strings.Contains(m[1], " · ")) {
			return reHole.ReplaceAllStringFunc(p.to, func(h string) string { return t.or(m[int(h[len(h)-2]-'0')+1], d+1) }), true
		}
	}
	return "", false
}

func (t *table) tr(s string, d int) (string, bool) {
	c := strings.TrimSpace(s)
	if c == "" || d > 6 {
		return s, false
	}
	at := strings.Index(s, c)
	pre, post := s[:at], s[at+len(c):]
	c = reWS.ReplaceAllString(c, " ")
	if r, ok := t.direct(c, d); ok {
		return pre + r + post, true
	}
	for _, sp := range []string{" · ", ", ", " – ", ": "} {
		if f := strings.Split(c, sp); len(f) > 1 {
			hit := false
			for i := range f {
				if r, ok := t.tr(f[i], d+1); ok {
					f[i], hit = r, true
				}
			}
			if hit {
				return pre + strings.Join(f, sp) + post, true
			}
		}
	}
	if m := reLead.FindStringSubmatch(c); m != nil { // sam znacznik na początku („▸ …”, „· …”)
		if r, ok := t.tr(m[2], d+1); ok {
			return pre + m[1] + r + post, true
		}
	}
	if m := reCore.FindStringSubmatch(c); m != nil && m[2] != "" && m[2] != c {
		if r, ok := t.tr(m[2], d+1); ok {
			return pre + m[1] + r + m[3] + post, true
		}
	}
	if m := reNum.FindStringSubmatch(c); m != nil {
		if r, ok := t.direct(m[2], d+1); ok {
			return pre + m[1] + " " + r + post, true
		}
	}
	return s, false
}

// FromHeader – język z Accept-Language; gdy żaden nie pasuje, angielski.
func FromHeader(h string) string {
	for _, p := range strings.Split(h, ",") {
		if p = strings.ToLower(strings.TrimSpace(p)); len(p) >= 2 && Valid(p[:2]) {
			return p[:2]
		}
	}
	return "en"
}
