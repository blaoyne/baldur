package core

// Stacki Dockera (projekty compose): odczyt i zmiana compose oraz .env, poprzednie wersje, start i stop całego stacka.
// Ścieżki bierze zawsze z etykiet kontenerów na maszynie; przeglądarka podaje tylko maszynę i nazwę projektu.
// Treść plików idzie wejściem SSH, nigdy w poleceniu, i nie trafia do logu Baldura.

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const stackMax = 256 << 10 // największy plik, jaki edytujemy

var (
	reProj     = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,127}$`)
	reStackVer = regexp.MustCompile(`^\d{14}$`)
	reAnsi     = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]")
)

// AppStack – stack na liście. Why: "" = można edytować, inaczej powód: portainer | missing | many | include
type AppStack struct {
	Name string `json:"name"`
	Dir  string `json:"dir,omitempty"`
	Why  string `json:"why,omitempty"`
}

// StackVer – poprzednia wersja; Kept: obrazy dalej są na dysku
type StackVer struct {
	ID   string `json:"id"`
	Kept bool   `json:"kept"`
}

// StackFiles – pliki stacka z sumami, po których widać zmianę zrobioną w międzyczasie na maszynie
type StackFiles struct {
	Name    string     `json:"name"`
	Dir     string     `json:"dir"`
	File    string     `json:"file"`
	Why     string     `json:"why,omitempty"`
	Text    string     `json:"text"`
	Sum     string     `json:"sum"`
	EnvFile string     `json:"envFile"`
	HasEnv  bool       `json:"hasEnv"`
	Env     string     `json:"env"`
	EnvSum  string     `json:"envSum"`
	Vers    []StackVer `json:"vers"`
	Proxy   bool       `json:"proxy,omitempty"` // przez ten stack może iść połączenie z Baldurem
	Notes   []string   `json:"notes,omitempty"` // przejmowanie: na co zwrócić uwagę
}

// StackEdit – nowa treść z przeglądarki razem z sumami plików, które ona widziała
type StackEdit struct {
	Target string   `json:"target"`
	Proj   string   `json:"proj"`
	Text   string   `json:"text"`
	Sum    string   `json:"sum"`
	HasEnv bool     `json:"hasEnv"`
	Env    string   `json:"env"`
	EnvSum string   `json:"envSum"`
	Safe   bool     `json:"safe"`  // najpierw migawka, a gdy maszyna ich nie robi – pełna kopia
	Rm     []string `json:"rm"`    // kontenery usług, których nie ma już w pliku
	Ver    string   `json:"ver"`   // przywracana wersja
	Adopt  string   `json:"adopt"` // przejmowanie: "stack" (z Portainera) | "ct" (kontener bez compose); Proj to nowa nazwa stacka
	Old    string   `json:"old"`   // przejmowany kontener
	New    string   `json:"new"`   // nowa nazwa stacka
}

// StackChange – co stanie się z kontenerem: same | new | recreate | gone
type StackChange struct {
	Svc  string `json:"svc"`
	Name string `json:"name"`
	What string `json:"what"`
	Img  bool   `json:"img,omitempty"` // zmienia się obraz
}

// StackPlan – wynik sprawdzenia; Snap: yes | no | host
type StackPlan struct {
	Err  string        `json:"err,omitempty"`
	Warn []string      `json:"warn,omitempty"`
	Cts  []StackChange `json:"cts"`
	Snap string        `json:"snap"`
	Diff []string      `json:"diff,omitempty"` // przejmowanie: co będzie inne niż teraz
}

func sum256(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

// stackBase – wspólny początek skryptów
const stackBase = `H=$(getent passwd "$(id -u)" 2>/dev/null | cut -d: -f6); [ -n "$H" ] || H=${HOME:-/root}
export HOME="$H" LC_ALL=C.UTF-8
umask 077
die() { echo "@e $*"; exit 1; }
command -v docker >/dev/null 2>&1 || die "na tej maszynie nie ma Dockera"
`

const stackHead = stackBase + `ids=$(docker ps -aq --filter "label=com.docker.compose.project=$P" 2>/dev/null)
[ -n "$ids" ] || die "nie ma już takiego stacka"
id=$(docker ps -q --filter "label=com.docker.compose.project=$P" | head -1); [ -n "$id" ] || id=$(printf '%s\n' "$ids" | head -1)
lab() { docker inspect -f "{{index .Config.Labels \"com.docker.compose.$1\"}}" "${2:-$id}" 2>/dev/null | sed 's/^<no value>$//'; }
DIR=$(lab project.working_dir); F=$(lab project.config_files); E=$(lab project.environment_file)
EF=${E:-$DIR/.env}; V="$H/.baldur/stacks/$P"; why=
case "$F" in *,*) why=many ;; "") why=missing ;; *) [ -f "$F" ] || why=missing ;; esac
case "$E" in *,*) why=many ;; esac
case "$F" in /data/compose/*) [ "$why" != missing ] || why=portainer ;; esac
[ -n "$why" ] || ! grep -q '^include:' "$F" || why=include
sum() { if [ -f "$1" ]; then sha256sum < "$1" | cut -d' ' -f1; else echo -; fi; }
live() { set -- -p "$P" -f "$F" "$@"; [ -z "$E" ] || set -- --env-file "$E" "$@"; (cd "$DIR" && docker compose --progress plain "$@"); }
imgs() { for i in $ids; do printf '%s|%s|%s|%s\n' "$(lab service "$i")" "$(docker inspect -f '{{.Config.Image}}' "$i")" "$(docker inspect -f '{{.Image}}' "$i")" "$(docker image inspect -f '{{range .RepoDigests}}{{.}} {{end}}' "$(docker inspect -f '{{.Image}}' "$i")" 2>/dev/null | cut -d' ' -f1)"; done | sort -u; }
`

const stackReadSh = `echo "@w $why"; echo "@d $DIR"; echo "@f $F"; echo "@n $EF"
for i in $ids; do docker inspect -f '@i {{.Config.Image}}' "$i"; done
[ -z "$why" ] || { echo "@end"; exit 0; }
[ "$(wc -c < "$F")" -le ` + "262144" + ` ] || die "plik jest za duży do edycji"
base64 -w 3000 < "$F" | sed 's/^/@c /'
if [ -f "$EF" ]; then echo "@env"; base64 -w 3000 < "$EF" | sed 's/^/@v /'; fi
for d in $(ls -1r "$V" 2>/dev/null | grep -E '^[0-9]{14}$'); do
	k=1; while IFS='|' read -r s r x g; do docker image inspect "$x" >/dev/null 2>&1 || k=0; done < "$V/$d/images"
	echo "@ver $d $k"
done
echo "@end"
`

// nowe pliki leżą chwilę obok prawdziwych (compose liczy ścieżki od katalogu), z prawami tylko dla właściciela
const stackTmp = `[ -z "$why" ] || die "tego stacka nie da się tu edytować"
[ "$(sum "$F")" = "$SUM" ] && [ "$(sum "$EF")" = "$ESUM" ] || die "plik zmienił się w międzyczasie na maszynie – otwórz edycję jeszcze raz"
docker compose version >/dev/null 2>&1 || die "na tej maszynie nie ma docker compose"
t=$(mktemp "$(dirname "$F")/.baldur-XXXXXX") && te=$(mktemp "$(dirname "$F")/.baldur-XXXXXX") || die "nie da się zapisać w katalogu $(dirname "$F")"
trap 'rm -f "$t" "$te"' EXIT
trap 'exit 1' HUP INT TERM
newc | base64 -d > "$t" || die "nie udało się przesłać pliku"
newe | base64 -d > "$te" || die "nie udało się przesłać pliku"
c() { set -- -p "$P" --project-directory "$DIR" -f "$t" "$@"; [ "$HASE" = 0 ] || set -- --env-file "$te" "$@"; (cd "$DIR" && docker compose --progress plain "$@"); }
clean() { sed -e "s#$t#$(basename "$F")#g" -e "s#$(basename "$t")#$(basename "$F")#g" -e "s#$te#.env#g"; }
NR=; [ "$HASE" = 0 ] || [ -f "$EF" ] || NR=--no-env-resolution # .env dopiero powstanie, a compose może go już wskazywać
o=$(c config -q $NR 2>&1) || { printf '%s\n' "$o" | clean | sed 's/^/@x /'; echo "@bad"; exit 0; }
`

const stackCheckSh = `printf '%s\n' "$o" | sed -n 's/.*msg="\(.*\)".*/\1/p' | sed 's/\\"/"/g' | clean | sort -u | grep -v 'attribute .version. is obsolete' | sed 's/^/@warn /'
c config $NR --hash '*' 2>/dev/null | sed 's/^/@h /'
c --profile '*' config $NR --services 2>/dev/null | sed 's/^/@a /'
if j=$(c config --no-env-resolution --format json 2>/dev/null); then printf '%s' "$j" | base64 -w 3000 | sed 's/^/@j /'; else echo "@nojson"; fi
for i in $ids; do echo "@r $(lab service "$i")|$(docker inspect -f '{{.Name}}' "$i" | cut -c2-)|$(lab config-hash "$i")|$(docker inspect -f '{{.Config.Image}}' "$i")"; done
echo "@env $EF"
echo "@end"
`

// brakujące obrazy pobieramy, zanim cokolwiek się zmieni; „missing” nie rusza znaczników, które już są na dysku
const stackPullSh = `echo "@@ Pobranie brakujących obrazów"
if [ -n "$NR" ]; then o=
	for x in $(c config $NR --images 2>/dev/null); do docker image inspect "$x" >/dev/null 2>&1 || docker pull -q "$x" 2>&1; done
elif ! o=$(c pull --policy missing --ignore-buildable 2>&1); then
	case "$o" in *"unknown flag"*) ;; *) printf '%s\n' "$o" | tail -20; die "nie udało się pobrać obrazu; nic nie zostało zmienione" ;; esac
fi
[ -z "$o" ] || printf '%s\n' "$o" | grep -v ' Skipped' | tail -20
echo "@ok"
`

// keep – obecne pliki i obrazy jako poprzednia wersja; pięć ostatnich, obraz na dysku trzyma tylko najnowsza z nich
const stackKeep = `keep() {
	n=$(date +%Y%m%d%H%M%S); mkdir -p "$V/$n" || die "nie da się zapisać poprzedniej wersji; nic nie zostało zmienione"
	cp "$F" "$V/$n/compose" || die "nie da się zapisać poprzedniej wersji; nic nie zostało zmienione"
	[ ! -f "$EF" ] || cp "$EF" "$V/$n/env"
	imgs > "$V/$n/images"
	for x in $(docker images -q "baldur-poprzednia/$P" 2>/dev/null | sort -u); do for y in $(docker image inspect -f '{{range .RepoTags}}{{.}} {{end}}' "$x"); do case "$y" in "baldur-poprzednia/$P:"*) docker image rm "$y" >/dev/null 2>&1 ;; esac; done; done
	while IFS='|' read -r s r x g; do docker tag "$x" "baldur-poprzednia/$P:$s" 2>/dev/null; done < "$V/$n/images"
	for x in $(ls -1r "$V" | grep -E '^[0-9]{14}$' | tail -n +6); do rm -rf "${V:?}/$x"; done
}
# put ŹRÓDŁO CEL – podmiana jednym ruchem, z dawnym właścicielem i prawami; dowiązanie zostaje dowiązaniem
put() {
	r=$2; m=$F
	if [ -e "$2" ]; then r=$(readlink -f "$2"); m=$r; fi
	q=$(mktemp "$(dirname "$r")/.baldur-XXXXXX") || die "nie da się zapisać pliku"
	cat "$1" > "$q" && chown --reference="$m" "$q" 2>/dev/null
	if [ -e "$2" ]; then chmod --reference="$r" "$q"; else chmod 600 "$q"; fi
	mv "$q" "$r" || die "nie da się zapisać pliku"
}
`

const stackUp = `echo "@@ Uruchomienie"
live up -d $UPX $UPS 2>&1 || { echo "@fail"; die "docker compose nie uruchomił stacka"; }
printf '%s\n' "$RM" | while read -r s; do [ -n "$s" ] || continue
	for i in $(docker ps -aq --filter "label=com.docker.compose.project=$P" --filter "label=com.docker.compose.service=$s"); do docker rm -f "$i" >/dev/null 2>&1 && echo "usunięty kontener: $s"; done
done
echo "@@ Sprawdzenie, czy usługi działają"
good=0; bad=; slow=; n=0
while [ $n -lt ${BALDUR_TRIES:-60} ]; do n=$((n + 1)); bad=; slow=; loop=
	for i in $(docker ps -aq --filter "label=com.docker.compose.project=$P"); do
		x=$(docker inspect -f '{{.State.Status}}|{{.State.ExitCode}}|{{.RestartCount}}|{{.Name}}' "$i" 2>/dev/null) || continue
		h=$(docker ps -a --filter "id=$i" --format '{{.Status}}'); nm=${x##*|/}; rc=$(echo "$x" | cut -d'|' -f3)
		case "$x|$h" in
		"exited|0|"*) ;;
		"running|"*"(unhealthy)") bad="$bad $nm" ;;
		"running|"*"(health: starting)") slow="$slow $nm" ;;
		"running|"*) [ "$rc" = "$(cat "$R/$i" 2>/dev/null || echo "$rc")" ] || slow="$slow $nm"; echo "$rc" > "$R/$i" ;;
		*) bad="$bad $nm" ;;
		esac
		[ "$rc" -lt 5 ] || loop=1
	done
	if [ -z "$bad$slow" ]; then good=$((good + 1)); [ $good -lt 10 ] || break; else good=0; fi
	[ -z "$loop" ] || [ -z "$bad" ] || break
	sleep ${BALDUR_WAIT:-3}
done
if [ -n "$bad" ]; then echo "@fail$bad"; die "nie działa:$bad"; fi
[ -z "$slow" ] || echo "jeszcze startuje:$slow"
echo "@ok"
`

const stackApplySh = `R=$(mktemp -d); trap 'rm -rf "$R" "$t" "$te"' EXIT
same=1; [ "$(sum "$t")" = "$SUM" ] || same=0
if [ "$HASE" = 1 ]; then [ "$(sum "$te")" = "$ESUM" ] || same=0; fi
if [ $same = 0 ]; then
	echo "@@ Zapis plików"
	keep
	[ "$(sum "$t")" = "$SUM" ] || put "$t" "$F"
	if [ "$HASE" = 1 ] && [ "$(sum "$te")" != "$ESUM" ]; then put "$te" "$EF"; fi
fi
`

const stackRestoreSh = `[ -z "$why" ] || [ -d "$V/$VER" ] || die "tego stacka nie da się tu edytować"
[ -f "$V/$VER/compose" ] || die "nie ma już tej wersji"
R=$(mktemp -d); trap 'rm -rf "$R"' EXIT
echo "@@ Obrazy"
cp -r "$V/$VER" "$R/w" || die "nie da się odczytać tej wersji"
while IFS='|' read -r s r x g; do [ -n "$x" ] || continue
	[ "$(docker image inspect -f '{{.Id}}' "$r" 2>/dev/null)" != "$x" ] || continue
	if ! docker image inspect "$x" >/dev/null 2>&1; then
		[ -n "$g" ] || die "obrazu usługi $s nie ma już na dysku i nie da się go pobrać; nic nie zostało zmienione"
		echo "pobieram: $r"; docker pull -q "$g" >/dev/null 2>&1 || die "nie udało się pobrać obrazu usługi $s; nic nie zostało zmienione"
		x=$g
	fi
	echo "$x|$r" >> "$R/tags"
done < "$R/w/images"
echo "@@ Pliki"
keep
[ ! -f "$R/tags" ] || while IFS='|' read -r x r; do case "$r" in sha256:*|*@*) ;; *) docker tag "$x" "$r" ;; esac; done < "$R/tags"
put "$R/w/compose" "$F"
if [ -f "$R/w/env" ]; then put "$R/w/env" "$EF"; elif [ -f "$EF" ]; then rm -f "$EF"; fi
`

func b64Fn(name, s string) string {
	b := base64.StdEncoding.EncodeToString([]byte(s))
	var w strings.Builder
	w.WriteString(name + "() { cat <<'BALDUR'\n")
	for len(b) > 0 {
		n := min(len(b), 1000)
		w.WriteString(b[:n] + "\n")
		b = b[n:]
	}
	w.WriteString("BALDUR\n}\n")
	return w.String()
}

func stackScript(step, proj string, e *StackEdit, body ...string) []byte {
	s := "# stack:" + step + "\nexport PATH=" + dockPath + "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin\nP=" + quote(proj) + "\n"
	if e != nil {
		esum := e.EnvSum
		if esum == "" {
			esum = "-"
		}
		s += "SUM=" + quote(e.Sum) + "\nESUM=" + quote(esum) + "\nHASE=" + b01(e.HasEnv) + "\nVER=" + quote(e.Ver) + "\nRM=" + quote(strings.Join(e.Rm, "\n")) + "\n" + b64Fn("newc", e.Text) + b64Fn("newe", e.Env)
	}
	return []byte(s + stackHead + strings.Join(body, ""))
}

const stackRunner = `sh -c 'f=$(umask 077; mktemp) && cat > "$f" && sh "$f" </dev/null 2>&1; r=$?; rm -f "$f"; exit $r'`

// stackRun – skrypt na maszynie; w LXC przez pct exec
func (a *App) stackRun(ctx context.Context, target string, script []byte, on func(string)) (int, error) {
	spec, _, _, err := a.termTarget(target)
	if err != nil {
		return 0, err
	}
	cmd := stackRunner
	if id, ok := strings.CutPrefix(target, "ct:"); ok {
		cmd = "pct exec " + id + " -- " + cmd
	}
	return a.run.Run(ctx, spec, cmd, script, on)
}

var reProxyImg = regexp.MustCompile(`(?i)(nginx-proxy-manager|traefik|caddy|cloudflared|nginx|haproxy|swag)`)

// StackRead – pliki stacka i lista poprzednich wersji
func (a *App) StackRead(target, proj string) (*StackFiles, error) {
	if !reProj.MatchString(proj) {
		return nil, errors.New("nieprawidłowa nazwa stacka")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 60*time.Second)
	defer cancel()
	r := &StackFiles{Name: proj, Vers: []StackVer{}}
	var c, e strings.Builder
	msg, end := "", false
	if _, err := a.stackRun(ctx, target, stackScript("read", proj, nil, stackReadSh), func(l string) {
		k, v, _ := strings.Cut(strings.TrimRight(l, "\r"), " ")
		switch k {
		case "@w":
			r.Why = v
		case "@d":
			r.Dir = v
		case "@f":
			r.File = v
		case "@n":
			r.EnvFile = v
		case "@i":
			r.Proxy = r.Proxy || reProxyImg.MatchString(v)
		case "@c":
			c.WriteString(v)
		case "@v":
			e.WriteString(v)
		case "@env":
			r.HasEnv = true
		case "@ver":
			d, k, _ := strings.Cut(v, " ")
			r.Vers = append(r.Vers, StackVer{ID: d, Kept: k == "1"})
		case "@e":
			msg = v
		case "@end":
			end = true
		}
	}); err != nil {
		return nil, err
	}
	if msg != "" {
		return nil, errors.New(msg)
	}
	if !end {
		return nil, errors.New("maszyna nie odpowiedziała")
	}
	if r.Why != "" {
		return r, nil
	}
	ct, err1 := base64.StdEncoding.DecodeString(c.String())
	et, err2 := base64.StdEncoding.DecodeString(e.String())
	if err1 != nil || err2 != nil {
		return nil, errors.New("maszyna nie odpowiedziała")
	}
	if !utf8.Valid(ct) || !utf8.Valid(et) {
		return nil, errors.New("plik nie jest zwykłym tekstem")
	}
	r.Text, r.Env, r.Sum = string(ct), string(et), sum256(string(ct))
	if r.HasEnv {
		r.EnvSum = sum256(r.Env)
	}
	return r, nil
}

func (e *StackEdit) check() error {
	switch {
	case !reProj.MatchString(e.Proj):
		return errors.New("nieprawidłowa nazwa stacka")
	case len(e.Text) > stackMax || len(e.Env) > stackMax:
		return errors.New("plik jest za duży do edycji")
	case strings.TrimSpace(e.Text) == "":
		return errors.New("plik compose jest pusty")
	case strings.ContainsRune(e.Text+e.Env, 0):
		return errors.New("plik nie jest zwykłym tekstem")
	}
	if e.Adopt != "" && e.Adopt != "stack" && (e.Adopt != "ct" || !reDockName.MatchString(e.Old)) {
		return errors.New("nieprawidłowa nazwa kontenera")
	}
	for _, s := range e.Rm {
		if !reDockName.MatchString(s) {
			return errors.New("nieprawidłowa nazwa kontenera")
		}
	}
	return nil
}

// StackCheck – sprawdza nowe pliki i mówi, co zmiana zrobi z kontenerami; niczego nie zapisuje
func (a *App) StackCheck(e StackEdit) (*StackPlan, error) {
	if err := e.check(); err != nil {
		return nil, err
	}
	if e.Adopt != "" {
		return a.adoptCheck(e)
	}
	ctx, cancel := context.WithTimeout(a.ctx, 90*time.Second)
	defer cancel()
	snap := make(chan string, 1)
	go func() { snap <- a.stackSnap(ctx, e.Target) }()
	var out []string
	if _, err := a.stackRun(ctx, e.Target, stackScript("check", e.Proj, &e, stackTmp, stackCheckSh), func(l string) {
		if len(out) < 5000 {
			out = append(out, strings.TrimRight(l, "\r"))
		}
	}); err != nil {
		return nil, err
	}
	p, err := parseStackPlan(out, sumOr(e.HasEnv, e.Env) != e.EnvSum)
	if err != nil {
		return nil, err
	}
	p.Snap = <-snap
	return p, nil
}

func sumOr(has bool, s string) string {
	if !has {
		return ""
	}
	return sum256(s)
}

func parseStackPlan(lines []string, envChanged bool) (*StackPlan, error) {
	p := &StackPlan{Cts: []StackChange{}}
	hash := map[string]string{}
	var order, all, errs []string
	var js strings.Builder
	type have struct{ svc, name, hash, img string }
	var cts []have
	envFile, nojson, bad, end := "", false, false, false
	for _, l := range lines {
		k, v, _ := strings.Cut(l, " ")
		switch k {
		case "@e":
			return nil, errors.New(v)
		case "@x":
			errs = append(errs, v)
		case "@bad":
			bad = true
		case "@warn":
			p.Warn = append(p.Warn, v)
		case "@h":
			if f := strings.Fields(v); len(f) == 2 {
				hash[f[0]] = f[1]
				order = append(order, f[0])
			}
		case "@a":
			all = append(all, v)
		case "@j":
			js.WriteString(v)
		case "@nojson":
			nojson = true
		case "@r":
			if f := strings.SplitN(v, "|", 4); len(f) == 4 {
				cts = append(cts, have{f[0], f[1], f[2], f[3]})
			}
		case "@env":
			envFile = v
		case "@end":
			end = true
		}
	}
	if bad {
		p.Err = strings.Join(errs, "\n")
		return p, nil
	}
	if !end || len(hash) == 0 {
		return nil, errors.New("maszyna nie odpowiedziała")
	}
	// zmienne z env_file nie wchodzą do skrótu policzonego na plikach tymczasowych, bo wskazuje on prawdziwy plik
	var cfg struct {
		Services map[string]struct {
			Image   string `json:"image"`
			EnvFile []struct {
				Path string `json:"path"`
			} `json:"env_file"`
		} `json:"services"`
	}
	if b, err := base64.StdEncoding.DecodeString(js.String()); err != nil || json.Unmarshal(b, &cfg) != nil {
		nojson = true
	}
	slices.Sort(order)
	for _, s := range order {
		found := false
		x, img := cfg.Services[s], ""
		if !nojson {
			img = x.Image
		}
		usesEnv := nojson
		for _, f := range x.EnvFile {
			usesEnv = usesEnv || f.Path == envFile
		}
		for _, c := range cts {
			if c.svc != s {
				continue
			}
			found = true
			what := "same"
			if c.hash != hash[s] || envChanged && usesEnv {
				what = "recreate"
			}
			p.Cts = append(p.Cts, StackChange{Svc: s, Name: c.name, What: what, Img: what == "recreate" && img != "" && !sameImage(img, c.img)})
		}
		if !found {
			p.Cts = append(p.Cts, StackChange{Svc: s, Name: s, What: "new"})
		}
	}
	for _, c := range cts {
		if hash[c.svc] == "" && !slices.Contains(all, c.svc) && !slices.ContainsFunc(p.Cts, func(x StackChange) bool { return x.Svc == c.svc }) {
			p.Cts = append(p.Cts, StackChange{Svc: c.svc, Name: c.name, What: "gone"})
		}
	}
	return p, nil
}

// stackSnap – czy przed zmianą da się zrobić migawkę
func (a *App) stackSnap(ctx context.Context, target string) string {
	id, ok := strings.CutPrefix(target, "ct:")
	if !ok || !reCtID.MatchString(id) {
		return "host"
	}
	yes := false
	_, _ = a.run.Run(ctx, a.Config().Pve, "pvesh get /nodes/$(hostname)/lxc/"+id+"/feature --feature snapshot --output-format json </dev/null 2>/dev/null", nil, func(l string) {
		yes = yes || regexp.MustCompile(`"hasFeature"\s*:\s*(1|true)`).MatchString(l)
	})
	if yes {
		return "yes"
	}
	return "no"
}

func (a *App) stackItem(target string) (key, kind, id, name string) {
	if id, ok := strings.CutPrefix(target, "ct:"); ok {
		name = "CT " + id
		for _, m := range a.Machines() {
			if m.Kind == "CT" && m.ID == id {
				name = m.Name
			}
		}
		return MachineKey("CT", a.Config().Pve, id), "CT", id, name
	}
	t := strings.TrimPrefix(target, "host:")
	return MachineKey("HOST", t, ""), "HOST", "", a.hostLabel(t)
}

// StackApply – zapis plików i „docker compose up -d” całego stacka
func (a *App) StackApply(e StackEdit) error {
	if err := e.check(); err != nil {
		return err
	}
	if e.Adopt != "" {
		return a.adoptJob(e)
	}
	return a.stackJob(e, "Zmiana stacka "+e.Proj, false)
}

// StackRestore – poprzednia wersja plików i obrazów; obecna zostaje na liście, więc da się do niej wrócić
func (a *App) StackRestore(e StackEdit) error {
	if !reProj.MatchString(e.Proj) || !reStackVer.MatchString(e.Ver) {
		return errors.New("nieprawidłowa wersja")
	}
	e.Text, e.Env, e.HasEnv, e.Rm, e.Sum, e.EnvSum = "", "", false, nil, "", ""
	return a.stackJob(e, "Przywracanie stacka "+e.Proj, true)
}

func (a *App) stackJob(e StackEdit, title string, back bool) error {
	if _, _, _, err := a.termTarget(e.Target); err != nil {
		return err
	}
	key, kind, id, name := a.stackItem(e.Target)
	j, err := a.startJob("stack", title)
	if err != nil {
		return err
	}
	q := &QItem{Key: key, Kind: kind, ID: id, Name: name, State: "run", Note: e.Proj, Steps: []Step{}, Log: []string{}, Count: -1, Started: time.Now().Unix()}
	a.mu.Lock()
	j.Queue = append(j.Queue, q)
	a.mu.Unlock()
	a.changed()
	log.Printf("docker stack %s on %s: %s", e.Proj, e.Target, map[bool]string{true: "restore", false: "apply"}[back])
	go a.doStack(j, q, e, back)
	return nil
}

func (a *App) doStack(j *Job, q *QItem, e StackEdit, back bool) {
	step, logl, finish := a.stepJob(j, q)
	msg := ""
	run := func(ctx context.Context, limit time.Duration, script []byte) error {
		c, cancel := context.WithTimeout(ctx, limit)
		defer cancel()
		msg = ""
		ok := false
		var bad []string
		_, err := a.stackRun(c, e.Target, script, func(l string) {
			l = strings.TrimRight(l, "\r")
			switch {
			case l == "@ok":
				ok = true
			case strings.HasPrefix(l, "@e "):
				msg = l[3:]
				logl("błąd: " + msg)
			case strings.HasPrefix(l, "@fail"):
				bad = strings.Fields(l[5:])
				a.mu.Lock()
				q.Failed = true
				q.Broken = nil
				q.Bad = bad
				a.mu.Unlock()
			case strings.HasPrefix(l, "@x "):
				msg = strings.TrimSpace(msg + " " + l[3:])
			case l == "@bad", l == "":
			default:
				logl(l)
			}
		})
		switch {
		case err != nil:
			return err
		case msg != "":
			return errors.New(msg)
		case !ok:
			return errors.New("połączenie zostało przerwane – sprawdź stan stacka")
		}
		return nil
	}
	fail := func(note string, err error) { finish(false, note, e.Proj+": "+err.Error()) }
	if !back {
		step("Sprawdzenie plików")
		if err := run(a.ctx, 45*time.Minute, stackScript("pull", e.Proj, &e, stackTmp, stackPullSh)); err != nil {
			fail("bez zmian", err)
			return
		}
	}
	if id, ok := strings.CutPrefix(e.Target, "ct:"); ok && e.Safe {
		if err := a.stackSafe(j, id, step, logl); err != nil {
			fail("bez zmian", err)
			return
		}
	}
	var script []byte
	if back {
		script = stackScript("restore", e.Proj, &e, stackKeep, stackRestoreSh, stackUp)
	} else {
		script = stackScript("apply", e.Proj, &e, stackTmp, stackKeep, stackApplySh, stackUp)
	}
	if err := run(a.ctx, 45*time.Minute, script); err != nil {
		a.mu.Lock()
		changed := q.Failed
		a.mu.Unlock()
		if changed {
			fail("nie działa", err)
		} else {
			fail("bez zmian", err)
		}
		return
	}
	finish(true, "działa", e.Proj+map[bool]string{true: ": przywrócona poprzednia wersja, usługi działają ✓", false: ": zmiana zastosowana, usługi działają ✓"}[back])
}

func (a *App) stackSafe(j *Job, id string, step, logl func(string)) error {
	cfg := a.Config()
	ctx, cancel := context.WithTimeout(a.ctx, 24*time.Hour)
	defer cancel()
	do := func(cmd string) error {
		code, err := a.run.Run(ctx, cfg.Pve, cmd+" </dev/null 2>&1", nil, logl)
		if err == nil && code != 0 {
			err = errors.New("kod " + strconv.Itoa(code))
		}
		return err
	}
	if a.stackSnap(ctx, "ct:"+id) == "yes" {
		step("Migawka")
		if err := do("pct snapshot " + id + " baldur" + time.Now().Format("200601021504") + " --description 'Baldur: przed aktualizacją'"); err != nil {
			return errors.New("migawka się nie udała; nic nie zostało zmienione")
		}
		return nil
	}
	if cfg.BackupSto == "" {
		return errors.New("magazyn kopii nie jest ustawiony; nic nie zostało zmienione")
	}
	step("Kopia zapasowa")
	if err := do("vzdump " + id + " --storage " + quote(cfg.BackupSto) + " --mode snapshot --notes-template " + quote(bkNote+", przed zmianą stacka")); err != nil {
		return errors.New("kopia się nie udała; nic nie zostało zmienione")
	}
	return nil
}

// StackCtl – start, stop, restart i usunięcie wszystkich kontenerów stacka; usuwa tylko zatrzymany, bez plików i wolumenów
func (a *App) StackCtl(target, proj, act string) (*Apps, error) {
	if !reProj.MatchString(proj) || act != "start" && act != "stop" && act != "restart" && act != "rm" {
		return nil, errors.New("nieznane działanie")
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(a.ctx), 4*time.Minute)
	defer cancel()
	msg, ok := "", false
	if _, err := a.stackRun(ctx, target, []byte("# stack:ctl\nPATH="+dockPath+"/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin; P="+quote(proj)+"; A="+act+`
ids=$(docker ps -aq --filter "label=com.docker.compose.project=$P" 2>/dev/null); [ -n "$ids" ] || { echo "@e nie ma już takiego stacka"; exit 0; }
if [ "$A" = rm ]; then
	[ -z "$(docker ps -q --filter "label=com.docker.compose.project=$P")" ] || { echo "@e stack działa – najpierw go zatrzymaj"; exit 0; }
	if docker compose version >/dev/null 2>&1; then o=$(timeout 200 docker compose -p "$P" down 2>&1); else o=$(timeout 200 docker rm $ids 2>&1); fi || { echo "@e Docker odmówił: $(printf '%s' "$o" | tail -1)"; exit 0; }
	[ -z "$(docker ps -aq --filter "label=com.docker.compose.project=$P")" ] && echo "@ok" || echo "@e nie wszystkie kontenery dało się usunąć"
	exit 0
fi
if docker compose version >/dev/null 2>&1; then o=$(timeout 200 docker compose -p "$P" "$A" 2>&1); else o=$(timeout 200 docker "$A" $ids 2>&1); fi || { echo "@e Docker odmówił: $(printf '%s' "$o" | tail -1)"; exit 0; }
echo "@ok"
`), func(l string) {
		if v, x := strings.CutPrefix(l, "@e "); x {
			msg = v
		}
		ok = ok || l == "@ok"
	}); err != nil {
		return nil, err
	}
	if msg != "" || !ok {
		if msg == "" {
			msg = "maszyna nie odpowiedziała"
		}
		log.Printf("docker stack %s %s on %s: %s", act, proj, target, msg)
		return nil, errors.New(msg)
	}
	log.Printf("docker stack %s %s on %s: ok", act, proj, target)
	return a.Apps(target)
}

// DockTail – ostatnie linie logu kontenera, do ekranu z nieudaną zmianą; idą tylko do przeglądarki
func (a *App) DockTail(target, name string) ([]string, error) {
	if !reDockName.MatchString(name) {
		return nil, errors.New("nieprawidłowa nazwa kontenera")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	defer cancel()
	out := []string{}
	_, err := a.stackRun(ctx, target, []byte("# stack:tail\nPATH="+dockPath+"/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin\ntimeout 15 docker logs --tail 40 "+quote(name)+" 2>&1 | cut -c1-600\n"), func(l string) {
		if len(out) < 60 {
			out = append(out, reAnsi.ReplaceAllString(strings.TrimRight(l, "\r"), ""))
		}
	})
	return out, err
}

// stackWhy – to samo rozstrzygnięcie co w skrypcie, na potrzeby listy
func stackWhy(files, env string, have map[string]bool) string {
	switch {
	case files == "":
		return "missing"
	case strings.Contains(files, ",") || strings.Contains(env, ","):
		return "many"
	case !have[files] && strings.HasPrefix(files, "/data/compose/"):
		return "portainer"
	case !have[files]:
		return "missing"
	}
	return ""
}
