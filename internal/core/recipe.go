package core

// Przepisy na kontenery: „Nowy kontener” może od razu dostać usługę. Każdy przepis to plik recipes/<id>.sh:
// nagłówek „# klucz: wartość”, potem kroki zaczynające się od „#@ nazwa”. Kroki lecą po kolei przez pct exec
// w nowym kontenerze (bash, set -e). Zmienne: PORT, IP, HOST, BASE, HOSTS, PROXIED, ADMIN, PASS, SALTED, SECRET, ZONE, OCR, LINK.

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed recipes/*.sh
var recipeFS embed.FS

type RecipeStep struct {
	Name   string `json:"name"`
	Script string `json:"script"`
}

type Recipe struct {
	ID     string       `json:"id"`
	Name   string       `json:"name"`
	Desc   string       `json:"desc"`
	Icon   string       `json:"icon"`
	Color  string       `json:"color"`
	Cores  int          `json:"cores"`
	Memory int          `json:"memory"`
	Swap   int          `json:"swap"`
	Disk   int          `json:"disk"`
	Port   int          `json:"port"`           // 0 = bez strony
	Admin  string       `json:"admin"`          // proponowana nazwa konta; puste = bez konta
	Mail   bool         `json:"mail,omitempty"` // konto to adres e-mail
	Pass   bool         `json:"pass,omitempty"` // samo hasło, bez nazwy konta
	Bad    string       `json:"bad,omitempty"`  // nazwa konta, której usługa nie przyjmie
	Docker bool         `json:"docker,omitempty"`
	Public bool         `json:"public,omitempty"` // bez adresu https usługa nie działa
	First  string       `json:"-"`                // ścieżka, pod którą zakłada się pierwsze konto
	Path   string       `json:"-"`
	Priv   bool         `json:"priv,omitempty"`  // wymaga uprzywilejowanego kontenera
	Fixed  bool         `json:"fixed,omitempty"` // portu nie da się zmienić
	Warn   string       `json:"warn,omitempty"`
	Wait   int          `json:"-"`
	Docs   string       `json:"docs,omitempty"`
	Steps  []RecipeStep `json:"steps"`
	order  int
}

func parseRecipe(id, src string) (*Recipe, error) {
	r := &Recipe{ID: id, Path: "/", Wait: 180}
	for _, l := range strings.Split(strings.ReplaceAll(src, "\r", ""), "\n") {
		if n, ok := strings.CutPrefix(l, "#@ "); ok {
			r.Steps = append(r.Steps, RecipeStep{Name: strings.TrimSpace(n)})
			continue
		}
		if len(r.Steps) > 0 {
			r.Steps[len(r.Steps)-1].Script += l + "\n"
			continue
		}
		k, v, ok := strings.Cut(strings.TrimPrefix(l, "# "), ": ")
		if !ok || !strings.HasPrefix(l, "# ") {
			continue
		}
		v = strings.TrimSpace(v)
		num := func() int { n, _ := strconv.Atoi(v); return n }
		switch k {
		case "nazwa":
			r.Name = v
		case "opis":
			r.Desc = v
		case "ikona":
			r.Icon = v
		case "kolor":
			r.Color = v
		case "zasoby":
			if _, err := fmt.Sscan(v, &r.Cores, &r.Memory, &r.Swap, &r.Disk); err != nil {
				return nil, fmt.Errorf("przepis %s: zasoby: %w", id, err)
			}
		case "port":
			r.Port = num()
		case "konto":
			r.Admin = v
		case "mail":
			r.Mail = v == "tak"
		case "hasło":
			r.Pass = v == "tak"
		case "zakazane":
			r.Bad = v
		case "docker":
			r.Docker = v == "tak"
		case "uprzywilejowany":
			r.Priv = v == "tak"
		case "port stały":
			r.Fixed = v == "tak"
		case "uwaga":
			r.Warn = v
		case "strona":
			r.Path = v
		case "czekaj":
			r.Wait = num()
		case "publiczny":
			r.Public = v == "wymagany"
		case "pierwsze":
			r.First = v
		case "dokumentacja":
			r.Docs = v
		case "kolejność":
			r.order = num()
		}
	}
	if r.Name == "" || r.Cores == 0 {
		return nil, fmt.Errorf("przepis %s: brak nazwy albo zasobów", id)
	}
	return r, nil
}

// Recipes – wszystkie przepisy w kolejności kafli; przepisy z Dockerem mają na początku wspólne kroki
func Recipes() ([]*Recipe, error) {
	common, err := recipeFS.ReadFile("recipes/_docker.sh")
	if err != nil {
		return nil, err
	}
	dk, err := parseRecipe("_docker", "# nazwa: Docker\n# zasoby: 1 1 0 1\n"+string(common))
	if err != nil {
		return nil, err
	}
	files, err := recipeFS.ReadDir("recipes")
	if err != nil {
		return nil, err
	}
	var out []*Recipe
	for _, f := range files {
		id := strings.TrimSuffix(f.Name(), ".sh")
		if strings.HasPrefix(id, "_") {
			continue
		}
		b, err := recipeFS.ReadFile("recipes/" + f.Name())
		if err != nil {
			return nil, err
		}
		r, err := parseRecipe(id, string(b))
		if err != nil {
			return nil, err
		}
		if r.Docker {
			r.Steps = append(slices.Clone(dk.Steps), r.Steps...)
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].order < out[j].order })
	return out, nil
}

// RecipeOpts – pola karty „Usługa”
type RecipeOpts struct {
	ID     string `json:"id"`
	Port   int    `json:"port"`
	Public string `json:"public"` // adres zza reverse proxy; puste = http://IP:port
	Admin  string `json:"admin"`
	Notify bool   `json:"notify"` // ntfy: ustaw jako kanał powiadomień Baldura
	AddSvc bool   `json:"addSvc"` // dopisz do adresów usług
}

// RecipeResult – wynik z hasłem. Trzymany tylko w pamięci i oddawany osobnym poleceniem (nie w stanie, który widzi podgląd).
type RecipeResult struct {
	CT      int    `json:"ct"`
	Host    string `json:"host"`
	Name    string `json:"name"`
	URL     string `json:"url"`
	Public  string `json:"public,omitempty"`
	Admin   string `json:"admin,omitempty"`
	Pass    string `json:"pass,omitempty"`
	Docs    string `json:"docs,omitempty"`
	Notify  string `json:"notify,omitempty"` // ok | treść błędu
	First   string `json:"first,omitempty"`  // gdzie założyć pierwsze konto
	Service string `json:"service,omitempty"`
}

var (
	reRecipeTmpl  = regexp.MustCompile(`vztmpl/debian-1[23]-`)
	reRecipeAdmin = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,31}$`)
	reRecipeMail  = regexp.MustCompile(`^[A-Za-z0-9._+-]{1,64}@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)+$`)
	rePublicURL   = regexp.MustCompile(`^https?://[A-Za-z0-9.-]+(:\d{1,5})?$`)
	reTokenNtfy   = regexp.MustCompile(`^tk_[a-z0-9]{10,60}$`)
)

// checkRecipe – sprawdza pola usługi i dopasowuje kontener (start, nesting, keyctl)
func (p *NewCT) checkRecipe() (*Recipe, error) {
	if p.Recipe == nil || p.Recipe.ID == "" {
		p.Recipe = nil
		return nil, nil
	}
	all, err := Recipes()
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(all, func(r *Recipe) bool { return r.ID == p.Recipe.ID })
	if i < 0 {
		return nil, errors.New("nie ma takiego przepisu")
	}
	r, o := all[i], p.Recipe
	if !reRecipeTmpl.MatchString(p.Template) {
		return nil, errors.New("przepis wymaga szablonu Debian 12 albo 13")
	}
	o.Public = strings.TrimRight(strings.TrimSpace(o.Public), "/")
	o.Admin = strings.TrimSpace(o.Admin)
	if r.Port > 0 {
		if o.Port < 1 || o.Port > 65535 || o.Port == 22 || o.Port == 2222 {
			return nil, errors.New("port usługi: 1–65535, poza 22 i 2222")
		}
		if r.Public && !strings.HasPrefix(o.Public, "https://") {
			return nil, errors.New("ta usługa działa tylko pod adresem https – podaj adres publiczny")
		}
		if o.Public != "" && !rePublicURL.MatchString(o.Public) {
			return nil, errors.New("adres publiczny ma wyglądać tak: https://app.example.com")
		}
	}
	if r.Admin != "" {
		switch {
		case r.Mail && !reRecipeMail.MatchString(o.Admin):
			return nil, errors.New("konto administratora: adres e-mail")
		case !r.Mail && !reRecipeAdmin.MatchString(o.Admin):
			return nil, errors.New("konto administratora: małe litery, cyfry, myślniki")
		case r.Bad != "" && o.Admin == r.Bad:
			return nil, errors.New("tej nazwy konta usługa nie przyjmie – wybierz inną niż " + r.Bad)
		case r.ID == "ntfy" && o.Admin == "baldur":
			return nil, errors.New("nazwa baldur jest zajęta na konto do wysyłania powiadomień")
		}
	}
	if r.Fixed && o.Port != r.Port {
		return nil, errors.New("ta usługa ma stały port " + strconv.Itoa(r.Port))
	}
	if r.Priv {
		p.Unpriv = false
	}
	p.Start = true
	if r.Docker {
		p.Nesting = true
	}
	return r, nil
}

// randText – losowe litery i cyfry (bez znaków, które trzeba by cytować)
func randText(n int) string {
	const abc = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	out := make([]byte, 0, n)
	b := make([]byte, 1)
	for len(out) < n {
		_, _ = rand.Read(b)
		if int(b[0]) < 256/len(abc)*len(abc) {
			out = append(out, abc[int(b[0])%len(abc)])
		}
	}
	return string(out)
}

// saltedPass – hasło w postaci, jaką czyta changedetection.io (SALTED_PASS): base64(sól + PBKDF2-SHA256)
func saltedPass(pass string) (string, error) {
	salt := make([]byte, 32)
	_, _ = rand.Read(salt)
	k, err := pbkdf2.Key(sha256.New, pass, salt, 100000, 32)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(append(salt, k...)), nil
}

func baseURL(ip string, port int) string {
	if port == 80 {
		return "http://" + ip
	}
	return "http://" + ip + ":" + strconv.Itoa(port)
}

// recipeEnv – zmienne dla kroków
func recipeEnv(r *Recipe, o *RecipeOpts, host, ip, zone, lang, pass, secret string) ([][2]string, error) {
	base, proxied := baseURL(ip, o.Port), "false"
	pub := host
	if o.Public != "" {
		base, proxied = o.Public, "true"
		if u, err := url.Parse(o.Public); err == nil {
			pub = u.Hostname()
		}
	} else {
		pub = ip
	}
	hosts := []string{ip, host, "localhost", "127.0.0.1"}
	if !slices.Contains(hosts, pub) {
		hosts = append(hosts, pub)
	}
	salted, err := saltedPass(pass)
	if err != nil {
		return nil, err
	}
	if zone == "" {
		zone = "Etc/UTC"
	}
	ocr := map[string]string{"en": "eng", "de": "deu+eng", "es": "spa+eng"}[lang]
	if ocr == "" {
		ocr = "pol+eng"
	}
	return [][2]string{{"OCR", ocr}, {"PORT", strconv.Itoa(o.Port)}, {"IP", ip}, {"HOST", pub}, {"BASE", base}, {"HOSTS", strings.Join(hosts, ",")}, {"PROXIED", proxied},
		{"ADMIN", o.Admin}, {"PASS", pass}, {"SALTED", salted}, {"SECRET", secret}, {"ZONE", zone}, {"LINK", b01(r.ID == "ntfy" && o.Notify)},
		{"CHECK", fmt.Sprintf("http://127.0.0.1:%d%s", o.Port, r.Path)}, {"WAIT", strconv.Itoa(r.Wait)}}, nil
}

// recipeCmd – krok idzie przez stdin do pliku w kontenerze: hasła nie trafiają do listy procesów hosta,
// a polecenia z kroku nie zjadają reszty skryptu ze stdin
func recipeCmd(id string) string {
	return "pct exec " + id + ` -- sh -c 'f=$(mktemp) && cat > "$f" && bash "$f" </dev/null 2>&1; r=$?; rm -f "$f"; exit $r'`
}

func recipeScript(env [][2]string, script string) []byte {
	var b strings.Builder
	b.WriteString("set -e -o pipefail\nexport HOME=/root LC_ALL=C.UTF-8 DEBIAN_FRONTEND=noninteractive PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin\n")
	for _, kv := range env {
		b.WriteString(kv[0] + "=" + quote(kv[1]) + "\n")
	}
	b.WriteString(`wait_http() {
  i=0
  while [ $i -lt "$WAIT" ]; do
    if curl -fsS -o /dev/null -m 5 "$CHECK" 2>/dev/null; then echo "strona odpowiada po ${i} s"; return 0; fi
    sleep 2; i=$((i + 2))
  done
  echo "strona nie odpowiada od ${WAIT} s"; return 1
}
`)
	b.WriteString(script)
	return []byte(b.String())
}

// runRecipe – kroki przepisu w gotowym kontenerze. step/done/logl to te same funkcje, którymi pisze kreator.
func (a *App) runRecipe(pve string, p *NewCT, r *Recipe, step func(string) int, done func(int, bool), logl func(string)) (*RecipeResult, string) {
	id := strconv.Itoa(p.ID)
	token := ""
	exec := func(cmd string, stdin []byte, limit time.Duration, out func(string)) bool {
		ctx, cancel := context.WithTimeout(a.ctx, limit)
		defer cancel()
		code, err := a.run.Run(ctx, pve, cmd, stdin, out)
		if err != nil {
			logl("błąd: " + err.Error())
			return false
		}
		if code != 0 {
			logl(fmt.Sprintf("zakończone kodem %d", code))
		}
		return code == 0
	}
	ip, _, _ := strings.Cut(p.IP, "/")
	if p.IP == "dhcp" {
		ip = ""
		exec("pct exec "+id+` -- ip -4 -o addr show dev eth0 scope global </dev/null`, nil, time.Minute, func(l string) {
			f := strings.Fields(l)
			if i := slices.Index(f, "inet"); i >= 0 && i+1 < len(f) && ip == "" {
				ip, _, _ = strings.Cut(f[i+1], "/")
			}
		})
	}
	if !reIPv4.MatchString(ip) {
		return nil, "nie udało się ustalić adresu kontenera"
	}
	o := p.Recipe
	pass, secret := "", randText(50)
	if r.Admin != "" || r.Pass {
		pass = randText(20)
	}
	env, err := recipeEnv(r, o, p.Hostname, ip, localTZ().String(), a.Config().Lang, pass, secret)
	if err != nil {
		return nil, err.Error()
	}
	hide := func(l string) { // token i hasła nie mogą trafić do logu
		if t, ok := strings.CutPrefix(strings.TrimSpace(l), "@@token "); ok {
			if t = strings.TrimSpace(t); reTokenNtfy.MatchString(t) {
				token = t
			}
			return
		}
		for _, s := range []string{pass, secret} {
			if s != "" {
				l = strings.ReplaceAll(l, s, "•••")
			}
		}
		logl(l)
	}
	for _, s := range r.Steps {
		n := step(r.Name + ": " + s.Name)
		ok := exec(recipeCmd(id), recipeScript(env, s.Script), 30*time.Minute, hide)
		done(n, ok)
		if !ok {
			return nil, "przepis przerwany na kroku: " + s.Name
		}
	}
	res := &RecipeResult{CT: p.ID, Host: p.Hostname, Name: r.Name, Docs: r.Docs}
	if r.Port == 0 {
		return res, ""
	}
	n := step(r.Name + ": sprawdzenie")
	ok := exec(recipeCmd(id), recipeScript(env, "wait_http\n"), time.Duration(r.Wait)*time.Second+2*time.Minute, hide)
	done(n, ok)
	res.URL, res.Public, res.Admin, res.Pass = baseURL(ip, o.Port), o.Public, o.Admin, pass
	if r.Admin == "" {
		res.Admin = ""
	}
	if r.First != "" {
		res.First = res.URL + r.First
		if o.Public != "" {
			res.First = o.Public + r.First
		}
	}
	if !ok {
		return res, "usługa zainstalowana, ale strona nie odpowiada"
	}
	if !o.AddSvc && !(r.ID == "ntfy" && o.Notify) {
		return res, ""
	}
	n = step("Ustawienia Baldura")
	ok = true
	if o.AddSvc {
		c := a.Config()
		if !strings.Contains("\n"+c.Services+"\n", "\n"+res.URL+" ") {
			c.Services = strings.TrimLeft(strings.TrimRight(c.Services, "\r\n ")+"\n"+res.URL+" "+p.Hostname, "\n")
			if err := a.SaveConfig(c); err != nil {
				ok = false
				logl("błąd: " + err.Error())
			}
		}
		if ok {
			res.Service = res.URL
			logl("dodano do adresów usług: " + res.URL)
		}
	}
	if r.ID == "ntfy" && o.Notify {
		c := a.Config()
		if token == "" {
			res.Notify = "ntfy nie oddał tokena"
		} else {
			c.NotifyNtfy, c.NtfyToken = res.URL+"/baldur", token
			if err := a.SaveConfig(c); err != nil {
				res.Notify = err.Error()
			} else if a.NotifyTest != nil {
				if err := a.NotifyTest(); err != nil {
					res.Notify = err.Error()
				}
			}
		}
		if res.Notify == "" {
			res.Notify = "ok"
			logl("powiadomienia Baldura idą na " + res.URL + "/baldur")
		} else {
			ok = false
			logl("błąd: " + res.Notify)
		}
	}
	done(n, ok)
	return res, ""
}

// RecipeResult – wynik ostatniego przepisu (z hasłem), dopóki użytkownik go nie zamknie
func (a *App) RecipeResult() *RecipeResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.recipeRes
}

func (a *App) RecipeForget() {
	a.mu.Lock()
	a.recipeRes = nil
	if a.job != nil {
		a.job.Recipe = ""
	}
	a.mu.Unlock()
	a.changed()
}
