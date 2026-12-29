// Package config – ustawienia Baldura w %APPDATA%\Baldur\baldur.json (ten sam plik co w wersji 1.x).
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Config – pola 1.x zostają jako tekst ("1"/"0"), żeby stary plik czytał się bez zmian.
type Config struct {
	Pve        string `json:"Pve"`
	Pbs        string `json:"Pbs"`
	Extra      string `json:"Extra"`
	Exclude    string `json:"Exclude"`
	Snapshot   string `json:"Snapshot"`
	Autoremove string `json:"Autoremove"`
	// nowe w 2.0
	Layout string `json:"Layout"` // "lista" | "karty" | "zadanie" | "nabrzeze"
	// nowe w 3.1 – motyw okna na Windows ("" = jak system, "ciemny", "jasny"); w przeglądarce motyw jest per urządzenie
	Theme string `json:"Theme,omitempty"`
	Font  string `json:"Font,omitempty"` // "" | atkinson | barlow | dosis (tryb okna)
	// nowe w 3.2 – harmonogram i powiadomienia
	SchedOn    string `json:"SchedOn,omitempty"`    // "1" = codzienne sprawdzenie
	SchedAt    string `json:"SchedAt,omitempty"`    // "04:00" (czas serwera)
	NotifyHA   string `json:"NotifyHA,omitempty"`   // webhook Home Assistant
	NotifyNtfy string `json:"NotifyNtfy,omitempty"` // https://ntfy.sh/temat
	NtfyToken  string `json:"NtfyToken,omitempty"`
	PushToken  string `json:"PushToken,omitempty"`  // Pushover: token aplikacji
	PushUser   string `json:"PushUser,omitempty"`   // Pushover: klucz użytkownika
	NotifyMode string `json:"NotifyMode,omitempty"` // "zmiany" (gdy jest coś do zrobienia) | "zawsze"
	NotifyJobs string `json:"NotifyJobs,omitempty"` // "1" = też po aktualizacji, instalacji, narzędziu, restarcie
	NotifyTerm string `json:"NotifyTerm,omitempty"` // "" = powiadom o otwarciu terminala, "0" = nie
	NotifyBk   string `json:"NotifyBk,omitempty"`   // "" = powiadom o kłopotach z kopiami, "0" = nie
	CtKeys     string `json:"CtKeys,omitempty"`     // klucze SSH wpisywane do nowych kontenerów (kreator)
	PublicURL  string `json:"PublicURL,omitempty"`  // adres Baldura do kliknięcia w powiadomieniu
	// nowe w 3.15
	TimeZone  string `json:"TimeZone,omitempty"`  // "Europe/Berlin"; "" = strefa systemu
	HostNames string `json:"HostNames,omitempty"` // własne nazwy innych hostów: linie „root@adres nazwa”
	HostTags  string `json:"HostTags,omitempty"`  // znaczniki hostów spoza PVE: linie „root@adres a;b”
	Services  string `json:"Services,omitempty"`  // adresy usług, po jednym w linii: „adres maszyna”
	ProxyOn   string `json:"ProxyOn,omitempty"`   // maszyna z reverse proxy (po jej aktualizacji sprawdzane są wszystkie adresy)
	Lang      string `json:"Lang,omitempty"`      // pl, en, de, es – powiadomienia (i cały program w oknie Windows); w przeglądarce każde urządzenie ma swój
	// nowe w 3.3 – API Proxmoxa (token): historia, zasilanie, migawki, backupy
	PveAPI    string `json:"PveAPI,omitempty"`    // https://pve1.example.com:8006
	PveToken  string `json:"PveToken,omitempty"`  // uzytkownik@pve!nazwa=sekret
	PveNode   string `json:"PveNode,omitempty"`   // pve1
	PvePin    string `json:"PvePin,omitempty"`    // odcisk certyfikatu, gdy samopodpisany
	BackupSto string `json:"BackupSto,omitempty"` // magazyn na ręczne backupy (pbs)
	// nowe w 4.9
	Syslog   string `json:"Syslog,omitempty"`   // serwer syslog: „port dni”, "" = wyłączony
	ImgCheck string `json:"ImgCheck,omitempty"` // "" = pytaj rejestry o nowsze obrazy Dockera, "0" = nie
}

// ParseHHMM – "4:00" / "04:00" → godzina, minuta
func ParseHHMM(s string) (int, int, bool) {
	var h, m int
	if n, err := fmt.Sscanf(strings.TrimSpace(s), "%d:%d", &h, &m); err != nil || n != 2 || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, false
	}
	return h, m, true
}

func Defaults() Config {
	return Config{
		SchedAt:    "04:00",
		NotifyMode: "zmiany",
		Snapshot:   "1",
		Autoremove: "1",
		Layout:     "lista",
	}
}

// Dir – katalog ustawień; BALDUR_HOME nadpisuje (testy).
func Dir() string {
	if d := os.Getenv("BALDUR_HOME"); d != "" {
		return d
	}
	if d := os.Getenv("APPDATA"); d != "" {
		return filepath.Join(d, "Baldur")
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".config", "baldur")
}

func File() string   { return filepath.Join(Dir(), "baldur.json") }
func LogDir() string { return filepath.Join(Dir(), "logi") }

// Load – brak pliku = pierwsze uruchomienie (first=true).
func Load() (Config, bool, error) {
	c := Defaults()
	b, err := os.ReadFile(File())
	if err != nil {
		if os.IsNotExist(err) {
			return c, true, nil
		}
		return c, false, err
	}
	b = []byte(strings.TrimPrefix(string(b), "\uFEFF")) // PowerShell 5.1 potrafił zapisać BOM
	var raw map[string]any
	if err := json.Unmarshal(b, &raw); err != nil {
		return c, false, err
	}
	str := func(k string, dst *string) {
		if v, ok := raw[k]; ok && v != nil {
			switch t := v.(type) {
			case string:
				*dst = t
			case bool:
				if t {
					*dst = "1"
				} else {
					*dst = "0"
				}
			case float64:
				*dst = strconv.FormatFloat(t, 'f', -1, 64)
			}
		}
	}
	str("Pve", &c.Pve)
	str("Pbs", &c.Pbs)
	str("Extra", &c.Extra)
	str("Exclude", &c.Exclude)
	str("Snapshot", &c.Snapshot)
	str("Autoremove", &c.Autoremove)
	str("Layout", &c.Layout)
	str("Theme", &c.Theme)
	str("Font", &c.Font)
	for k, p := range map[string]*string{"TimeZone": &c.TimeZone, "HostNames": &c.HostNames, "HostTags": &c.HostTags, "Lang": &c.Lang, "Services": &c.Services, "ProxyOn": &c.ProxyOn, "SchedOn": &c.SchedOn, "SchedAt": &c.SchedAt, "NotifyHA": &c.NotifyHA, "NotifyNtfy": &c.NotifyNtfy,
		"NtfyToken": &c.NtfyToken, "PushToken": &c.PushToken, "PushUser": &c.PushUser,
		"PveAPI": &c.PveAPI, "PveToken": &c.PveToken, "PveNode": &c.PveNode, "PvePin": &c.PvePin, "BackupSto": &c.BackupSto, "NotifyMode": &c.NotifyMode, "NotifyJobs": &c.NotifyJobs, "NotifyTerm": &c.NotifyTerm, "NotifyBk": &c.NotifyBk, "ImgCheck": &c.ImgCheck, "CtKeys": &c.CtKeys, "PublicURL": &c.PublicURL} {
		str(k, p)
	}
	if _, _, ok := ParseHHMM(c.SchedAt); !ok {
		c.SchedAt = "04:00"
	}
	if c.NotifyMode != "zawsze" {
		c.NotifyMode = "zmiany"
	}
	if c.Layout != "lista" && c.Layout != "karty" && c.Layout != "zadanie" && c.Layout != "nabrzeze" {
		c.Layout = "lista"
	}
	if _, old := raw["Birthday"]; old { // pole usunięte w 4.13.1 – zapisana data znika z pliku od razu
		_ = c.Save()
	}
	return c, false, nil
}

func (c Config) Save() error {
	if err := os.MkdirAll(Dir(), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(c, "", "    ")
	tmp := File() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil { // od 3.2 trzyma też token ntfy
		return err
	}
	return os.Rename(tmp, File())
}

var split = regexp.MustCompile(`[,; ]+`)

func (c Config) ExtraHosts() []string {
	var out []string
	for _, s := range split.Split(c.Extra, -1) {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

var digits = regexp.MustCompile(`^\d+$`)

func (c Config) Excluded() []string {
	var out []string
	for _, s := range split.Split(c.Exclude, -1) {
		if digits.MatchString(s) {
			out = append(out, s)
		}
	}
	return out
}

func (c Config) Targets() []string {
	out := []string{} // nigdy nil – w JSON musi być lista, także przy pierwszym uruchomieniu
	for _, t := range append([]string{c.Pve, c.Pbs}, c.ExtraHosts()...) {
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

// Window – położenie okna (osobny plik, żeby nie mieszać z ustawieniami).
type Window struct {
	X, Y, W, H int
	Max        bool
}

func windowFile() string { return filepath.Join(Dir(), "okno.json") }

func LoadWindow() (Window, bool) {
	var w Window
	b, err := os.ReadFile(windowFile())
	if err != nil || json.Unmarshal(b, &w) != nil || w.W < 400 || w.H < 300 {
		return w, false
	}
	return w, true
}

func SaveWindow(w Window) {
	_ = os.MkdirAll(Dir(), 0o755)
	b, _ := json.Marshal(w)
	_ = os.WriteFile(windowFile(), b, 0o644)
}
