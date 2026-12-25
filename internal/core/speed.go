package core

// Test przepustowości maszyna ↔ Internet (speed.cloudflare.com, 4 strumienie): na samej maszynie przez SSH
// (kontenery przez pct exec). Prędkość z liczników karty sieciowej z trasą domyślną, próbki co 0,5 s,
// pierwsze 2,5 s (rozpędzanie TCP) nie wchodzą do wyniku.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/blaoyne/baldur/internal/config"
)

type SpeedResult struct {
	Target string    `json:"target"`
	At     int64     `json:"at"`
	Down   float64   `json:"down"` // bit/s
	Up     float64   `json:"up"`
	RTT    float64   `json:"rtt"` // ms
	DS     []float64 `json:"ds"`  // Mbit/s co 0,5 s
	US     []float64 `json:"us"`
	Dev    string    `json:"dev"`
	Src    string    `json:"src,omitempty"`   // skąd pobieranie, gdy nie z Cloudflare
	Probe  string    `json:"probe,omitempty"` // próby źródeł pobierania
	Ookla  bool      `json:"ookla,omitempty"` // zmierzone Ookla Speedtest CLI
	Server string    `json:"server,omitempty"`
	ISP    string    `json:"isp,omitempty"`
	URL    string    `json:"url,omitempty"`   // wynik na speedtest.net
	Prog   float64   `json:"prog,omitempty"`  // postęp bieżącej fazy 0–1 (Ookla)
	CurlD  string    `json:"curld,omitempty"` // co curl sam zgłosił: zapytania, MB, kody HTTP
	CurlU  string    `json:"curlu,omitempty"`
	Err    string    `json:"err,omitempty"`
}

type speedBox struct {
	loaded  bool
	hist    map[string][]*SpeedResult
	running string
	started int64
	live    *SpeedResult // wynik w trakcie pomiaru (podgląd na żywo)
	phase   string
	cancel  context.CancelFunc // przerwanie trwającego pomiaru
	stopped bool
}

const speedCmd = `# Ookla Speedtest CLI, jeśli jest na maszynie (ten sam pomiar co speedtest.net); inaczej curl
if command -v speedtest >/dev/null 2>&1 && speedtest --version 2>/dev/null | grep -qi ookla; then
	echo "@ookla"
	speedtest --accept-license --accept-gdpr -f jsonl -p yes 2>&1 | sed 's/^/@j /'
	echo "@end"
	exit 0
fi
command -v curl >/dev/null 2>&1 || { echo "@err brak curl na tej maszynie – zainstaluj: apt install curl"; exit 0; }
dev=$(ip route show default 2>/dev/null | awk '{for(i=1;i<NF;i++) if($i=="dev"){print $(i+1); exit}}')
[ -n "$dev" ] || { echo "@err brak trasy do Internetu"; exit 0; }
s=/sys/class/net/$dev/statistics
echo "@dev $dev"
u=https://speed.cloudflare.com
A='Mozilla/5.0 (X11; Linux x86_64) baldur'
c=$(curl -s -A "$A" -o /dev/null -w '%{http_code}' --max-time 8 "$u/__down?bytes=1000")
[ "$c" = 200 ] || { echo "@err speed.cloudflare.com odpowiedział: ${c:-brak połączenia} – maszyna nie ma dostępu do Internetu albo Cloudflare odrzuca"; exit 0; }
r=$(for i in 1 2 3; do curl -s -A "$A" -o /dev/null -w '%{time_connect}\n' --max-time 5 "$u/__down?bytes=0"; done | sort -n | head -1)
echo "@rtt $r"
T=$(mktemp -d); trap 'rm -rf "$T"' EXIT
meas() { t0=$(date +%s%N); i=0; while [ $i -le 22 ]; do n=$(date +%s%N); echo "@$2 $(( (n - t0) / 1000000 )) $(cat $s/$1_bytes)"; sleep 0.5; i=$((i + 1)); done; }
# pobieranie: zwykły serwer plików (Hetzner, plik 10 GB) – jedno długie zapytanie na strumień, bez limitów Cloudflare.
# Cloudflare tylko gdy Hetzner nie odpowiada.
# Hetzner wpuszcza 2 połączenia naraz z jednego adresu (reszta dostaje 429) – strumienie rozkładane po 2 na serwer
src=""
for h in https://fsn1-speed.hetzner.com/10GB.bin https://nbg1-speed.hetzner.com/10GB.bin https://hel1-speed.hetzner.com/10GB.bin; do
	q=$(curl -s -A "$A" -o /dev/null -r 0-4999999 -w '%{http_code} %{size_download}' --max-time 10 "$h")
	echo "@probe $h $q"
	[ "${q#* }" = 5000000 ] && src="$src $h"
done
if [ -z "$src" ]; then
	h="$u/__down?bytes=1000000000"
	q=$(curl -s -A "$A" -o /dev/null -r 0-4999999 -w '%{http_code} %{size_download}' --max-time 10 "$h")
	echo "@probe $h $q"
	[ "${q#* }" = 5000000 ] && src=" $h"
fi
[ -n "$src" ] || { echo "@err pobieranie: ani serwery Hetznera, ani Cloudflare nie oddały pliku próbnego 5 MB"; exit 0; }
echo "@src$src"
n=$(echo $src | wc -w)
pick() { echo $src | cut -d' ' -f$(( ($1 - 1) / 2 % n + 1 )); }
# każde zapytanie zapisuje kod HTTP i liczbę bajtów; po odmowie (429) chwila przerwy zamiast walenia od nowa
down() { e=$(( $(date +%s) + 11 )); while [ "$(date +%s)" -lt "$e" ]; do x=$(curl -s -A "$A" -o /dev/null -w '%{http_code} %{size_download}' --max-time $(( e - $(date +%s) + 1 )) "$2"); echo "$x" >>"$T/d.$1"; case "$x" in 2*) ;; *) sleep 2;; esac; done; }
up() { e=$(( $(date +%s) + 11 )); while [ "$(date +%s)" -lt "$e" ]; do head -c 25000000 /dev/zero | curl -s -A "$A" -o /dev/null -w '%{http_code} %{size_upload}\n' --max-time $(( e - $(date +%s) + 1 )) -X POST -H 'Content-Type: application/octet-stream' --data-binary @- "$u/__up" >>"$T/u.$1" || sleep 1; done; }
sum() { cat "$T"/$1.* 2>/dev/null | awk '{n++; b+=$2; c[$1]++} END {k=""; for (x in c) k=k x "×" c[x] ","; printf "%d %.0f %s\n", n, b, k}'; }
echo "@phase d"
for k in 1 2 3 4; do down $k "$(pick $k)" & done
meas rx d; wait
echo "@curl d $(sum d)"
echo "@phase u"
for k in 1 2 3 4; do up $k & done
meas tx u; wait
echo "@curl u $(sum u)"
echo "@end"`

func speedFile() string { return filepath.Join(config.Dir(), "speed.json") }

func (a *App) speedLoad() {
	if a.speed.loaded {
		return
	}
	a.speed.loaded = true
	a.speed.hist = map[string][]*SpeedResult{}
	if b, err := os.ReadFile(speedFile()); err == nil {
		_ = json.Unmarshal(b, &a.speed.hist)
		if a.speed.hist == nil {
			a.speed.hist = map[string][]*SpeedResult{}
		}
	}
}

func (a *App) speedState() map[string]any {
	return map[string]any{"running": a.speed.running, "started": a.speed.started}
}

// SpeedGet – ostatnie wyniki dla maszyny (najnowszy pierwszy)
func (a *App) SpeedGet(target string) (map[string]any, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.speedLoad()
	h := a.speed.hist[target]
	if h == nil {
		h = []*SpeedResult{}
	}
	res := map[string]any{"hist": h, "running": a.speed.running}
	if a.speed.running == target && a.speed.live != nil {
		res["live"], res["phase"] = a.speed.live, a.speed.phase
	}
	return res, nil
}

// SpeedRun – pomiar w tle (ok. 30 s); jeden naraz
func (a *App) SpeedRun(target string) error {
	if strings.HasPrefix(target, "vm:") {
		return errors.New("do środka VM Baldur nie wchodzi – tylko kontenery i hosty")
	}
	spec, _, _, err := a.termTarget(target)
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.speedLoad()
	if a.speed.running != "" {
		a.mu.Unlock()
		return errors.New("trwa już inny pomiar – poczekaj ok. pół minuty")
	}
	a.speed.running, a.speed.started, a.speed.live, a.speed.phase = target, time.Now().UnixMilli(), nil, "opóźnienie"

	a.mu.Unlock()
	a.changed()
	cmd := speedCmd
	if id, ok := strings.CutPrefix(target, "ct:"); ok {
		cmd = "pct exec " + id + " -- sh -c " + quote(speedCmd)
	}
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 150*time.Second)
		defer cancel()
		a.mu.Lock()
		a.speed.cancel, a.speed.stopped = cancel, false
		a.mu.Unlock()
		var lines []string
		var lastLive time.Time
		_, err := a.run.Run(ctx, spec, cmd, nil, func(l string) {
			lines = append(lines, l)
			// podgląd na żywo najwyżej 4 razy na sekundę – Ookla wypisuje setki linii, a każdy podgląd czyta wszystkie od nowa
			if isPh := strings.HasPrefix(l, "@phase ") || strings.Contains(l, `"type":"ping"`); !isPh && time.Since(lastLive) < 250*time.Millisecond {
				return
			}
			lastLive = time.Now()
			if strings.HasPrefix(l, "@d ") || strings.HasPrefix(l, "@u ") || strings.HasPrefix(l, "@phase ") || strings.HasPrefix(l, "@rtt ") || strings.HasPrefix(l, "@j ") {
				live := parseSpeed(lines)
				live.Err, live.At, live.Target = "", time.Now().Unix(), target
				a.mu.Lock()
				a.speed.live = live
				if strings.HasPrefix(l, "@phase ") {
					a.speed.phase = map[string]string{"d": "pobieranie", "u": "wysyłanie"}[strings.TrimPrefix(l, "@phase ")]
				}
				for t, ph := range map[string]string{`"type":"ping"`: "opóźnienie", `"type":"download"`: "pobieranie", `"type":"upload"`: "wysyłanie"} {
					if strings.HasPrefix(l, "@j ") && strings.Contains(l, t) {
						a.speed.phase = ph
					}
				}
				a.mu.Unlock()
			}
		})
		r := parseSpeed(lines)
		r.Target, r.At = target, time.Now().Unix()
		if err != nil && r.Err == "" {
			r.Err = err.Error()
		}
		a.mu.Lock()
		stopped := a.speed.stopped
		a.speed.running, a.speed.live, a.speed.phase, a.speed.cancel, a.speed.stopped = "", nil, "", nil, false
		if stopped { // zatrzymany ręcznie – niepełny wynik nie idzie do historii
			a.mu.Unlock()
			a.changed()
			return
		}
		h := append([]*SpeedResult{r}, a.speed.hist[target]...)
		if len(h) > 13 {
			h = h[:13]
		}
		a.speed.hist[target] = h
		if b, err := json.Marshal(a.speed.hist); err == nil {
			tmp := speedFile() + ".tmp"
			if os.WriteFile(tmp, b, 0o600) == nil {
				_ = os.Rename(tmp, speedFile())
			}
		}
		a.mu.Unlock()
		a.changed()
	}()
	return nil
}

// SpeedStop – przerywa trwający pomiar (wynik przepada)
func (a *App) SpeedStop() error {
	a.mu.Lock()
	c := a.speed.cancel
	if a.speed.running != "" && c != nil {
		a.speed.stopped = true
	}
	a.mu.Unlock()
	if c != nil {
		c()
	}
	return nil
}

// probeName – krótka nazwa źródła do opisu
func probeName(u string) string {
	switch {
	case strings.Contains(u, "-speed.hetzner.com"):
		h := strings.TrimPrefix(u, "https://")
		return "Hetzner " + h[:strings.Index(h, "-")]
	case strings.Contains(u, "cloudflare"):
		return "Cloudflare"
	}
	return u
}

// ookla – zdarzenia z "speedtest -f jsonl -p yes"
type ooklaEv struct {
	Type    string `json:"type"`
	Level   string `json:"level"`
	Message string `json:"message"`
	Error   string `json:"error"`
	ISP     string `json:"isp"`
	Ping    struct {
		Latency  float64 `json:"latency"`
		Progress float64 `json:"progress"`
	} `json:"ping"`
	Download, Upload struct {
		Bandwidth float64 `json:"bandwidth"` // bajty/s
		Progress  float64 `json:"progress"`
	}
	Server struct {
		Name     string `json:"name"`
		Location string `json:"location"`
	} `json:"server"`
	Interface struct {
		Name string `json:"name"`
	} `json:"interface"`
	Result struct {
		URL string `json:"url"`
	} `json:"result"`
}

// thin – najwyżej n punktów (średnie z kolejnych kawałków)
func thin(v []float64, n int) []float64 {
	if len(v) <= n {
		return v
	}
	out := make([]float64, n)
	for i := range out {
		a, b := i*len(v)/n, (i+1)*len(v)/n
		var s float64
		for _, x := range v[a:b] {
			s += x
		}
		out[i] = s / float64(b-a)
	}
	return out
}

func parseOokla(lines []string) *SpeedResult {
	r := &SpeedResult{DS: []float64{}, US: []float64{}, Ookla: true}
	end, done := false, false
	var raw []string
	for _, l := range lines {
		if l == "@end" {
			end = true
			continue
		}
		j, ok := strings.CutPrefix(l, "@j ")
		if !ok {
			continue
		}
		var e ooklaEv
		if json.Unmarshal([]byte(j), &e) != nil {
			if t := strings.TrimSpace(j); t != "" {
				raw = append(raw, t)
			}
			continue
		}
		if e.Server.Name != "" {
			r.Server = strings.TrimSpace(e.Server.Name + ", " + e.Server.Location)
		}
		if e.Interface.Name != "" {
			r.Dev = e.Interface.Name
		}
		if e.ISP != "" {
			r.ISP = e.ISP
		}
		switch e.Type {
		case "ping":
			r.RTT, r.Prog = e.Ping.Latency, e.Ping.Progress
		case "download":
			r.DS = append(r.DS, e.Download.Bandwidth*8/1e6)
			r.Down, r.Prog = e.Download.Bandwidth*8, e.Download.Progress
		case "upload":
			r.US = append(r.US, e.Upload.Bandwidth*8/1e6)
			r.Up, r.Prog = e.Upload.Bandwidth*8, e.Upload.Progress
		case "result":
			done = true
			r.Down, r.Up, r.RTT, r.URL = e.Download.Bandwidth*8, e.Upload.Bandwidth*8, e.Ping.Latency, e.Result.URL
		case "log", "error":
			if e.Type == "error" || e.Level == "error" {
				r.Err = "Ookla: " + strings.TrimSpace(e.Message+" "+e.Error)
			}
		}
	}
	r.DS, r.US = thin(r.DS, 22), thin(r.US, 22)
	if r.Err == "" && end && !done {
		r.Err = "Ookla nie podała wyniku"
		if len(raw) > 0 {
			r.Err += ": " + strings.Join(raw, " ")
		}
	}
	if r.Err == "" && !end {
		r.Err = "pomiar przerwany"
	}
	return r
}

func parseSpeed(lines []string) *SpeedResult {
	for _, l := range lines {
		if l == "@ookla" {
			return parseOokla(lines)
		}
	}
	r := &SpeedResult{DS: []float64{}, US: []float64{}}
	type smp struct{ t, b float64 }
	var d, u []smp
	end := false
	for _, l := range lines {
		f := strings.Fields(l)
		if len(f) == 0 {
			continue
		}
		switch f[0] {
		case "@err":
			r.Err = strings.TrimPrefix(l, "@err ")
		case "@src":
			if len(f) > 1 {
				r.Src = strings.Join(f[1:], " ")
			}
		case "@probe":
			if len(f) > 1 {
				if r.Probe != "" {
					r.Probe += "; "
				}
				r.Probe += probeName(f[1]) + " " + strings.Join(f[2:], " ")
			}
		case "@curl":
			if len(f) >= 4 {
				b, _ := strconv.ParseFloat(f[3], 64)
				codes := strings.TrimSuffix(strings.Join(f[4:], ""), ",")
				codes = strings.Replace(codes, "100×", "przerwane czasem ×", 1)
				codes = strings.Replace(codes, "000×", "przerwane czasem ×", 1)
				t := fmt.Sprintf("%s zapytań, %.0f MB (%.0f Mbit/s), kody %s", f[2], b/1e6, b*8/11/1e6, codes)
				if f[1] == "d" {
					r.CurlD = t
				} else {
					r.CurlU = t
				}
			}
		case "@dev":
			if len(f) > 1 {
				r.Dev = f[1]
			}
		case "@rtt":
			if len(f) > 1 {
				v, _ := strconv.ParseFloat(f[1], 64)
				r.RTT = v * 1000
			}
		case "@d", "@u":
			if len(f) == 3 {
				t, e1 := strconv.ParseFloat(f[1], 64)
				b, e2 := strconv.ParseFloat(f[2], 64)
				if e1 == nil && e2 == nil {
					if f[0] == "@d" {
						d = append(d, smp{t / 1000, b})
					} else {
						u = append(u, smp{t / 1000, b})
					}
				}
			}
		case "@end":
			end = true
		}
	}
	rate := func(s []smp) (series []float64, avg float64) {
		series = []float64{}
		var sb, st float64
		for i := 1; i < len(s); i++ {
			dt := s[i].t - s[i-1].t
			if dt <= 0 || s[i].b < s[i-1].b {
				series = append(series, 0)
				continue
			}
			bps := (s[i].b - s[i-1].b) * 8 / dt
			series = append(series, bps/1e6)
			if s[i-1].t >= 2.5 {
				sb += (s[i].b - s[i-1].b) * 8
				st += dt
			}
		}
		if st > 0 {
			avg = sb / st
		}
		return
	}
	r.DS, r.Down = rate(d)
	r.US, r.Up = rate(u)
	if r.Err == "" && (!end || len(d) < 5) {
		r.Err = "pomiar przerwany"
	}
	return r
}
