package core

// Historia temperatury dysków: czujniki jądra (hwmon) czytane co 5 minut. Dyski talerzowe i takie, których jądro nie
// pokazuje, czyta co pół godziny smartctl – tym samym poleceniem co stan dysków, bez budzenia uśpionych.
// Dwie doby co 5 minut, starsze jako średnia z pół godziny, razem 35 dni; plik temperatury.json.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/blaoyne/baldur/internal/config"
)

const (
	dtFine  = 48 * 3600
	dtKeep  = 35 * 86400
	dtRough = 1800
	dtSave  = 6 // co ile obiegów zapis na dysk
	dtGap   = 4500
)

const diskTempCmd = `PATH="$PATH:/usr/sbin:/sbin"
v=$(systemd-detect-virt 2>/dev/null); case "${v:-none}" in none) ;; *) echo "@end"; exit 0 ;; esac
for d in $(lsblk -dnro NAME,TYPE 2>/dev/null | awk '$2 == "disk" && $1 ~ /^(sd[a-z]+|nvme[0-9]+n[0-9]+)$/ { print $1 }'); do
	b=/sys/block/$d
	s=$(cat $b/size 2>/dev/null); [ "${s:-0}" != 0 ] || continue
	case $(readlink -f $b) in */usb[0-9]*) continue ;; esac
	k=$(cat $b/device/serial $b/device/wwid 2>/dev/null | head -1 | tr -cd 'A-Za-z0-9._-')
	t=
	if [ "$(cat $b/queue/rotational 2>/dev/null)" != 1 ]; then
		for f in $b/device/hwmon*/temp1_input $b/device/hwmon/hwmon*/temp1_input /sys/class/nvme/${d%n[0-9]*}/hwmon*/temp1_input; do
			[ -r "$f" ] && t=$(cat "$f" 2>/dev/null) && [ -n "$t" ] && t=$((t / 1000)) && break
		done
	fi
	if [ -z "$t" ] && [ "$SLOW" = 1 ] && c=$(command -v smartctl); then
		if [ "$(id -u)" = 0 ]; then j=$(timeout 20 "$c" -j -a -n standby "/dev/$d" 2>/dev/null); else j=$(timeout 20 sudo -n /usr/sbin/smartctl -j -a -n standby "/dev/$d" 2>/dev/null); fi
		t=$(printf '%s' "$j" | tr -d ' \n' | sed -n 's/.*"temperature":{"current":\([0-9]*\).*/\1/p')
	fi
	echo "@t $d ${k:-$d} ${t:--}"
done
echo "@end"`

type dtBox struct {
	Dev    map[string]map[string]string `json:"dev"` // maszyna → sdX → numer dysku: po restarcie dyski potrafią zamienić się nazwami
	Pts    map[string][][2]int64        `json:"pts"` // maszyna|numer → czas, °C
	loaded bool
	rounds int
}

func dtFile() string { return filepath.Join(config.Dir(), "temperatury.json") }

func (b *dtBox) load() {
	if b.loaded {
		return
	}
	b.loaded = true
	if raw, err := os.ReadFile(dtFile()); err == nil {
		_ = json.Unmarshal(raw, b)
	}
	if b.Dev == nil {
		b.Dev = map[string]map[string]string{}
	}
	if b.Pts == nil {
		b.Pts = map[string][][2]int64{}
	}
}

func (b *dtBox) save() {
	if !b.loaded || b.rounds == 0 {
		return
	}
	now := time.Now().Unix()
	for k, p := range b.Pts {
		if p = dtThin(p, now); len(p) == 0 {
			delete(b.Pts, k)
		} else {
			b.Pts[k] = p
		}
	}
	if raw, err := json.Marshal(b); err == nil {
		tmp := dtFile() + ".tmp"
		if os.WriteFile(tmp, raw, 0o600) == nil && os.Rename(tmp, dtFile()) == nil {
			b.rounds = 0
		}
	}
}

// dtThin – wyrzuca za stare, a starsze niż dwie doby uśrednia po pół godziny
func dtThin(p [][2]int64, now int64) [][2]int64 {
	out := make([][2]int64, 0, len(p))
	for i := 0; i < len(p); {
		t := p[i][0]
		if t < now-dtKeep {
			i++
			continue
		}
		slot := t / dtRough
		if (slot+1)*dtRough > now-dtFine {
			return append(out, p[i:]...)
		}
		var sum, n int64
		for ; i < len(p) && p[i][0]/dtRough == slot; i++ {
			sum, n = sum+p[i][1], n+1
		}
		out = append(out, [2]int64{slot*dtRough + dtRough/2, (sum + n/2) / n})
	}
	return out
}

// take – wynik polecenia z jednej maszyny; niepełny (zerwane połączenie) się nie liczy
func (b *dtBox) take(host string, lines []string, at int64) {
	b.load()
	if len(lines) == 0 || strings.TrimSpace(lines[len(lines)-1]) != "@end" {
		return
	}
	dev := map[string]string{}
	for _, l := range lines {
		f := strings.Fields(l)
		if len(f) != 4 || f[0] != "@t" {
			continue
		}
		dev[f[1]] = f[2]
		v, err := strconv.ParseInt(f[3], 10, 64)
		if err != nil || v <= 0 || v > 120 { // brak odczytu albo czujnik podaje bzdury
			continue
		}
		k := host + "|" + f[2]
		if p := b.Pts[k]; len(p) == 0 || p[len(p)-1][0] < at {
			b.Pts[k] = append(p, [2]int64{at, v})
		}
	}
	b.Dev[host] = dev
}

// DiskTempSample – jeden obieg po wszystkich maszynach; slow – także dyski czytane przez smartctl
func (a *App) DiskTempSample(slow bool) {
	cmd := "SLOW=0\n" + diskTempCmd
	if slow {
		cmd = "SLOW=1\n" + diskTempCmd
	}
	for _, t := range a.Config().Targets() {
		ctx, cancel := context.WithTimeout(a.ctx, 60*time.Second)
		var out []string
		_, err := a.run.Run(ctx, t, "sh -c "+quote(cmd), nil, func(l string) {
			if len(out) < 200 && strings.HasPrefix(l, "@") {
				out = append(out, l)
			}
		})
		cancel()
		if err != nil {
			continue
		}
		a.mu.Lock()
		a.dtemp.take(t, out, time.Now().Unix())
		a.mu.Unlock()
	}
	a.mu.Lock()
	if a.dtemp.rounds++; a.dtemp.rounds >= dtSave {
		a.dtemp.save()
	}
	a.mu.Unlock()
}

// DiskTempSeed – gotowa historia (tryb pokazowy)
func (a *App) DiskTempSeed(dev map[string]map[string]string, pts map[string][][2]int64) {
	a.mu.Lock()
	a.dtemp = dtBox{Dev: dev, Pts: pts, loaded: true}
	a.mu.Unlock()
}

// DiskTemp – temperatura jednego dysku w wybranym okresie
type DiskTemp struct {
	Vals [][2]*int64 `json:"vals"` // czas, °C; puste = przerwa na wykresie
	Min  int64       `json:"min"`
	Max  int64       `json:"max"`
}

// DiskTemps – historia dysków jednej maszyny, kluczem jest oznaczenie (sda, nvme0n1); numery seryjne stąd nie wychodzą
func (a *App) DiskTemps(target, rng string) (map[string]*DiskTemp, error) {
	span, ok := map[string]int64{"day": 86400, "week": 7 * 86400, "month": 30 * 86400}[rng]
	if !ok {
		return nil, errors.New("nieznany zakres")
	}
	if !strings.HasPrefix(target, "host:") {
		return nil, errors.New("dyski widać tylko na maszynach fizycznych")
	}
	spec, _, _, err := a.termTarget(target)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.dtemp.load()
	out, from := map[string]*DiskTemp{}, time.Now().Unix()-span
	for dev, k := range a.dtemp.Dev[spec] {
		p := a.dtemp.Pts[spec+"|"+k]
		p = p[sort.Search(len(p), func(i int) bool { return p[i][0] >= from }):]
		if len(p) == 0 {
			continue
		}
		r := &DiskTemp{Vals: make([][2]*int64, 0, len(p)), Min: p[0][1], Max: p[0][1]}
		for i := range p {
			t, v := p[i][0], p[i][1]
			if i > 0 && t-p[i-1][0] > dtGap {
				g := p[i-1][0] + 1
				r.Vals = append(r.Vals, [2]*int64{&g, nil})
			}
			r.Vals = append(r.Vals, [2]*int64{&t, &v})
			r.Min, r.Max = min(r.Min, v), max(r.Max, v)
		}
		out[dev] = r
	}
	return out, nil
}
