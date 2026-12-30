package core

// Przejmowanie: stack z Portainera albo kontener bez compose dostaje własny katalog z compose.yaml i odtąd edytuje się go jak każdy inny.
// Wolumeny i katalogi z danymi zostają te same. Przy kontenerze stary czeka pod nazwą „…-stary”, aż nowy sprawdzi się w działaniu.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
)

const adoptBase = `B=/opt/stacks; [ "$(id -u)" = 0 ] || B="$H/stacks"
D="$B/$P"
b64() { base64 -w 3000 | sed "s/^/$1 /"; }
free() { [ ! -e "$D" ] || die "katalog $D już istnieje"; }
mkfiles() {
	free
	[ -d "$B" ] || { mkdir -p "$B" && chmod 755 "$B"; }
	mkdir -m 755 "$D" || die "nie da się zapisać w katalogu $B"
	chmod 755 "$D"
	newc | base64 -d > "$D/compose.yaml" || { rm -rf "$D"; die "nie udało się przesłać pliku"; }
	[ "$HASE" = 0 ] || newe | base64 -d > "$D/.env" || { rm -rf "$D"; die "nie udało się przesłać pliku"; }
}
# ten sam obraz co teraz, także gdy znacznik wskazuje już nowszy albo zniknął
tagimg() {
	r=$(docker inspect -f '{{.Config.Image}}' "$1"); x=$(docker inspect -f '{{.Image}}' "$1")
	case "$r" in *@*|sha256:*) ;; *) [ "$(docker image inspect -f '{{.Id}}' "$r" 2>/dev/null)" = "$x" ] || docker tag "$x" "$r" 2>/dev/null ;; esac
}
insp() { docker inspect "$@" | b64 @o; docker image inspect $(for i in "$@"; do docker inspect -f '{{.Image}}' "$i"; done | sort -u) 2>/dev/null | b64 @m; }
# pliki zmienione w samym kontenerze, poza wolumenami: tego nie ma w compose ani w obrazie
inner() {
	{ docker inspect -f '{{range .Mounts}}{{println .Destination}}{{end}}{{range $k, $v := .HostConfig.Tmpfs}}{{println $k}}{{end}}' "$1" | sed '/^$/d; s/^/M/'; echo "M/sbin/docker-init"; docker diff "$1" 2>/dev/null | cut -c3- | sort | sed 's/^/D/'; } |
	awk '{t=substr($0,1,1); p=substr($0,2)} t=="M" {m[p]=1; next} {for (x in m) if (p==x || index(p, x "/")==1 || index(x, p "/")==1) next} {if (l!="" && index(p, l "/")!=1) print l; l=p} END {if (l!="") print l}' |
	grep -vE '^/(tmp|run|var/run|var/cache|var/log|proc|sys|dev|root/\.cache)(/|$)|^/etc/(hosts|hostname|resolv.conf|mtab)$|^/\.dockerenv$|^/(etc|var|root|home|usr|opt|mnt|media|srv|sbin)?$'
} 2>/dev/null
`

// adoptPort – gdzie na tej maszynie leżą dane Portainera
const adoptPort = `[ "$why" = portainer ] || die "ten stack nie jest z Portainera"
NF=
look() { [ -z "$NF" ] && [ -n "$1" ] && [ -f "$1${F#/data}" ] && NF="$1${F#/data}"; }
for i in $(docker ps -aq); do look "$(docker inspect -f '{{range .Mounts}}{{if eq .Destination "/data"}}{{.Source}}{{end}}{{end}}' "$i")"; done
for v in $(docker volume ls -q | grep -i portainer); do look "$(docker volume inspect -f '{{.Mountpoint}}' "$v")"; done
[ -n "$NF" ] || die "nie widać tu danych Portainera, więc Baldur nie ma skąd wziąć pliku compose"
ND=$(dirname "$NF"); NE=
for x in "${E:+$ND/$(basename "$E")}" "$ND/stack.env" "$ND/.env"; do [ -n "$NE" ] || [ -z "$x" ] || [ ! -f "$x" ] || NE=$x; done
`

const adoptReadStack = `[ "$(wc -c < "$NF")" -le 262144 ] || die "plik jest za duży do edycji"
! grep -q '^include:' "$NF" || die "plik dołącza inne pliki, więc Baldur go nie przejmie"
free
echo "@d $D"; echo "@old $DIR"
b64 @c < "$NF"
if [ -n "$NE" ]; then echo "@env"; b64 @v < "$NE"; fi
u() { (cd "$ND" && docker compose -p "$P" --project-directory "$ND" -f "$NF" config --no-interpolate "$@" --format json 2>/dev/null); }
{ u --no-env-resolution || u; } | b64 @u
insp $ids
echo "@end"
`

const adoptCtHead = `id=$(docker inspect --type container -f '{{.Id}}' "$O" 2>/dev/null) || die "nie ma już takiego kontenera"
`

const adoptReadCt = `n=$(docker inspect -f '{{index .Config.Labels "com.docker.compose.project"}}' "$id" | sed 's/^<no value>$//'); [ -z "$n" ] || die "ten kontener ma już stack: $n"
echo "@d $B"
insp "$id"
inner "$id" | head -200 | sed 's/^/@in /'
echo "@end"
`

// sprawdzenie w katalogu tymczasowym; ścieżki wracają już z docelowym
const adoptTmp = `docker compose version >/dev/null 2>&1 || die "na tej maszynie nie ma docker compose"
T=$(mktemp -d) || die "nie da się zapisać pliku"
trap 'rm -rf "$T"' EXIT
trap 'exit 1' HUP INT TERM
newc | base64 -d > "$T/compose.yaml"; [ "$HASE" = 0 ] || newe | base64 -d > "$T/.env"
c() { (cd "$T" && docker compose --progress plain -p "$P" --project-directory "$T" -f "$T/compose.yaml" "$@"); }
clean() { sed "s#$T#$D#g"; }
o=$(c config -q 2>&1) || { printf '%s\n' "$o" | clean | sed 's/^/@x /'; echo "@bad"; exit 0; }
`

const adoptFreeCt = `[ -z "$(docker ps -aq --filter "label=com.docker.compose.project=$P")" ] || die "stack o tej nazwie już jest na tej maszynie"
! docker inspect --type container "$O-stary" >/dev/null 2>&1 || die "kontener $O-stary już istnieje"
for i in $(docker ps -aq); do [ "$(docker inspect -f '{{.HostConfig.NetworkMode}}' "$i")" != "container:$id" ] || die "z sieci tego kontenera korzysta inny: $(docker inspect -f '{{.Name}}' "$i" | cut -c2-)"; done
ids=$id
`

const adoptCheckSh = `free
printf '%s\n' "$o" | sed -n 's/.*msg="\(.*\)".*/\1/p' | sed 's/\\"/"/g' | clean | sort -u | grep -v 'attribute .version. is obsolete' | sed 's/^/@warn /'
c config --format json 2>/dev/null | clean | b64 @j
insp $ids
echo "@end"
`

const adoptPullSh = `free
echo "@@ Pobranie brakujących obrazów"
for i in $ids; do tagimg "$i"; done
for x in $(c config --images 2>/dev/null); do docker image inspect "$x" >/dev/null 2>&1 || docker pull -q "$x" 2>&1 || die "nie udało się pobrać obrazu; nic nie zostało zmienione"; done
echo "@ok"
`

const adoptStackSh = `free
R=$(mktemp -d); trap 'rm -rf "$R"' EXIT
echo "@@ Zapis plików"
mkfiles
DIR=$D; F=$D/compose.yaml; E=; EF=$D/.env; UPX=--force-recreate
`

const adoptUndo = `undo() {
	(cd "$D" && docker compose -p "$P" down) >/dev/null 2>&1
	for i in $(docker ps -aq --filter "label=com.docker.compose.project=$P"); do docker rm -f "$i" >/dev/null 2>&1; done
	docker rename "$O-stary" "$O"; rm -rf "$D"
}
`

// nowy kontener powstaje obok działającego starego; dopiero po porównaniu obu stary się zatrzymuje
const adoptCreateSh = `echo "@@ Nowy kontener obok starego"
mkfiles
tagimg "$id"
docker rename "$O" "$O-stary" || { rm -rf "$D"; die "Docker nie zmienił nazwy kontenera; nic nie zostało zmienione"; }
if ! o=$(cd "$D" && docker compose --progress plain -p "$P" create 2>&1); then printf '%s\n' "$o" | tail -10; undo; die "docker compose nie utworzył kontenera; stary działa dalej"; fi
n=$(docker inspect --type container -f '{{.Id}}' "$O" 2>/dev/null) || n=$(docker ps -aq --filter "label=com.docker.compose.project=$P" | head -1)
[ -n "$n" ] || { undo; die "docker compose nie utworzył kontenera; stary działa dalej"; }
docker inspect "$O-stary" | b64 @o; docker inspect "$n" | b64 @n
echo "@ok"
`

const adoptUndoSh = `undo; echo "@ok"
`

const adoptSwitchSh = `R=$(mktemp -d); trap 'rm -rf "$R"' EXIT
DIR=$D; F=$D/compose.yaml; E=; UPX=; RM=
live() { (cd "$D" && docker compose --progress plain -p "$P" "$@"); }
S="$O-stary"
[ -z "$(inner "$S" | head -1)" ] && K=0 || K=1
gone() { if [ $K = 1 ]; then docker update --restart=no "$S" >/dev/null 2>&1; echo "stary kontener został, zatrzymany: $S"; else docker rm "$S" >/dev/null 2>&1; fi; }
if [ "$(docker inspect -f '{{.State.Running}}' "$S")" != true ]; then echo "stary kontener nie działał, więc nowy też czeka zatrzymany"; gone; echo "@ok"; exit 0; fi
pol=$(docker inspect -f '{{.HostConfig.RestartPolicy.Name}}:{{.HostConfig.RestartPolicy.MaximumRetryCount}}' "$S"); case "$pol" in on-failure:0) pol=on-failure ;; on-failure:*) ;; :*) pol=no ;; *) pol=${pol%%:*} ;; esac
die() { trap - HUP INT TERM; undo; docker update --restart="$pol" "$O" >/dev/null 2>&1; if docker start "$O" >/dev/null 2>&1; then echo "@e $*; stary kontener działa znowu"; else echo "@e $*; stary kontener też nie ruszył"; fi; exit 1; }
trap 'die "przerwane"' HUP INT TERM
echo "@@ Zatrzymanie starego"
docker update --restart=no "$S" >/dev/null 2>&1
docker stop "$S" >/dev/null 2>&1 || die "Docker nie zatrzymał starego kontenera"
`

func adoptScript(step string, e *StackEdit, body ...string) []byte {
	s := stackScript(step, e.Proj, e)
	s = s[:len(s)-len(stackHead)] // stackScript dokłada początek dla istniejącego stacka; tu bywa inny
	h := stackBase
	if e.Adopt == "stack" {
		h = stackHead
	}
	return []byte(string(s) + "O=" + quote(e.Old) + "\n" + h + adoptBase + strings.Join(body, ""))
}

// adoptOut – odpowiedź skryptu: linie „@klucz wartość”, dane w base64 sklejone
type adoptOut struct {
	msg      string
	val      map[string][]string
	bad, end bool
}

func (o *adoptOut) line(l string) {
	k, v, _ := strings.Cut(strings.TrimRight(l, "\r"), " ")
	switch k {
	case "@e":
		o.msg = v
	case "@bad":
		o.bad = true
	case "@end", "@ok":
		o.end = true
	default:
		if strings.HasPrefix(k, "@") {
			if o.val == nil {
				o.val = map[string][]string{}
			}
			if n := len(o.val[k]); n < 20000 {
				o.val[k] = append(o.val[k], v)
			}
		}
	}
}

func (o *adoptOut) one(k string) string {
	if l := o.val[k]; len(l) > 0 {
		return l[0]
	}
	return ""
}

func (o *adoptOut) b64(k string) []byte {
	b, _ := base64.StdEncoding.DecodeString(strings.Join(o.val[k], ""))
	return b
}

func (o *adoptOut) cts() (l []*dkInspect, img map[string]*dkImage, err error) {
	var im []*dkImage
	_ = json.Unmarshal(o.b64("@m"), &im)
	if json.Unmarshal(o.b64("@o"), &l) != nil || len(l) == 0 {
		return nil, nil, errors.New("maszyna nie odpowiedziała")
	}
	img = map[string]*dkImage{}
	for _, x := range im {
		img[x.ID] = x
	}
	return l, img, nil
}

func (a *App) adoptRun(ctx context.Context, target string, script []byte) (*adoptOut, error) {
	o := &adoptOut{}
	if _, err := a.stackRun(ctx, target, script, o.line); err != nil {
		return nil, err
	}
	if o.msg != "" {
		return nil, errors.New(o.msg)
	}
	return o, nil
}

// AdoptRead – propozycja plików; niczego nie zmienia. kind: "stack" albo "ct"
func (a *App) AdoptRead(target, kind, name string) (*StackFiles, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 90*time.Second)
	defer cancel()
	e := StackEdit{Adopt: kind, Proj: name, Old: name}
	switch {
	case kind == "stack" && reProj.MatchString(name):
		o, err := a.adoptRun(ctx, target, adoptScript("adopt-read", &e, adoptPort, adoptReadStack))
		if err != nil {
			return nil, err
		}
		return adoptStackFiles(name, o)
	case kind == "ct" && reDockName.MatchString(name):
		e.Proj = projName(name)
		o, err := a.adoptRun(ctx, target, adoptScript("adopt-read", &e, adoptCtHead, adoptReadCt))
		if err != nil {
			return nil, err
		}
		cts, img, err := o.cts()
		if err != nil || !o.end {
			return nil, errors.New("maszyna nie odpowiedziała")
		}
		text, _, err := composeFrom(cts[0], img[cts[0].Image], e.Proj)
		if err != nil {
			return nil, err
		}
		r := &StackFiles{Name: e.Proj, Dir: o.one("@d"), File: "compose.yaml", EnvFile: ".env", Text: text, Sum: sum256(text), Vers: []StackVer{}, Proxy: reProxyImg.MatchString(cts[0].Config.Image)}
		if in := o.val["@in"]; len(in) > 0 {
			more := ""
			if len(in) > 4 {
				more = " …"
			}
			r.Notes = append(r.Notes, "W samym kontenerze, poza wolumenami, są zmienione pliki, których nowy kontener nie dostanie: "+strings.Join(in[:min(4, len(in))], ", ")+more, "Stary kontener zostanie z tego powodu zatrzymany pod nazwą "+name+"-stary, a nie usunięty.")
		}
		return r, nil
	}
	return nil, errors.New("nieprawidłowa nazwa stacka")
}

var (
	reStackEnv = regexp.MustCompile(`(?m)^(\s*(?:-\s*(?:path:\s*)?|env_file:\s*|path:\s*)["']?)(?:\./)?stack\.env(["']?\s*(?:#.*)?)$`)
	reRelShort = regexp.MustCompile(`(?m)^(\s*-\s*["']?)\.(/[^:"'\n]*)?(:/)`)
	reRelLong  = regexp.MustCompile(`(?m)^(\s*(?:-\s*)?source:\s*["']?)\.(/[^"'\n#]*)?(["']?\s*(?:#.*)?)$`)
	reVar      = regexp.MustCompile(`\$\$|\$\{([A-Za-z_]\w*)(?:(:?[-?+])([^{}]*))?\}|\$([A-Za-z_]\w*)`)
)

func adoptStackFiles(name string, o *adoptOut) (*StackFiles, error) {
	cts, _, err := o.cts()
	if err != nil || !o.end {
		return nil, errors.New("maszyna nie odpowiedziała")
	}
	text, env, old := string(o.b64("@c")), string(o.b64("@v")), strings.TrimSuffix(o.one("@old"), "/")
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("plik compose jest pusty")
	}
	r := &StackFiles{Name: name, Dir: o.one("@d"), File: "compose.yaml", EnvFile: ".env", Vers: []StackVer{}, HasEnv: o.val["@env"] != nil}
	if t := reStackEnv.ReplaceAllString(text, "${1}.env$2"); t != text {
		text, r.HasEnv = t, true
	}
	// ścieżki względne liczyły się od katalogu Portainera i dalej mają wskazywać te same dane
	t := reRelLong.ReplaceAllStringFunc(reRelShort.ReplaceAllStringFunc(text, func(s string) string {
		m := reRelShort.FindStringSubmatch(s)
		return m[1] + strings.TrimSuffix(old+m[2], "/") + m[3]
	}), func(s string) string {
		m := reRelLong.FindStringSubmatch(s)
		return m[1] + strings.TrimSuffix(old+m[2], "/") + m[3]
	})
	if t != text {
		text = t
		r.Notes = append(r.Notes, "Ścieżki względne zamienione na pełne, żeby dane zostały w tym samym miejscu: "+old)
	}
	got, miss := adoptVars(o.b64("@u"), cts, env)
	if len(got) > 0 {
		if env != "" && !strings.HasSuffix(env, "\n") {
			env += "\n"
		}
		for _, k := range slices.Sorted(maps.Keys(got)) {
			env += k + "=" + envQuote(got[k]) + "\n"
		}
		r.HasEnv = true
		r.Notes = append(r.Notes, "Zmienne odczytane z działających kontenerów i wpisane do .env: "+strings.Join(slices.Sorted(maps.Keys(got)), ", "))
	}
	if len(miss) > 0 {
		r.Notes = append(r.Notes, "Portainer trzyma te zmienne u siebie i trzeba je dopisać do .env: "+strings.Join(miss, ", "))
	}
	for _, c := range cts {
		r.Proxy = r.Proxy || reProxyImg.MatchString(c.Config.Image)
	}
	r.Text, r.Env, r.Sum = text, env, sum256(text)
	if r.HasEnv {
		r.EnvSum = sum256(env)
	}
	return r, nil
}

func envQuote(s string) string {
	if regexp.MustCompile(`^[A-Za-z0-9_./:@%+,=-]*$`).MatchString(s) {
		return s
	}
	if !strings.ContainsAny(s, "'\n") {
		return "'" + s + "'"
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", `\$`, "\n", `\n`).Replace(s) + `"`
}

// adoptVars – wartości zmiennych, których nie ma w pliku .env, odczytane z działających kontenerów; miss: te, których się nie da
func adoptVars(cfg []byte, cts []*dkInspect, env string) (map[string]string, []string) {
	have := map[string]bool{}
	for _, l := range strings.Split(env, "\n") {
		if k, _, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(l), "export "), "="); ok && !strings.HasPrefix(k, "#") {
			have[strings.TrimSpace(k)] = true
		}
	}
	var c struct {
		Services map[string]json.RawMessage `json:"services"`
	}
	got, need := map[string]string{}, map[string]bool{}
	if json.Unmarshal(cfg, &c) != nil {
		return got, nil
	}
	// match – z szablonu „a${X}b” i gotowej wartości wychodzi X
	match := func(tpl, val string) {
		re, names, pos := "^", []string{}, 0
		for _, m := range reVar.FindAllStringSubmatchIndex(tpl, -1) {
			re += regexp.QuoteMeta(tpl[pos:m[0]])
			pos = m[1]
			if tpl[m[0]:m[1]] == "$$" {
				re += `\$`
				continue
			}
			n := ""
			if m[2] >= 0 {
				n = tpl[m[2]:m[3]]
			} else {
				n = tpl[m[8]:m[9]]
			}
			names = append(names, n)
			re += "(.*)"
		}
		if len(names) != 1 { // przy dwóch zmiennych podział byłby zgadywaniem
			return
		}
		if m := regexp.MustCompile("(?s)" + re + regexp.QuoteMeta(tpl[pos:]) + "$").FindStringSubmatch(val); m != nil && !have[names[0]] {
			got[names[0]] = m[1]
		}
	}
	for s, raw := range c.Services {
		var x struct {
			Image       string          `json:"image"`
			Environment json.RawMessage `json:"environment"` // bez podstawiania zmiennych compose oddaje mapę albo listę
			Volumes     []struct{ Type, Source, Target string }
		}
		_ = json.Unmarshal(raw, &x)
		tpl := map[string]*string{}
		var list []string
		if json.Unmarshal(x.Environment, &list) == nil {
			for _, l := range list {
				if k, v, ok := strings.Cut(l, "="); ok {
					tpl[k] = &v
				}
			}
		} else {
			_ = json.Unmarshal(x.Environment, &tpl)
		}
		for _, d := range cts {
			if d.Config.Labels["com.docker.compose.service"] != s {
				continue
			}
			match(x.Image, d.Config.Image)
			for k, v := range tpl {
				for _, e := range d.Config.Env {
					if ek, ev, _ := strings.Cut(e, "="); ek == k && v != nil {
						match(*v, ev)
					}
				}
			}
			for _, v := range x.Volumes {
				for _, m := range d.Mounts {
					if m.Destination == v.Target && m.Type == "bind" {
						match(v.Source, m.Source)
					}
				}
			}
		}
	}
	for _, m := range reVar.FindAllSubmatch(cfg, -1) {
		n, op, def := string(m[1])+string(m[4]), string(m[2]), string(m[3])
		if n == "" || have[n] {
			continue
		}
		if v, ok := got[n]; ok {
			if strings.HasSuffix(op, "-") && v == def { // wystarczy wartość domyślna z pliku
				delete(got, n)
				have[n] = true
			}
		} else if !strings.HasSuffix(op, "-") && !strings.HasSuffix(op, "+") {
			need[n] = true
		}
	}
	return got, slices.Sorted(maps.Keys(need))
}

type cfgService struct {
	Image         string             `json:"image"`
	ContainerName string             `json:"container_name"`
	Environment   map[string]*string `json:"environment"`
	NetworkMode   string             `json:"network_mode"`
	Privileged    bool               `json:"privileged"`
	Volumes       []struct {
		Type     string `json:"type"`
		Source   string `json:"source"`
		Target   string `json:"target"`
		ReadOnly bool   `json:"read_only"`
	} `json:"volumes"`
	Ports []struct {
		Target    int    `json:"target"`
		Published string `json:"published"`
		Protocol  string `json:"protocol"`
		HostIP    string `json:"host_ip"`
	} `json:"ports"`
}

type cfgFile struct {
	Services map[string]cfgService `json:"services"`
	Volumes  map[string]struct {
		Name string `json:"name"`
	} `json:"volumes"`
}

// sameImage – „jlesage/filezilla” i „docker.io/jlesage/filezilla:latest” to ten sam obraz
func sameImage(a, b string) bool {
	full := func(s string) string {
		s = strings.TrimPrefix(strings.TrimPrefix(s, "docker.io/"), "library/")
		if !strings.Contains(s, "@") && !strings.Contains(s[strings.LastIndex(s, "/")+1:], ":") {
			s += ":latest"
		}
		return s
	}
	return full(a) == full(b)
}

// cfgDiff – co w usłudze z compose jest inne niż w działającym kontenerze; wartości zmiennych nie pokazuje, tylko nazwy
func cfgDiff(name string, x cfgService, f *cfgFile, d *dkInspect, img *dkImage) (out []string) {
	add := func(format string, a ...any) { out = append(out, name+": "+fmt.Sprintf(format, a...)) }
	if x.Image != "" && !sameImage(x.Image, d.Config.Image) {
		add("inny obraz (%s → %s)", d.Config.Image, x.Image)
	}
	now := map[string]string{}
	for _, e := range d.Config.Env {
		k, v, _ := strings.Cut(e, "=")
		now[k] = v
	}
	base := map[string]string{}
	if img != nil {
		for _, e := range img.Config.Env {
			k, v, _ := strings.Cut(e, "=")
			base[k] = v
		}
	}
	for _, k := range slices.Sorted(maps.Keys(x.Environment)) {
		if v := x.Environment[k]; v != nil {
			if o, ok := now[k]; !ok {
				add("nowa zmienna %s", k)
			} else if o != undollar(*v) {
				add("inna wartość zmiennej %s", k)
			}
		}
	}
	for _, k := range slices.Sorted(maps.Keys(now)) {
		if _, ok := x.Environment[k]; !ok && base[k] != now[k] {
			add("brak zmiennej %s", k)
		}
	}
	type mt struct{ src, ro string }
	want, have := map[string]mt{}, map[string]mt{}
	for _, v := range x.Volumes {
		if v.Type != "bind" && v.Type != "volume" {
			continue
		}
		s := undollar(v.Source)
		if n := f.Volumes[s].Name; v.Type == "volume" && n != "" {
			s = n
		}
		want[strings.TrimSuffix(v.Target, "/")] = mt{s, fmt.Sprint(v.ReadOnly)}
	}
	for _, m := range d.Mounts {
		s := m.Source
		if m.Type == "volume" {
			s = m.Name
		} else if m.Type != "bind" {
			continue
		}
		have[strings.TrimSuffix(m.Destination, "/")] = mt{s, fmt.Sprint(!m.RW)}
	}
	for _, t := range slices.Sorted(maps.Keys(have)) {
		w, ok := want[t]
		switch {
		case !ok:
			add("brak podpięcia %s (teraz: %s)", t, have[t].src)
		case w.src == "":
			add("inne podpięcie %s (%s → nowy, pusty wolumen)", t, have[t].src)
		case w.src != have[t].src:
			add("inne podpięcie %s (%s → %s)", t, have[t].src, w.src)
		case w.ro != have[t].ro:
			add("inne prawa zapisu w %s", t)
		}
	}
	for _, t := range slices.Sorted(maps.Keys(want)) {
		if _, ok := have[t]; !ok {
			add("nowe podpięcie %s", t)
		}
	}
	pw, ph := []string{}, []string{}
	for _, p := range x.Ports {
		pw = append(pw, portKey(p.HostIP, p.Published, fmt.Sprint(p.Target), p.Protocol))
	}
	for k, l := range d.HostConfig.PortBindings {
		t, pr, _ := strings.Cut(k, "/")
		for _, b := range l {
			ph = append(ph, portKey(b.HostIp, b.HostPort, t, pr))
		}
	}
	slices.Sort(pw)
	slices.Sort(ph)
	if !slices.Equal(pw, ph) {
		add("inne porty (%s → %s)", dash(strings.Join(ph, ", ")), dash(strings.Join(pw, ", ")))
	}
	if x.Privileged != d.HostConfig.Privileged {
		add("inne uprawnienia (privileged)")
	}
	if nm := d.HostConfig.NetworkMode; (nm == "host" || nm == "none" || x.NetworkMode == "host" || x.NetworkMode == "none") && nm != x.NetworkMode {
		add("inna sieć (%s → %s)", nm, dash(x.NetworkMode))
	}
	return out
}

// undollar – „compose config” oddaje „$” jako „$$”, żeby wynik dało się znów wczytać
func undollar(s string) string { return strings.ReplaceAll(s, "$$", "$") }

func dash(s string) string {
	if s == "" {
		return "–"
	}
	return s
}

func portKey(ip, pub, target, proto string) string {
	s := pub + ":" + target
	if ip != "" && ip != "0.0.0.0" {
		s = ip + ":" + s
	}
	if proto != "" && proto != "tcp" {
		s += "/" + proto
	}
	return s
}

func (a *App) adoptCheck(e StackEdit) (*StackPlan, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 90*time.Second)
	defer cancel()
	snap := make(chan string, 1)
	go func() { snap <- a.stackSnap(ctx, e.Target) }()
	pre := adoptPort
	if e.Adopt == "ct" {
		pre = adoptCtHead + adoptFreeCt
	}
	o, err := a.adoptRun(ctx, e.Target, adoptScript("adopt-check", &e, pre, adoptTmp, adoptCheckSh))
	if err != nil {
		return nil, err
	}
	p := &StackPlan{Cts: []StackChange{}, Warn: o.val["@warn"]}
	if o.bad {
		p.Err = strings.Join(o.val["@x"], "\n")
		return p, nil
	}
	cts, img, err := o.cts()
	var f cfgFile
	if err != nil || !o.end || json.Unmarshal(o.b64("@j"), &f) != nil {
		return nil, errors.New("maszyna nie odpowiedziała")
	}
	used := map[string]bool{}
	for _, d := range cts {
		name, svc := strings.TrimPrefix(d.Name, "/"), d.Config.Labels["com.docker.compose.service"]
		if e.Adopt == "ct" {
			for s, x := range f.Services {
				if x.ContainerName == e.Old || svc == "" && len(f.Services) == 1 {
					svc = s
				}
			}
			if svc == "" || f.Services[svc].ContainerName != e.Old {
				p.Err = "w compose musi zostać usługa z container_name: " + e.Old
				return p, nil
			}
		}
		x, ok := f.Services[svc]
		if !ok {
			p.Cts = append(p.Cts, StackChange{Svc: svc, Name: name, What: "gone"})
			continue
		}
		used[svc] = true
		df := cfgDiff(name, x, &f, d, img[d.Image])
		p.Diff = append(p.Diff, df...)
		p.Cts = append(p.Cts, StackChange{Svc: svc, Name: name, What: "recreate", Img: x.Image != "" && !sameImage(x.Image, d.Config.Image)})
	}
	for _, s := range slices.Sorted(maps.Keys(f.Services)) {
		if !used[s] {
			p.Cts = append(p.Cts, StackChange{Svc: s, Name: s, What: "new"})
		}
	}
	p.Snap = <-snap
	return p, nil
}

func (a *App) adoptJob(e StackEdit) error {
	if _, _, _, err := a.termTarget(e.Target); err != nil {
		return err
	}
	key, kind, id, name := a.stackItem(e.Target)
	j, err := a.startJob("stack", "Przejmowanie: "+e.Proj)
	if err != nil {
		return err
	}
	q := &QItem{Key: key, Kind: kind, ID: id, Name: name, State: "run", Note: e.Proj, Steps: []Step{}, Log: []string{}, Count: -1, Started: time.Now().Unix()}
	a.mu.Lock()
	j.Queue = append(j.Queue, q)
	a.mu.Unlock()
	a.changed()
	log.Printf("docker stack %s on %s: adopt %s", e.Proj, e.Target, e.Adopt)
	go a.doAdopt(j, q, e)
	return nil
}

func (a *App) doAdopt(j *Job, q *QItem, e StackEdit) {
	step, logl, finish := a.stepJob(j, q)
	var o *adoptOut
	// run – kolejny skrypt; dane w base64 zostają w o, reszta idzie do przebiegu
	run := func(script []byte) error {
		ctx, cancel := context.WithTimeout(a.ctx, 45*time.Minute)
		defer cancel()
		o = &adoptOut{}
		_, err := a.stackRun(ctx, e.Target, script, func(l string) {
			l = strings.TrimRight(l, "\r")
			switch {
			case strings.HasPrefix(l, "@fail"):
				if e.Adopt == "stack" { // przy kontenerze po nieudanej próbie wraca stary, więc nic się nie zmieniło
					a.mu.Lock()
					q.Failed, q.Bad = true, strings.Fields(l[5:])
					a.mu.Unlock()
				}
			case strings.HasPrefix(l, "@@ "):
				logl(l)
			case strings.HasPrefix(l, "@"):
				o.line(l)
				if strings.HasPrefix(l, "@x ") {
					logl(l[3:])
				}
			case l != "":
				logl(l)
			}
		})
		switch {
		case err != nil:
			return err
		case o.msg != "":
			logl("błąd: " + o.msg)
			return errors.New(o.msg)
		case o.bad:
			return errors.New("plik compose ma błąd; nic nie zostało zmienione")
		case !o.end:
			return errors.New("połączenie zostało przerwane – sprawdź stan kontenerów")
		}
		return nil
	}
	fail := func(err error) {
		a.mu.Lock()
		n := map[bool]string{true: "nie działa", false: "bez zmian"}[q.Failed]
		a.mu.Unlock()
		finish(false, n, e.Proj+": "+err.Error())
	}
	pre := adoptPort
	if e.Adopt == "ct" {
		pre = adoptCtHead + adoptFreeCt
	}
	step("Sprawdzenie plików")
	if err := run(adoptScript("adopt-pull", &e, pre, adoptTmp, adoptPullSh)); err != nil {
		fail(err)
		return
	}
	if id, ok := strings.CutPrefix(e.Target, "ct:"); ok && e.Safe {
		if err := a.stackSafe(j, id, step, logl); err != nil {
			fail(err)
			return
		}
	}
	done := e.Proj + ": przejęty, usługi działają ✓"
	if e.Adopt == "stack" {
		if err := run(adoptScript("adopt-stack", &e, adoptPort, adoptStackSh, stackUp)); err != nil {
			fail(err)
			return
		}
		finish(true, "działa", done)
		return
	}
	if err := run(adoptScript("adopt-create", &e, adoptCtHead, adoptFreeCt, adoptUndo, adoptCreateSh)); err != nil {
		fail(err)
		return
	}
	diff, err := inspectDiff(bytes.Trim(bytes.TrimSpace(o.b64("@o")), "[]"), bytes.Trim(bytes.TrimSpace(o.b64("@n")), "[]"))
	exact := sum256(e.Text) == e.Sum && !e.HasEnv // plik ułożony przez Baldura, bez poprawek: ma wyjść identyczny kontener
	if err == nil && len(diff) > 0 {
		if exact {
			err = errors.New("nowy kontener wyszedłby inny niż stary (" + strings.Join(diff, ", ") + "); nic nie zostało zmienione")
		} else {
			logl("różnice względem starego kontenera: " + strings.Join(diff, ", "))
		}
	}
	if err != nil {
		if e2 := run(adoptScript("adopt-undo", &e, adoptUndo, adoptUndoSh)); e2 != nil {
			err = e2
		}
		fail(err)
		return
	}
	if err := run(adoptScript("adopt-switch", &e, adoptUndo, adoptSwitchSh, stackUp, "gone\n")); err != nil {
		fail(err)
		return
	}
	finish(true, "działa", done)
}
