package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Stan dysków (S.M.A.R.T.) na maszynach fizycznych: hoście Proxmoxa, serwerze kopii i zwykłych hostach. Sam odczyt,
// bez budzenia uśpionych dysków i bez uruchamiania testów.

// Disk1 – jeden dysk
type Disk1 struct {
	Dev     string   `json:"dev"`
	Model   string   `json:"model"`
	Serial  string   `json:"serial,omitempty"`
	Kind    string   `json:"kind"` // NVMe SSD HDD eMMC
	Size    int64    `json:"size"`
	State   string   `json:"state"` // ok warn bad sleep none
	Why     []string `json:"why,omitempty"`
	Temp    int      `json:"temp,omitempty"`
	Wear    int      `json:"wear"` // zużycie w %, -1 = nie wiadomo
	Hours   int64    `json:"hours,omitempty"`
	Written int64    `json:"written,omitempty"` // bajty
	Realloc int64    `json:"realloc"`           // sektory zastąpione, -1 = nie dotyczy
	Pending int64    `json:"pending"`
	Uncorr  int64    `json:"uncorr"`
	Cycles  int64    `json:"cycles,omitempty"`
}

// Smart – wynik jednej maszyny. Need: "" | "smartctl" (brak programu) | "sudo" (brak zgody) | "virt" (maszyna wirtualna)
type Smart struct {
	Need  string  `json:"need,omitempty"`
	Disks []Disk1 `json:"disks"`
	At    int64   `json:"at"`
}

const smartCmd = `PATH="$PATH:/usr/sbin:/sbin"
v=$(systemd-detect-virt 2>/dev/null); case "${v:-none}" in none) ;; *) echo "@virt"; echo "@end"; exit 0 ;; esac
for d in $(lsblk -dnro NAME,TYPE 2>/dev/null | awk '$2 == "disk" && $1 ~ /^(sd[a-z]+|nvme[0-9]+n[0-9]+|mmcblk[0-9]+)$/ { print $1 }'); do
	s=$(cat /sys/block/$d/size 2>/dev/null); [ "${s:-0}" != 0 ] || continue
	r=$(cat /sys/block/$d/queue/rotational 2>/dev/null); case $(readlink -f /sys/block/$d) in */usb[0-9]*) r=usb ;; esac
	echo "@d $d $s $r $(cat /sys/block/$d/device/model /sys/block/$d/device/name 2>/dev/null | head -1)"
	case $d in mmcblk*) echo "@life $(cat /sys/block/$d/device/life_time 2>/dev/null) $(cat /sys/block/$d/device/pre_eol_info 2>/dev/null)"; continue ;; esac
	c=$(command -v smartctl) || { echo "@nosmart"; continue; }
	if [ "$(id -u)" = 0 ]; then j=$(timeout 20 "$c" -j -a -n standby "/dev/$d" 2>/dev/null); else j=$(timeout 20 sudo -n /usr/sbin/smartctl -j -a -n standby "/dev/$d" 2>/dev/null) || [ -n "$j" ] || echo "@nosudo"; fi
	[ -z "$j" ] || echo "@j $(printf '%s' "$j" | tr -d '\n')"
done
echo "@end"`

type smartJSON struct {
	ModelName    string `json:"model_name"`
	SerialNumber string `json:"serial_number"`
	Device       struct{ Protocol string }
	SmartStatus  *struct{ Passed bool } `json:"smart_status"`
	Temperature  struct{ Current int }
	PowerOnTime  struct{ Hours int64 } `json:"power_on_time"`
	PowerCycles  int64                 `json:"power_cycle_count"`
	Smartctl     struct {
		Messages []struct{ String string }
	}
	Nvme *struct {
		CriticalWarning  int   `json:"critical_warning"`
		AvailableSpare   int   `json:"available_spare"`
		SpareThreshold   int   `json:"available_spare_threshold"`
		PercentageUsed   int   `json:"percentage_used"`
		DataUnitsWritten int64 `json:"data_units_written"`
		MediaErrors      int64 `json:"media_errors"`
	} `json:"nvme_smart_health_information_log"`
	Attrs struct {
		Table []struct {
			ID    int
			Name  string
			Value int
			Raw   struct {
				Value int64
				Text  string `json:"string"`
			}
		}
	} `json:"ata_smart_attributes"`
	Block   int64 `json:"logical_block_size"`
	EndUsed *struct {
		Current int `json:"current_percent"`
	} `json:"endurance_used"`
}

func parseSmart(lines []string) (*Smart, error) {
	r := &Smart{Disks: []Disk1{}, At: time.Now().Unix()}
	end := false
	var d *Disk1
	for _, l := range lines {
		k, v, _ := strings.Cut(strings.TrimSpace(l), " ")
		switch k {
		case "@virt":
			r.Need = "virt"
		case "@nosmart":
			r.Need = "smartctl"
		case "@nosudo":
			r.Need = "sudo"
		case "@end":
			end = true
		case "@d":
			f := strings.Fields(v)
			if len(f) < 2 {
				d = nil
				continue
			}
			x := Disk1{Dev: f[0], Wear: -1, Realloc: -1, State: "none", Kind: "SSD"}
			n, _ := strconv.ParseInt(f[1], 10, 64)
			x.Size = n * 512
			if len(f) > 2 && f[2] == "1" {
				x.Kind = "HDD"
			} else if len(f) > 2 && f[2] == "usb" {
				x.Kind = "USB"
			}
			if len(f) > 3 {
				x.Model = strings.Join(f[3:], " ")
			}
			if strings.HasPrefix(x.Dev, "nvme") {
				x.Kind = "NVMe"
			} else if strings.HasPrefix(x.Dev, "mmc") {
				x.Kind = "eMMC"
			}
			r.Disks = append(r.Disks, x)
			d = &r.Disks[len(r.Disks)-1]
		case "@life": // eMMC: szacunek producenta w krokach po 10%, stan zapasu 1 = dobry, 2 = kończy się, 3 = krytyczny
			if d == nil {
				continue
			}
			f := strings.Fields(v)
			hx := func(i int) int {
				if i >= len(f) {
					return 0
				}
				n, _ := strconv.ParseInt(strings.TrimPrefix(f[i], "0x"), 16, 32)
				return int(n)
			}
			if m := max(hx(0), hx(1)); m > 0 && m <= 11 {
				d.State, d.Wear = "ok", min(m*10, 100)
				if m >= 10 {
					d.warn("zużycie nośnika od 90%")
				}
				if hx(2) >= 2 {
					d.warn("kończy się zapas komórek")
				}
			}
		case "@j":
			if d != nil {
				d.fill(v)
			}
		}
	}
	if !end {
		return nil, errors.New("maszyna nie odpowiedziała")
	}
	return r, nil
}

func (d *Disk1) warn(s string) {
	if d.State != "bad" {
		d.State = "warn"
	}
	d.Why = append(d.Why, s)
}

func (d *Disk1) fill(js string) {
	var j smartJSON
	if json.Unmarshal([]byte(js), &j) != nil {
		return
	}
	if j.ModelName != "" {
		d.Model = j.ModelName
	}
	d.Serial, d.Temp, d.Hours, d.Cycles = j.SerialNumber, j.Temperature.Current, j.PowerOnTime.Hours, j.PowerCycles
	if j.SmartStatus == nil {
		for _, m := range j.Smartctl.Messages {
			if s := strings.ToUpper(m.String); strings.Contains(s, "STANDBY") || strings.Contains(s, "SLEEP") {
				d.State = "sleep"
			}
		}
		return
	}
	d.State = "ok"
	if !j.SmartStatus.Passed {
		d.State = "bad"
		d.Why = append(d.Why, "dysk sam zgłasza awarię")
	}
	if n := j.Nvme; n != nil {
		d.Wear, d.Written, d.Uncorr = n.PercentageUsed, n.DataUnitsWritten*512000, n.MediaErrors
		if n.CriticalWarning != 0 && d.State != "bad" {
			d.State = "bad"
			d.Why = append(d.Why, "dysk zgłasza ostrzeżenie krytyczne")
		}
		if n.SpareThreshold > 0 && n.AvailableSpare < n.SpareThreshold {
			d.warn("kończy się zapas komórek")
		}
	}
	block := j.Block
	if block == 0 {
		block = 512
	}
	for _, x := range j.Attrs.Table {
		raw := x.Raw.Value
		if s := strings.Fields(x.Raw.Text); len(s) > 0 { // „37 (Min/Max 20/50)” – liczy się pierwsza liczba
			if n, err := strconv.ParseInt(s[0], 10, 64); err == nil {
				raw = n
			}
		}
		switch x.ID {
		case 5:
			d.Realloc = raw
		case 197:
			d.Pending = raw
		case 198:
			d.Uncorr = raw
		case 187:
			d.Uncorr = max(d.Uncorr, raw)
		case 241:
			switch n := strings.ToLower(x.Name); {
			case strings.Contains(n, "gib"):
				d.Written = raw << 30
			case strings.Contains(n, "32mib"):
				d.Written = raw * 32 << 20
			case strings.Contains(n, "lba"):
				d.Written = raw * block
			}
		case 169: // „pozostało %” w wartości surowej (Silicon Motion, Transcend)
			if n := strings.ToLower(x.Name); d.Kind == "SSD" && strings.Contains(n, "remaining") && raw > 0 && raw <= 100 {
				d.Wear = max(d.Wear, int(100-raw))
			}
		case 177, 231, 233, 202, 173:
			// te numery różni producenci rozumieją różnie; ufamy tylko nazwom, które mówią o zużyciu
			n := strings.ToLower(x.Name)
			if d.Kind == "SSD" && x.Value <= 100 && (strings.Contains(n, "wear") || strings.Contains(n, "life") || strings.Contains(n, "lifetime")) {
				d.Wear = max(d.Wear, 100-x.Value)
			}
		}
	}
	if j.EndUsed != nil {
		d.Wear = j.EndUsed.Current
	}
	if d.Hours > 720 && d.Written < d.Hours*10<<20 { // miesiące pracy i prawie nic zapisane: dysk liczy w innej jednostce, niż mówi nazwa
		d.Written = 0
	}
	if d.Realloc > 0 {
		d.warn(fmt.Sprintf("zastąpione sektory: %d", d.Realloc))
	}
	if d.Pending > 0 {
		d.warn(fmt.Sprintf("sektory do sprawdzenia: %d", d.Pending))
	}
	if d.Uncorr > 0 {
		d.warn(fmt.Sprintf("błędy odczytu: %d", d.Uncorr))
	}
	if d.Wear >= 90 {
		d.warn("zużycie nośnika od 90%")
	}
}

// Smart – odczyt z jednej maszyny („host:<spec>”); starszy niż godzina odświeża się sam
func (a *App) Smart(target string, force bool) (*Smart, error) {
	if !strings.HasPrefix(target, "host:") {
		return nil, errors.New("dyski widać tylko na maszynach fizycznych")
	}
	spec, _, _, err := a.termTarget(target)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	old := a.smart[spec]
	a.mu.Unlock()
	if old != nil && !force && time.Now().Unix()-old.At < 3600 {
		return old, nil
	}
	ctx, cancel := context.WithTimeout(a.ctx, 90*time.Second)
	defer cancel()
	var out []string
	if _, err := a.run.Run(ctx, spec, "sh -c "+quote(smartCmd), nil, func(l string) {
		if len(out) < 500 {
			out = append(out, l)
		}
	}); err != nil {
		return nil, err
	}
	r, err := parseSmart(out)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	if a.smart == nil {
		a.smart = map[string]*Smart{}
	}
	for i := range r.Disks { // uśpiony dysk: pokazujemy ostatni znany stan
		if r.Disks[i].State == "sleep" && old != nil {
			for _, o := range old.Disks {
				if o.Dev == r.Disks[i].Dev && o.Serial != "" {
					r.Disks[i] = o
				}
			}
		}
	}
	a.smart[spec] = r
	a.mu.Unlock()
	return r, nil
}

// smartProblems – klucz zawiera powód, więc nowe pogorszenie to nowa sprawa, a stary, znany sektor nie przypomina się codziennie
func (a *App) smartProblems() []Problem {
	var out []Problem
	read := map[string]bool{}
	defer func() {
		a.mu.Lock()
		a.smartRead = read
		a.mu.Unlock()
	}()
	for _, t := range a.Config().Targets() {
		r, err := a.Smart("host:"+t, true)
		if err != nil || r.Need != "" {
			continue
		}
		read[strings.ReplaceAll(t, ":", ";")] = true
		for _, d := range r.Disks {
			if d.State != "warn" && d.State != "bad" {
				continue
			}
			id := d.Serial
			if id == "" {
				id = d.Dev
			}
			for _, w := range d.Why { // każdy powód to osobna sprawa: nowy powiadamia, stary milczy
				out = append(out, Problem{Key: "smart:" + strings.ReplaceAll(t, ":", ";") + ":" + id + ":" + w, Text: "dysk " + d.Dev + " na " + a.hostLabel(t) + " – " + w})
			}
		}
	}
	return out
}

// WatchSmart – raz na dobę: zapamiętuje kłopoty z dyskami; powiadomienie wychodzi razem z resztą
func (a *App) WatchSmart() { a.noteProblems("smart", a.smartProblems()) }

func viewSmart(r *Smart) *Smart {
	c := *r
	c.Disks = append([]Disk1{}, r.Disks...)
	for i := range c.Disks {
		c.Disks[i].Serial = ""
	}
	return &c
}
