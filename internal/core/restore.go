package core

// Przywracanie kontenera LXC z kopii: obok (nowy numer, wyłączony i odłączony od sieci) albo w miejsce obecnego.
// Wszystko przez SSH na hoście PVE jako root (pct, pvesm), więc bez dodatkowych uprawnień tokena API.
// Właściwe przywracanie to osobna jednostka systemd na hoście: zerwane połączenie albo restart Baldura go nie przerwie.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// RestoreInfo – co jest w kopii, a co w kontenerze teraz
type RestoreInfo struct {
	NextID   int              `json:"nextid"`
	Storages []map[string]any `json:"storages"`
	Name     string           `json:"name"`    // nazwa z kopii
	Disk     string           `json:"disk"`    // rozmiar dysku z kopii
	Storage  string           `json:"storage"` // magazyn, na którym leży (leżał) dysk
	Binds    []string         `json:"binds"`   // katalogi z hosta – nie ma ich w kopii
	Skipped  []string         `json:"skipped"` // dyski, których danych nie ma w kopii
	Exists   bool             `json:"exists"`  // kontener o tym numerze dalej jest
	Running  bool             `json:"running"`
	CurName  string           `json:"curName"`
	Snaps    int              `json:"snaps"`
	Deny     string           `json:"deny,omitempty"` // dlaczego nie da się przywrócić w to samo miejsce
	cur, bk  map[string]string
}

const restoreInfoSh = `id=$1; v=$2; f=/etc/pve/lxc/$id.conf
[ -n "$BALDUR_PVE_ETC" ] && f=$BALDUR_PVE_ETC/lxc/$id.conf
if [ -f "$f" ]; then
	echo "@have $(grep -c '^\[' "$f")"
	sed -n '/^\[/q; s/^/@c /p' "$f"
	pct status "$id" 2>/dev/null | sed 's/^status: /@st /'
fi
if o=$(pvesm extractconfig "$v" 2>&1); then printf '%s\n' "$o" | sed -n '/^\[/q; s/^/@b /p'; else printf '%s\n' "$o" | tail -n 1 | sed 's/^/@err /'; fi
printf '@next %s\n' "$(pvesh get /cluster/nextid --output-format json 2>/dev/null | tr -d '\n')"
printf '@sto %s\n' "$(pvesh get "/nodes/$(hostname)/storage" --content rootdir --enabled 1 --output-format json 2>/dev/null | tr -d '\n')"
echo "@end"
`

var reMpKey = regexp.MustCompile(`^mp\d+$`)

// mpVol – pierwsza część wpisu mpN / rootfs; bind = ścieżka na hoście (katalog albo urządzenie), a nie dysk w magazynie
func mpVol(v string) (vol string, bind bool) {
	vol, _, _ = strings.Cut(v, ",")
	vol = strings.TrimPrefix(vol, "volume=")
	return vol, strings.HasPrefix(vol, "/")
}

func mpOpt(v, key string) string {
	for _, p := range strings.Split(v, ",") {
		if k, x, ok := strings.Cut(p, "="); ok && k == key {
			return x
		}
	}
	return ""
}

func bkBelongs(id int, volid string) bool {
	return id >= 100 && reBkVolid.MatchString(volid) && !strings.Contains(volid, "..") &&
		(strings.Contains(volid, fmt.Sprintf("backup/ct/%d/", id)) || strings.Contains(volid, fmt.Sprintf("vzdump-lxc-%d-", id)))
}

func parseRestoreInfo(id int, lines []string) (*RestoreInfo, error) {
	r := &RestoreInfo{Storages: []map[string]any{}, Binds: []string{}, Skipped: []string{}, cur: map[string]string{}, bk: map[string]string{}}
	end := false
	kv := func(m map[string]string, l string) {
		if k, v, ok := strings.Cut(l, ": "); ok && !strings.HasPrefix(l, "#") {
			m[k] = strings.TrimSpace(v)
		}
	}
	for _, l := range lines {
		k, v, _ := strings.Cut(strings.TrimRight(l, "\r"), " ")
		switch k {
		case "@have":
			r.Exists = true
			r.Snaps, _ = strconv.Atoi(strings.TrimSpace(v))
		case "@c":
			kv(r.cur, v)
		case "@b":
			kv(r.bk, v)
		case "@st":
			r.Running = strings.TrimSpace(v) == "running"
		case "@err":
			return nil, errors.New("nie da się odczytać tej kopii: " + v)
		case "@next":
			r.NextID, _ = strconv.Atoi(strings.Trim(strings.TrimSpace(v), `"`))
		case "@sto":
			_ = json.Unmarshal([]byte(v), &r.Storages)
		case "@end":
			end = true
		}
	}
	if !end || len(r.bk) == 0 {
		return nil, errors.New("nie da się odczytać tej kopii")
	}
	r.Name, r.CurName, r.Disk = r.bk["hostname"], r.cur["hostname"], mpOpt(r.bk["rootfs"], "size")
	root := r.cur["rootfs"]
	if root == "" {
		root = r.bk["rootfs"]
	}
	if v, _ := mpVol(root); v != "" {
		r.Storage, _, _ = strings.Cut(v, ":")
	}
	var keys []string
	for k := range r.bk {
		if reMpKey.MatchString(k) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		vol, bind := mpVol(r.bk[k])
		at := mpOpt(r.bk[k], "mp")
		if bind {
			r.Binds = append(r.Binds, vol+" → "+at)
		} else if mpOpt(r.bk[k], "backup") != "1" {
			r.Skipped = append(r.Skipped, at)
		}
	}
	// w miejsce obecnego: Proxmox kasuje wszystkie dyski kontenera, także te, których nie ma w kopii
	var lose []string
	for k, v := range r.cur {
		if !reMpKey.MatchString(k) {
			continue
		}
		vol, bind := mpVol(v)
		old, ok := r.bk[k]
		ov, _ := mpVol(old)
		if !bind && (!ok || mpOpt(old, "backup") != "1" || ov != vol) {
			lose = append(lose, mpOpt(v, "mp"))
		}
	}
	sort.Strings(lose)
	switch {
	case !r.Exists:
		r.Deny = "tego kontenera już nie ma – przywróć jako nowy"
	case len(lose) > 0:
		r.Deny = "kontener ma dysk, którego nie ma w kopii (" + strings.Join(lose, ", ") + ") – przywrócenie w to miejsce by go skasowało"
	case r.cur["template"] == "1":
		r.Deny = "to szablon"
	case r.cur["protection"] == "1":
		r.Deny = "kontener jest chroniony przed usunięciem (Proxmox → Opcje → Ochrona)"
	case r.cur["lock"] != "":
		r.Deny = "kontener jest zablokowany przez inne zadanie Proxmoxa"
	case r.CurName != "" && strings.EqualFold(r.CurName, selfHost()):
		r.Deny = "w tym kontenerze działa Baldur – przywrócić go można tylko w Proxmoxie"
	}
	return r, nil
}

func (a *App) runScript(ctx context.Context, spec, script string, args []string, onLine func(string)) (int, error) {
	cmd := "sh -s --"
	for _, x := range args {
		cmd += " " + shq(x)
	}
	return a.run.Run(ctx, spec, cmd, []byte(script), onLine)
}

// RestoreInfo – dane do okna „Przywróć kopię”; sam odczyt
func (a *App) RestoreInfo(id int, volid string) (*RestoreInfo, error) {
	pve := a.Config().Pve
	if pve == "" {
		return nil, errors.New("brak hosta Proxmox VE w ustawieniach")
	}
	if !bkBelongs(id, volid) {
		return nil, errors.New("nieprawidłowa kopia")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 90*time.Second)
	defer cancel()
	var out []string
	if _, err := a.runScript(ctx, pve, restoreInfoSh, []string{strconv.Itoa(id), volid}, func(l string) { out = append(out, l) }); err != nil {
		return nil, err
	}
	return parseRestoreInfo(id, out)
}

// RestoreReq – wybór z okna
type RestoreReq struct {
	ID      int    `json:"id"`
	Volid   string `json:"volid"`
	Replace bool   `json:"replace"`
	NewID   int    `json:"newId"`
	Name    string `json:"name"`
	Storage string `json:"storage"`
	Backup  bool   `json:"backup"`  // przed nadpisaniem kopia obecnego stanu
	Confirm string `json:"confirm"` // nazwa kontenera przepisana przez użytkownika
}

// restoreRun – właściwe przywracanie, wewnątrz jednostki na hoście. Wynik zostaje w pliku rc.
const restoreHead = `d=${BALDUR_RUN:-/run}/baldur-przywroc-@ID@
exec >>"$d/log" 2>&1 </dev/null
trap 'r=$?; echo $r > "$d/rc.tmp"; mv "$d/rc.tmp" "$d/rc"' EXIT
set -e
export LC_ALL=C PATH=$PATH:/usr/sbin:/usr/bin:/sbin:/bin
`

// numer, który w międzyczasie ktoś zajął, odmówi sam pct restore (bez --force)
const restoreNew = `echo "@@ Przywracanie do CT @ID@"
pct restore @ID@ @VOL@ --storage @STO@@UNIQ@ --hostname @NAME@ --onboot 0
echo "@@ Odłączenie od sieci i od katalogów hosta"
pct config @ID@ | sed -n 's/^\(net[0-9]*\): /\1 /p' | while read -r k v; do
	case ",$v," in *,link_down=1,*) ;; *) pct set @ID@ "--$k" "$v,link_down=1"; echo "$k: odłączona" ;; esac
done
pct config @ID@ | sed -n 's/^\(mp[0-9]*\): \(volume=\)\{0,1\}\(\/[^,]*\).*/\1 \3/p' | while read -r k v; do
	pct set @ID@ --delete "$k"; echo "$k: bez katalogu $v"
done
f=${BALDUR_PVE_ETC:-/etc/pve}/lxc/@ID@.conf
if grep -q '^lxc\.mount\.entry' "$f" 2>/dev/null; then grep -v '^lxc\.mount\.entry' "$f" > "$d/conf"; cat "$d/conf" > "$f"; fi
`

const restoreOver = `if pct status @ID@ | grep -q running; then
	echo "@@ Zatrzymanie CT @ID@"
	pct shutdown @ID@ --timeout 60 --forceStop 1
fi
echo "@@ Przywracanie CT @ID@"
pct restore @ID@ @VOL@ --force 1 --storage @STO@
if [ "@RUN@" = 1 ]; then
	echo "@@ Uruchomienie"
	pct start @ID@
fi
`

// on – czy przywracanie trwa: najpierw proces (argument „…/run.sh”), dopiero potem systemd, który bywa chwilowo niemy
const restoreOn = `on() { printf '%s\n' "$d/run.sh" | grep -qszxF -f - /proc/[0-9]*/cmdline || timeout 5 systemctl is-active -q "$u"; }
`

// start jednostki (skrypt na wejściu) i czytanie jej wyjścia od podanej linii
const restoreStart = `u=baldur-przywroc-$1; d=${BALDUR_RUN:-/run}/$u
` + restoreOn + `if on; then echo "na hoście trwa już przywracanie CT $1"; exit 90; fi
rm -rf "$d"; mkdir -m 700 "$d" && cat > "$d/run.sh" && : > "$d/log" && systemd-run --quiet --collect --unit="$u" --description="Baldur: przywracanie CT $1" sh "$d/run.sh" || exit 91
`
const restoreFollow = `u=baldur-przywroc-$1; d=${BALDUR_RUN:-/run}/$u; n=$2; miss=0
` + restoreOn + `[ -d "$d" ] || exit 92
while :; do
	e=; [ -f "$d/rc" ] && e=1
	if [ -z "$e" ]; then
		if on; then miss=0; else miss=$((miss + 1)); fi
		if [ "$miss" -ge 5 ] && [ ! -f "$d/rc" ]; then echo "przywracanie przerwane na hoście"; exit 93; fi
	fi
	t=$(wc -l < "$d/log")
	if [ "$t" -gt "$n" ]; then sed -n "$((n + 1)),${t}p" "$d/log"; n=$t; fi
	[ -z "$e" ] || break
	sleep 1
done
r=$(cat "$d/rc"); rm -rf "$d"; exit "$r"
`

func restoreScript(p RestoreReq, target int, storage string, running bool) string {
	body, uniq := restoreNew, " --unique 1"
	if p.NewID == p.ID { // usunięty kontener wraca pod swój numer: z dawnym adresem MAC
		uniq = ""
	}
	if p.Replace {
		body = restoreOver
	}
	return strings.NewReplacer("@ID@", strconv.Itoa(target), "@VOL@", quote(p.Volid), "@STO@", quote(storage), "@NAME@", quote(p.Name), "@RUN@", b01(running), "@UNIQ@", uniq).Replace(restoreHead + body)
}

var restoreRetry = 5 * time.Second // przerwa przed ponownym połączeniem (testy skracają)

// Restore – zadanie „Przywracanie”; sprawdza wszystko jeszcze raz, bo okno mogło długo stać otwarte
func (a *App) Restore(p RestoreReq) error {
	p.Name = strings.ToLower(strings.TrimSpace(p.Name))
	info, err := a.RestoreInfo(p.ID, p.Volid)
	if err != nil {
		return err
	}
	target, name, storage := p.NewID, p.Name, p.Storage
	if p.Replace {
		if info.Deny != "" {
			return errors.New(info.Deny)
		}
		if info.CurName != "" && !strings.EqualFold(strings.TrimSpace(p.Confirm), info.CurName) {
			return errors.New("wpisz nazwę kontenera, żeby potwierdzić")
		}
		target, name, storage = p.ID, info.CurName, info.Storage
	} else {
		switch {
		case p.NewID < 100 || p.NewID > 999999999 || p.NewID == p.ID && info.Exists:
			return errors.New("numer kontenera: 100–999999999, inny niż teraz")
		case !reHost.MatchString(p.Name):
			return errors.New("nazwa: małe litery, cyfry i myślniki (np. nowy-ct)")
		}
	}
	if !slices.ContainsFunc(info.Storages, func(s map[string]any) bool { return str(s["storage"]) == storage }) {
		return errors.New("wybierz magazyn")
	}
	if name == "" {
		name = "CT " + strconv.Itoa(target)
	}
	pve := a.Config().Pve
	j, err := a.startJob("restore", "Przywracanie: "+name)
	if err != nil {
		return err
	}
	id := strconv.Itoa(target)
	a.mu.Lock()
	q := &QItem{Key: MachineKey("CT", pve, id), Kind: "CT", ID: id, Name: name, State: "run", Steps: []Step{}, Log: []string{}, Count: -1, Started: time.Now().Unix()}
	j.Queue = append(j.Queue, q)
	a.mu.Unlock()
	a.changed()
	go a.doRestore(j, q, p, target, storage, info.Running, pve)
	return nil
}

// stepJob – kroki, przebieg i koniec zadania dla jednej maszyny
func (a *App) stepJob(j *Job, q *QItem) (step, logl func(string), finish func(ok bool, note, msg string)) {
	close1 := func(st string) {
		if n := len(q.Steps); n > 0 && q.Steps[n-1].State == "run" {
			q.Steps[n-1].State = st
		}
	}
	step = func(t string) {
		a.mu.Lock()
		close1("ok")
		q.Steps = append(q.Steps, Step{Text: t, State: "run"})
		a.mu.Unlock()
		a.jobLine(j, t)
		a.log.Line("@@ " + t)
	}
	var pull pullLog
	logl = func(l string) {
		l = strings.TrimRight(l, "\r")
		if t, ok := strings.CutPrefix(l, "@@ "); ok {
			step(t)
			return
		}
		if s := pull.line(l); s == "" && l != "" {
			return
		} else {
			l = s
		}
		if !isProgress(l) {
			a.log.Line(l)
		}
		a.mu.Lock()
		q.Log = appendLine(q.Log, time.Now().Format("15:04:05")+"  "+l, isProgress(l), logLines)
		a.mu.Unlock()
		a.changed()
	}
	finish = func(ok bool, note, msg string) {
		a.mu.Lock()
		close1(map[bool]string{true: "ok", false: "err"}[ok])
		q.State, q.Note, q.Finished = map[bool]string{true: "ok", false: "err"}[ok], note, time.Now().Unix()
		if a.mon != nil {
			a.mon.last = time.Time{}
		}
		a.mu.Unlock()
		a.endJob(j, ok, msg)
		go a.Refresh()
	}
	return
}

func (a *App) doRestore(j *Job, q *QItem, p RestoreReq, target int, storage string, running bool, pve string) {
	id := strconv.Itoa(target)
	step, logl, finish := a.stepJob(j, q)
	ctx, cancel := context.WithTimeout(a.ctx, 24*time.Hour)
	defer cancel()

	if p.Replace && p.Backup {
		step("Kopia obecnego stanu")
		sto := p.Volid[:strings.Index(p.Volid, ":")]
		code, err := a.run.Run(ctx, pve, "vzdump "+id+" --storage "+shq(sto)+" --mode snapshot --remove 0 --notes-template "+quote(bkNote+", przed przywróceniem")+" </dev/null 2>&1", nil, logl)
		if err != nil || code != 0 {
			if err != nil {
				logl("błąd: " + err.Error())
			}
			finish(false, "bez zmian", "nie udała się kopia obecnego stanu – kontenera nie ruszono")
			return
		}
	}
	code, err := a.run.Run(ctx, pve, "sh -c "+quote(restoreStart)+" sh "+id, []byte(restoreScript(p, target, storage, running)), logl)
	if err != nil || code != 0 {
		if err != nil {
			logl("błąd: " + err.Error())
		}
		finish(false, "bez zmian", "nie udało się zacząć przywracania – nic nie zmieniono")
		return
	}
	seen, tries := 0, 0
	for {
		code, err = a.runScript(ctx, pve, restoreFollow, []string{id, strconv.Itoa(seen)}, func(l string) { seen++; tries = 0; logl(l) })
		if err == nil || ctx.Err() != nil {
			break
		}
		if tries++; tries > 60 {
			break
		}
		if tries == 1 {
			logl("przerwane połączenie z hostem – przywracanie trwa tam dalej, łączę ponownie…")
		}
		select {
		case <-ctx.Done():
		case <-time.After(restoreRetry):
		}
	}
	switch {
	case err != nil:
		finish(false, "nie wiadomo", "brak połączenia z hostem – przywracanie mogło się tam dokończyć, sprawdź kontener")
	case code != 0 && p.Replace && p.Backup:
		finish(false, "nieudane", "przywracanie nieudane – kopia sprzed chwili jest na liście kopii")
	case code != 0 && p.Replace:
		finish(false, "nieudane", "przywracanie nieudane – kontener może być niekompletny")
	case code != 0:
		finish(false, "nieudane", "przywracanie nieudane – szczegóły w logu")
	case p.Replace && running:
		finish(true, "działa", "przywrócony i uruchomiony ✓")
	case p.Replace:
		finish(true, "wyłączony", "przywrócony, wyłączony jak przedtem ✓")
	default:
		finish(true, "wyłączony", "gotowy: CT "+id+", wyłączony i odłączony od sieci ✓")
	}
}

const netLinkSh = `id=$1; n=net$2; e=${BALDUR_PVE_ETC:-/etc/pve}/lxc
c=$(pct config "$id" | sed -n "s/^$n: //p")
[ -n "$c" ] || { echo "@err nie ma takiej karty"; exit 1; }
ip=$(printf '%s' ",$c" | sed -n 's/.*,ip=\([0-9.]*\).*/\1/p')
if [ -n "$ip" ]; then for f in "$e"/*.conf; do
	o=${f##*/}; o=${o%.conf}; [ "$o" != "$id" ] || continue
	x=$(sed '/^\[/q' "$f" | grep '^net' | grep -v 'link_down=1' | grep -cF "ip=$ip/")
	if [ "$x" != 0 ] && pct status "$o" 2>/dev/null | grep -q running; then echo "@err adres $ip ma już działający CT $o – najpierw zmień adres w Opcjach albo wyłącz tamten"; exit 1; fi
done; fi
pct set "$id" "--$n" "$(printf '%s' "$c" | sed 's/,link_down=1//; s/^link_down=1,//')" 2>&1 || exit 1
`

// NetLink – podłącza odłączoną kartę kontenera; nie pozwala na ten sam adres w dwóch działających
func (a *App) NetLink(id int, n int64) error {
	pve := a.Config().Pve
	if pve == "" || id < 100 || n < 0 || n > 99 {
		return errors.New("nieprawidłowa maszyna")
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(a.ctx), 60*time.Second)
	defer cancel()
	last := ""
	code, err := a.runScript(ctx, pve, netLinkSh, []string{strconv.Itoa(id), strconv.FormatInt(n, 10)}, func(l string) {
		if strings.TrimSpace(l) != "" {
			last = strings.TrimPrefix(l, "@err ")
		}
	})
	if err == nil && code != 0 {
		err = errors.New(last)
		if last == "" {
			err = errors.New("nie udało się podłączyć karty")
		}
	}
	return err
}
