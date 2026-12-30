package core

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"regexp"
	"strings"
	"time"
)

// Zmiana nazwy stacka. Od nazwy zależą nazwy wolumenów, więc plik dostaje dotychczasowe nazwy wprost, a compose
// musi pod nową nazwą wskazać dokładnie te same wolumeny, inaczej nic się nie zaczyna. Stare kontenery czekają
// zatrzymane, dopóki nowe nie wstaną; gdy nie wstaną, wraca wszystko, co było.

// najpierw odczyt i powody, dla których nazwy nie da się bezpiecznie zmienić; ND to katalog po zmianie
const renameReadSh = `case "$why" in "") ;; *) die "tego stacka nie da się tu edytować" ;; esac
docker compose version >/dev/null 2>&1 || die "na tej maszynie nie ma docker compose"
[ -z "$(docker ps -aq --filter "label=com.docker.compose.project=$N")" ] || die "stack o tej nazwie już jest na tej maszynie"
[ -z "$(docker volume ls -q --filter "label=com.docker.compose.project=$N")" ] || die "są już wolumeny po stacku o tej nazwie; wybierz inną"
all=" $(docker ps -aq --no-trunc | tr '\n' ' ')"
own=" $(docker ps -aq --no-trunc --filter "label=com.docker.compose.project=$P" | tr '\n' ' ')"
nets=" $(docker network ls -q --no-trunc --filter "label=com.docker.compose.project=$P" | tr '\n' ' ')"
ND=$(dirname "$DIR")/$N
if [ "$(basename "$DIR")" != "$P" ] || [ -e "$ND" ] || [ -L "$DIR" ] || [ "$(dirname "$F")" != "$DIR" ] || [ -n "$E" -a "$(dirname "$E")" != "$DIR" ] || [ ! -w "$(dirname "$DIR")" ] || mountpoint -q "$DIR" 2>/dev/null; then ND=$DIR
elif grep -qF "$DIR" "$F" 2>/dev/null || { [ -f "$EF" ] && grep -qF "$DIR" "$EF"; }; then ND=$DIR; fi
for i in $all; do case "$own" in *" $i "*) continue ;; esac
	nm=$(docker inspect -f '{{.Name}}' "$i" | cut -c2-)
	case "$(docker inspect -f '{{.HostConfig.NetworkMode}}' "$i")" in container:*) x=$(docker inspect -f '{{.HostConfig.NetworkMode}}' "$i"); case "$own" in *" ${x#container:} "*) die "z sieci tego stacka korzysta też kontener $nm" ;; esac ;; esac
	for x in $(docker inspect -f '{{range .NetworkSettings.Networks}}{{.NetworkID}} {{end}}' "$i"); do case "$nets" in *" $x "*) die "z sieci tego stacka korzysta też kontener $nm" ;; esac; done
	docker inspect -f '{{range .Mounts}}{{println .Source}}{{end}}' "$i" | grep -qE "^$(printf '%s' "$DIR" | sed 's/[.[\*^$+?(){}|]/\\&/g')(/|$)" && ND=$DIR
done
sv=$(live --profile '*' config --services 2>/dev/null) || die "plik compose ma błąd; nic nie zostało zmienione"
for i in $own; do x=$(lab service "$i"); printf '%s\n' "$sv" | grep -qxF "$x" || die "stack ma kontener usługi, której nie ma w pliku: $x"; done
if [ "$(id -u)" != 0 ]; then for i in $own; do ! docker inspect -f '{{range .Mounts}}{{if eq .Type "volume"}}{{println .Name}}{{end}}{{end}}' "$i" | grep -qE '^[0-9a-f]{64}$' || die "stack ma wolumeny bez nazwy, a ich przeniesienie wymaga roota"; done; fi
echo "@nd $ND"
base64 -w 3000 < "$F" | sed 's/^/@c /'
if [ -f "$EF" ]; then echo "@env"; base64 -w 3000 < "$EF" | sed 's/^/@v /'; fi
j=$(live --profile '*' config --format json 2>/dev/null) || die "plik compose ma błąd; nic nie zostało zmienione"
printf '%s' "$j" | base64 -w 3000 | sed 's/^/@j /'
echo; echo "@end"
`

// nowa treść pod nową nazwą, jeszcze na plikach tymczasowych
const renameCheckSh = `j=$(c --profile '*' config --format json 2>/dev/null) || die "plik compose ma błąd; nic nie zostało zmienione"
printf '%s' "$j" | base64 -w 3000 | sed 's/^/@j /'
echo; echo "@end"
`

const renameGoSh = `R=$(mktemp -d) || die "nie da się zapisać pliku"
cp "$t" "$R/nc" && cp "$te" "$R/ne" && cp -p "$F" "$R/c" || die "nie da się zapisać pliku"
[ ! -f "$EF" ] || cp -p "$EF" "$R/e"
rm -f "$t" "$te"; trap 'rm -rf "$R"' EXIT
OP=$P; ODIR=$DIR; OF=$F; OE=$E; OEF=$EF; OV=$V
run=$(docker ps -q --filter "label=com.docker.compose.project=$OP" | head -1)
UPS=; UPX=
for s in $(for i in $ids; do lab service "$i"; done | sort -u); do UPS="$UPS $s"
	n=$(docker ps -aq --filter "label=com.docker.compose.project=$OP" --filter "label=com.docker.compose.service=$s" | wc -l); [ "$n" -lt 2 ] || UPX="$UPX --scale $s=$n"
done
for i in $ids; do echo "$i|$(docker inspect -f '{{.Name}}' "$i" | cut -c2-)|$(lab service "$i")|$(lab container-number "$i")"; done > "$R/old"
old() { P=$OP; DIR=$ODIR; F=$OF; E=$OE; EF=$OEF; }
new() { P=$N; DIR=$ND; F=$ND/$(basename "$OF"); EF=$ND/$(basename "$OEF"); [ -z "$OE" ] || E=$EF; [ "$ND" != "$ODIR" ] || { F=$OF; E=$OE; EF=$OEF; }; }
rmnet() { for x in $(docker network ls -q --filter "label=com.docker.compose.project=$1"); do docker network rm "$x" >/dev/null 2>&1; done; }
undo() {
	echo "@@ Powrót do dawnej nazwy"
	for i in $(docker ps -aq --filter "label=com.docker.compose.project=$N"); do docker rm -fv "$i" >/dev/null 2>&1; done
	rmnet "$N"
	[ "$ND" = "$ODIR" ] || [ ! -d "$ND" ] || mv "$ND" "$ODIR"
	cat "$R/c" > "$OF"; [ ! -f "$R/e" ] || cat "$R/e" > "$OEF"
	while IFS='|' read -r i nm s k; do [ "$(docker inspect -f '{{.Name}}' "$i" 2>/dev/null)" = "/$nm" ] || docker rename "$i" "$nm" >/dev/null 2>&1; done < "$R/old"
	old
	if [ -n "$run" ]; then live up -d --force-recreate $UPX $UPS 2>&1; else live up --no-start --force-recreate $UPX $UPS 2>&1; fi
}
die() { trap - HUP INT TERM; if undo; then echo "@e $*; stack działa znowu pod dawną nazwą"; else echo "@e $*; dawny stack też nie ruszył"; fi; exit 1; }
trap 'die "przerwane"' HUP INT TERM
echo "@@ Zatrzymanie stacka"
[ -z "$run" ] || live stop 2>&1 || die "Docker nie zatrzymał stacka"
while IFS='|' read -r i nm s k; do docker rename "$i" "$nm-stary" || exit 1; done < "$R/old" || die "Docker nie zmienił nazwy kontenera"
rmnet "$OP"
echo "@@ Zapis plików"
[ "$ND" = "$ODIR" ] || mv "$ODIR" "$ND" || die "nie da się przenieść katalogu"
new
cat "$R/nc" > "$F" || die "nie da się zapisać pliku"
[ "$HASE" = 0 ] || cat "$R/ne" > "$EF" || die "nie da się zapisać pliku"
for s in $UPS; do ! docker image inspect "$OP-$s" >/dev/null 2>&1 || docker tag "$OP-$s" "$N-$s"; done
echo "@@ Nowe kontenery"
live up --no-start $UPX $UPS 2>&1 || die "docker compose nie utworzył kontenerów"
# wolumeny bez nazwy: nowe kontenery mają puste, więc dostają to, co było w starych
vols() { docker inspect -f '{{range .Mounts}}{{if eq .Type "volume"}}{{println .Destination .Name}}{{end}}{{end}}' "$1"; }
while IFS='|' read -r i nm s k; do
	w=$(docker ps -aq --filter "label=com.docker.compose.project=$N" --filter "label=com.docker.compose.service=$s" --filter "label=com.docker.compose.container-number=$k" | head -1)
	[ -n "$w" ] || { echo "brak kontenera usługi $s"; exit 1; }
	vols "$i" | while IFS= read -r l; do v=${l##* }; p=${l% *}; [ -n "$v" ] || continue
		x=$(vols "$w" | while IFS= read -r y; do [ "${y% *}" != "$p" ] || echo "${y##* }"; done)
		[ "$x" != "$v" ] || continue
		case "$v$x" in *[!0-9a-f]*) echo "inny wolumen w $p"; exit 1 ;; esac
		[ ${#v} = 64 ] && [ ${#x} = 64 ] || { echo "inny wolumen w $p"; exit 1; }
		a=$(docker volume inspect -f '{{.Mountpoint}}' "$v") && b=$(docker volume inspect -f '{{.Mountpoint}}' "$x") && [ -d "$a" ] && [ -d "$b" ] || exit 1
		find "$b" -mindepth 1 -delete && cp -a "$a/." "$b/" || exit 1
	done || exit 1
done < "$R/old" || die "nie udało się przenieść danych"
if [ -z "$run" ]; then echo "stack nie działał, więc czeka zatrzymany pod nową nazwą"; trap - HUP INT TERM; fin; echo "@ok"; exit 0; fi
`

// sprzątanie po udanej zmianie; dawne wersje plików nie znają nowych nazw wolumenów, więc znikają z listy
const renameFin = `fin() {
	while IFS='|' read -r i nm s k; do docker rm "$i" >/dev/null 2>&1; done < "$R/old"
	for y in $(docker images --format '{{.Repository}}:{{.Tag}}' "baldur-poprzednia/$OP" 2>/dev/null); do docker image rm "$y" >/dev/null 2>&1; done
	[ ! -d "$OV" ] || mv "$OV" "$OV.dawne-$(date +%Y%m%d%H%M%S)"
	[ "$ND" = "$ODIR" ] || echo "katalog: $ND"
}
`

var (
	reVolTop  = regexp.MustCompile(`^volumes:\s*(#.*)?$`)
	reYmlKey  = regexp.MustCompile(`^(\s*)(?:"([\w.-]+)"|'([\w.-]+)'|([\w.-]+)):(?:\s+(.*))?$`)
	reTopName = regexp.MustCompile(`(?m)^name:[^\r\n]*`)
	reEnvName = regexp.MustCompile(`(?m)^(\s*(?:export\s+)?COMPOSE_PROJECT_NAME\s*=)[^\r\n]*`)
)

// volNames – dopisuje wolumenom ich obecne nazwy. Rozumie zwykły zapis; przy innym zwraca false.
func volNames(text string, names map[string]string) (string, bool) {
	if len(names) == 0 {
		return text, true
	}
	nl := "\n"
	if strings.Contains(text, "\r\n") {
		nl = "\r\n"
	}
	l := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	blank := func(s string) bool { s = strings.TrimSpace(s); return s == "" || s[0] == '#' }
	ind := func(s string) int { return len(s) - len(strings.TrimLeft(s, " ")) }
	i := 0
	for i < len(l) && !reVolTop.MatchString(l[i]) {
		i++
	}
	if i == len(l) {
		return text, false
	}
	out, n, base := append([]string{}, l[:i+1]...), 0, 0
	for i++; i < len(l); i++ {
		s := l[i]
		if blank(s) {
			out = append(out, s)
			continue
		}
		if ind(s) == 0 {
			break
		}
		if base == 0 {
			base = ind(s)
		}
		m := reYmlKey.FindStringSubmatch(s)
		if ind(s) != base || m == nil {
			out = append(out, s)
			continue
		}
		want := names[m[2]+m[3]+m[4]]
		if want == "" {
			out = append(out, s)
			continue
		}
		k := i + 1
		for k < len(l) && blank(l[k]) {
			k++
		}
		rest, _, _ := strings.Cut(" "+m[5], " #")
		rest = strings.TrimSpace(rest)
		pad := strings.Repeat(" ", base)
		head := s[:strings.Index(s, ":")+1]
		switch {
		case (rest == "" || rest == "{}" || rest == "null" || rest == "~") && (k == len(l) || ind(l[k]) <= base):
			out = append(out, head, pad+pad+"name: "+want, pad+pad+"external: true")
		case rest == "" && k < len(l) && ind(l[k]) > base:
			out = append(out, s, strings.Repeat(" ", ind(l[k]))+"name: "+want)
		default:
			return text, false
		}
		n++
	}
	return strings.Join(append(out, l[i:]...), nl), n == len(names)
}

type renameCfg struct {
	Volumes map[string]*struct {
		Name     string `json:"name"`
		External any    `json:"external"`
	} `json:"volumes"`
}

func (c *renameCfg) names() map[string]string {
	m := map[string]string{}
	for k, v := range c.Volumes {
		if v != nil {
			m[k] = v.Name
		}
	}
	return m
}

// StackRename – ten sam stack pod nową nazwą
func (a *App) StackRename(e StackEdit) error {
	switch {
	case !reProj.MatchString(e.Proj) || !reProj.MatchString(e.New):
		return errors.New("nazwa stacka: małe litery, cyfry, myślnik i podkreślenie")
	case e.Proj == e.New:
		return errors.New("to jest ta sama nazwa")
	}
	if _, _, _, err := a.termTarget(e.Target); err != nil {
		return err
	}
	key, kind, id, name := a.stackItem(e.Target)
	j, err := a.startJob("stack", "Zmiana nazwy stacka "+e.Proj+" → "+e.New)
	if err != nil {
		return err
	}
	q := &QItem{Key: key, Kind: kind, ID: id, Name: name, State: "run", Note: e.New, Steps: []Step{}, Log: []string{}, Count: -1, Started: time.Now().Unix()}
	a.mu.Lock()
	j.Queue = append(j.Queue, q)
	a.mu.Unlock()
	a.changed()
	log.Printf("docker stack %s on %s: rename to %s", e.Proj, e.Target, e.New)
	go a.doRename(j, q, e)
	return nil
}

func (a *App) doRename(j *Job, q *QItem, e StackEdit) {
	step, logl, finish := a.stepJob(j, q)
	run := func(limit time.Duration, script []byte) (*adoptOut, error) {
		ctx, cancel := context.WithTimeout(a.ctx, limit)
		defer cancel()
		o := &adoptOut{}
		_, err := a.stackRun(ctx, e.Target, script, func(l string) {
			l = strings.TrimRight(l, "\r")
			switch {
			case strings.HasPrefix(l, "@fail"): // po nieudanej próbie wraca dawny stack
			case strings.HasPrefix(l, "@@ "):
				logl(l)
			case strings.HasPrefix(l, "@"):
				o.line(l)
			case l != "":
				logl(l)
			}
		})
		switch {
		case err != nil:
			return nil, err
		case o.msg != "":
			logl("błąd: " + o.msg)
			return nil, errors.New(o.msg)
		case o.bad:
			return nil, errors.New("plik compose ma błąd; nic nie zostało zmienione")
		case !o.end:
			return nil, errors.New("połączenie zostało przerwane – sprawdź stan stacka")
		}
		return o, nil
	}
	fail := func(err error) { finish(false, "bez zmian", e.Proj+": "+err.Error()) }
	script := func(step string, body ...string) []byte {
		return stackScript(step, e.Proj, &e, append([]string{"N=" + quote(e.New) + "\n"}, body...)...)
	}
	step("Sprawdzenie plików")
	o, err := run(3*time.Minute, script("rename-read", renameReadSh))
	if err != nil {
		fail(err)
		return
	}
	var was, now renameCfg
	text, dir := string(o.b64("@c")), o.one("@nd")
	if text == "" || !strings.HasPrefix(dir, "/") || json.Unmarshal(o.b64("@j"), &was) != nil {
		fail(errors.New("maszyna nie odpowiedziała"))
		return
	}
	e.Sum, e.HasEnv, e.Env, e.EnvSum = sum256(text), o.val["@env"] != nil, string(o.b64("@v")), ""
	if e.HasEnv {
		e.EnvSum = sum256(e.Env)
	}
	own := map[string]string{} // wolumeny nazwane od stacka
	for k, v := range was.names() {
		if v == e.Proj+"_"+k {
			own[k] = v
		}
	}
	hard := errors.New("nazw wolumenów nie da się bezpiecznie wpisać do tego pliku; nic nie zostało zmienione")
	var ok bool
	if e.Text, ok = volNames(text, own); !ok {
		fail(hard)
		return
	}
	if reTopName.MatchString(e.Text) {
		e.Text = reTopName.ReplaceAllString(e.Text, "name: "+e.New)
	} else if dir[strings.LastIndex(dir, "/")+1:] != e.New { // katalog zostaje pod dawną nazwą, więc nazwa musi być w pliku
		e.Text = "name: " + e.New + "\n" + e.Text
	}
	e.Env = reEnvName.ReplaceAllString(e.Env, "${1}"+e.New)
	if o, err = run(3*time.Minute, script("rename-check", "P=$N\n", stackTmp, renameCheckSh)); err != nil {
		fail(err)
		return
	}
	if json.Unmarshal(o.b64("@j"), &now) != nil || !sameNames(was.names(), now.names()) {
		fail(hard)
		return
	}
	if _, err = run(45*time.Minute, script("rename-go", "ND="+quote(dir)+"\n", stackTmp, renameFin, renameGoSh, stackUp, "trap - HUP INT TERM\nfin\n")); err != nil {
		fail(err)
		return
	}
	finish(true, "działa", e.Proj+": nowa nazwa to "+e.New+" ✓")
}

func sameNames(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}
