// Baldur – aktualizacje po SSH: host Proxmox VE, Proxmox Backup Server, kontenery LXC i inne maszyny.
//
//	baldur                         okno (Windows)
//	baldur -serve 0.0.0.0:8791 -proxy 192.168.60.10   strona na LXC (za Nginx Proxy Managerem)
//	baldur password                ustaw login i hasło do strony
//	baldur klucz                   pokaż klucz publiczny SSH (utwórz, gdy go nie ma)
//	baldur -demo -dev 127.0.0.1:8080   podgląd bez serwerów i bez logowania
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"github.com/blaoyne/baldur"
	"github.com/blaoyne/baldur/ui/i18n"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	_ "time/tzdata" // strefy czasowe w pliku programu – kontener nie musi mieć pakietu tzdata

	"golang.org/x/term"

	"github.com/blaoyne/baldur/internal/config"
	"github.com/blaoyne/baldur/internal/core"
	"github.com/blaoyne/baldur/internal/notify"
	"github.com/blaoyne/baldur/internal/registry"
	"github.com/blaoyne/baldur/internal/selfupd"
	"github.com/blaoyne/baldur/internal/sshx"
	"github.com/blaoyne/baldur/internal/web"
	"github.com/blaoyne/baldur/ui"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "password", "haslo", "hasło":
			cmdPassword()
			return
		case "2fa-off", "2fa-wylacz", "2fa-wyłącz":
			if err := web.NewAuth(config.Dir()).TOTPReset(); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			fmt.Println(tr("Kod z aplikacji wyłączony ✓ – logowanie samym hasłem; włączysz go znów w Ustawieniach → Dostęp"))
			return
		case "key", "klucz":
			cmdKey()
			return
		case "changelog", "zmiany":
			if cliLang() == "pl" || os.Args[1] == "zmiany" {
				fmt.Print(baldur.ChangelogPL)
			} else {
				fmt.Print(baldur.Changelog)
			}
			return
		case "version", "wersja", "-v", "--version":
			fmt.Println("Baldur", core.Version)
			return
		}
	}
	serve := flag.String("serve", "", tr("strona pod tym adresem, z logowaniem (np. 0.0.0.0:8791)"))
	proxy := flag.String("proxy", "", tr("IP reverse proxy (tylko od niego brane są X-Real-IP / X-Forwarded-Proto)"))
	dev := flag.String("dev", "", tr("podgląd w przeglądarce bez logowania (np. 127.0.0.1:8080) – tylko do testów"))
	demo := flag.Bool("demo", false, tr("udawane serwery (do oglądania wyglądu)"))
	viewer := flag.Bool("viewer", false, tr("z -dev: strona tak, jak widzi ją konto tylko do podglądu"))
	flag.Parse()
	if *demo {
		// pokaz nie dotyka prawdziwych ustawień ani logów
		if os.Getenv("BALDUR_HOME") == "" {
			d, _ := os.MkdirTemp("", "baldur-demo")
			os.Setenv("BALDUR_HOME", d)
		}
	}

	cfg, first, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, tr("ustawienia")+":", err)
	}
	core.ApplyTimeZone(cfg.TimeZone)
	log.SetOutput(io.MultiWriter(os.Stderr, core.ServerLog)) // ostatnie linie trafiają do raportu błędu
	sshx.KnownHostsFile = filepath.Join(config.Dir(), "known_hosts")

	var run core.Runner
	if *demo {
		dm := newDemo()
		run = dm
		core.FakeAPI = dm.api
		core.ShellFunc = dm.shell
		core.StreamFunc = dm.stream
		core.FakeProbe = demoProbe
		core.RegDigest = func(context.Context, registry.Ref) (string, error) { return demoDigest("b"), nil }
		cfg.Services = demoServices
		cfg.ProxyOn = "proxy"
		first = false
		cfg.Pve, cfg.Pbs = "root@pve1.example.com", "root@pbs.example.com"
		cfg.Extra = "admin@nas1.example.com"
		installKey = func(string, string, string) error { time.Sleep(time.Second); return nil }
	} else {
		pool := sshx.NewPool()
		defer pool.CloseAll()
		run = pool
		core.ShellFunc = func(spec, cmd string, cols, rows int) (core.TermConn, error) {
			sh, err := pool.Shell(spec, cmd, cols, rows)
			if err != nil {
				return nil, err
			}
			return sh, nil
		}
		core.StreamFunc = pool.Stream
	}
	notify := newNotifier()
	app := core.New(cfg, first, run, notify.poke)
	defer app.Close()

	switch {
	case *serve != "":
		app.Mode = "web"
	case *dev != "":
		app.Mode = "dev"
	}
	// kolejka aktualizacji przerwana zamknięciem Baldura: podepnij się do zadania na hoście i dokończ
	app.ResumeJob()
	if app.Mode == "web" {
		app.Self.Can, app.Self.Why = selfupd.Can()
		app.Self.Note = selfupd.Startup(30 * time.Second)
	}
	app.OnJobDone = func(j core.Job) { sendJobNotice(app, j) }
	if !*demo {
		app.NotifyTest = func() error { return testNtfy(app) }
	}

	go refreshLoop(app, notify, first)
	go watchLoop(app)
	go winLoop(app)
	if *demo {
		app.WanSeed(demoWan())
		app.DiskTempSeed(demoDiskTemps(app.Config().Targets()))
	} else {
		go diskTempLoop(app)
	}
	go wanLoop(app)
	app.SyslogStart()
	if *demo && app.Mode != "window" {
		go demoSyslog(app)
	}

	if *serve != "" || *dev != "" {
		addr := *serve
		if addr == "" {
			addr = *dev
		}
		srv := web.New(web.NewAuth(config.Dir()), web.Backend{
			Dispatch:     func(m string, b []byte) (any, error) { return dispatch(app, m, b) },
			State:        func() []byte { return app.State() },
			ViewState:    func() []byte { return app.StateView() },
			ViewDispatch: func(m string, b []byte) (any, error) { return dispatchView(app, m, b) },
			Subscribe:    notify.sub,
			ReadLog:      app.ReadLog,
			Put:          app.PutChunk,
			Page:         ui.WebPage,
			LoginPage:    ui.LoginPage,
			Asset:        ui.Asset,
			OnTerm:       func(title, ip string) { sendTermNotice(app, title, ip) },
		}, *proxy)
		if app.Mode == "web" {
			srv.SetUpload(func(r io.Reader, name string) (any, error) {
				if app.Busy() {
					return nil, errors.New("trwa zadanie – wgraj nową wersję, gdy się skończy")
				}
				return selfupd.Stage(r, name, core.Version)
			})
		}
		srv.NoAuth = *serve == ""
		if *viewer {
			srv.DevRole = web.RoleViewer
		}
		srv.SetSpeedLAN(filepath.Join(config.Dir(), "speed-lan.json"), addr, os.Getenv("BALDUR_LAN_IP"))
		fmt.Printf("Baldur %s – http://%s\n", core.Version, addr)
		hs := &http.Server{Addr: addr, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
		if err := hs.ListenAndServe(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	runWindow(app, notify)
}

// refreshLoop – stan maszyn: gdy ktoś patrzy – co 5 min (opóźnienia co 10 s); gdy nikt – co 30 min,
// żeby serwer na LXC nie męczył pve1 (status uruchamia apt-get -s w każdym kontenerze).
func refreshLoop(app *core.App, nt *notifier, first bool) {
	if !first {
		app.Refresh()
	}
	last := time.Now()
	// host z błędem połączenia (np. kontener wstał przed siecią) – ponawiany szybko: 15 s, 30 s, 1 min, potem co 2 min
	retry, lastRetry := 15*time.Second, time.Now()
	var lastSched time.Time
	for range time.Tick(5 * time.Second) {
		// harmonogram: raz na dobę o ustawionej godzinie (czas serwera); po starcie nadrabia dzisiejsze, jeśli przegapione
		if c := app.Config(); c.SchedOn == "1" && !app.Busy() && time.Since(lastSched) > 10*time.Minute {
			if h, m, ok := config.ParseHHMM(c.SchedAt); ok {
				now := time.Now()
				slot := time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, now.Location())
				if !now.Before(slot) && app.LastTime() < slot.Unix() {
					lastSched = now
					_ = app.CheckScheduled()
					continue
				}
			}
		}
		watching := nt.count() > 0 || app.Mode == "window"
		every := 30 * time.Minute
		if watching {
			every = 5 * time.Minute
		}
		switch {
		case time.Since(last) >= every:
			app.Refresh()
			last = time.Now()
		case app.HasErrors():
			if time.Since(lastRetry) >= retry {
				app.RefreshFailed()
				lastRetry = time.Now()
				retry = min(retry*2, 2*time.Minute)
			}
		default:
			retry = 15 * time.Second
			if watching {
				app.Ping()
			}
		}
	}
}

// winLoop – okno serwisowe: początek o czasie, powrót po restarcie Baldura i poranny raport
func winLoop(app *core.App) {
	for {
		time.Sleep(15 * time.Second)
		r := app.WinTick(time.Now())
		if r == nil {
			continue
		}
		c := app.Config()
		t := notifyTargets(c)
		if !t.Any() {
			continue
		}
		m := notify.Msg{Title: r.Title, Body: r.Body, Prio: 3, Tags: []string{"baldur"}, Click: c.PublicURL}
		if r.Bad {
			m.Prio = 4
		}
		for _, err := range notify.Send(t, localize(c.Lang, m)) {
			log.Printf("notification: %v", err)
		}
	}
}

// wanLoop – co minutę ping z hosta do Internetu, do wykresu na ekranie Sieć
func wanLoop(app *core.App) {
	time.Sleep(20 * time.Second)
	for {
		app.WanSample()
		time.Sleep(time.Minute)
	}
}

// diskTempLoop – temperatura dysków co 5 minut, a tych czytanych przez smartctl co pół godziny
func diskTempLoop(app *core.App) {
	time.Sleep(40 * time.Second)
	for i := 0; ; i++ {
		app.DiskTempSample(i%6 == 0)
		time.Sleep(5 * time.Minute)
	}
}

// watchLoop – kopie i serwer kopii: pierwszy raz dwie minuty po starcie, potem co pół godziny
func watchLoop(app *core.App) {
	time.Sleep(2 * time.Minute)
	for i := 0; ; i++ {
		if i%48 == 0 { // raz na dobę
			app.WatchSmart()
		}
		sendBackupNotice(app, app.Watch())
		if i%12 == 0 { // co sześć godzin
			app.SnapClean()
		}
		time.Sleep(30 * time.Minute)
	}
}

// sendBackupNotice – nieudana kopia, nieudane zadanie serwera kopii, kończący się certyfikat albo miejsce
func sendBackupNotice(app *core.App, ps []core.Problem) {
	c := app.Config()
	t := notifyTargets(c)
	if len(ps) == 0 || !t.Any() {
		return
	}
	var lines, disks []string
	for _, p := range ps {
		if p.Src == "smart" {
			disks = append(disks, p.Text)
		} else if c.NotifyBk != "0" {
			lines = append(lines, p.Text)
		}
	}
	for title, l := range map[string][]string{"Baldur: kopie wymagają uwagi": lines, "Baldur: dysk wymaga uwagi": disks} {
		if len(l) == 0 {
			continue
		}
		m := notify.Msg{Title: title, Body: strings.Join(l, "\n"), Prio: 4, Tags: []string{"baldur"}, Click: c.PublicURL}
		for _, err := range notify.Send(t, localize(c.Lang, m)) {
			log.Printf("notification: %v", err)
		}
	}
}

// cliLang – język poleceń w terminalu: z LC_ALL / LC_MESSAGES / LANG, a bez nich angielski
func cliLang() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(k); v != "" {
			return i18n.FromHeader(v)
		}
	}
	return "en"
}

func tr(s string) string { return i18n.T(cliLang(), s) }

func cmdPassword() {
	r := bufio.NewReader(os.Stdin)
	fmt.Print("Login: ")
	user, _ := r.ReadString('\n')
	user = strings.TrimSpace(user)
	read := func(p string) string {
		fmt.Print(p)
		if term.IsTerminal(int(os.Stdin.Fd())) {
			b, _ := term.ReadPassword(int(os.Stdin.Fd()))
			fmt.Println()
			return string(b)
		}
		s, _ := r.ReadString('\n')
		return strings.TrimRight(s, "\r\n")
	}
	p1 := read(tr("Hasło (min. 8 znaków)") + ": ")
	p2 := read(tr("Powtórz hasło") + ": ")
	if p1 != p2 {
		fmt.Fprintln(os.Stderr, tr("Hasła się różnią."))
		os.Exit(1)
	}
	if err := web.NewAuth(config.Dir()).SetPassword(user, p1); err != nil {
		fmt.Fprintln(os.Stderr, tr(err.Error()))
		os.Exit(1)
	}
	fmt.Println(tr("Zapisane ✓ (wszystkie urządzenia wylogowane)"))
}

func cmdKey() {
	_, pub, err := sshx.PublicKey()
	if err != nil {
		h, _ := os.Hostname()
		_, pub, err = sshx.GenerateKey("baldur@" + h)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(pub)
}

// sendJobNotice – powiadomienie po zadaniu: po sprawdzeniu z harmonogramu (gdy jest coś do zrobienia
// albo „zawsze”), po aktualizacji/instalacji/narzędziu/restarcie – jeśli włączone.
func sendJobNotice(app *core.App, j core.Job) {
	c := app.Config()
	t := notifyTargets(c)
	if !t.Any() || j.Win { // okno serwisowe ma własny raport
		return
	}
	var m notify.Msg
	switch j.Kind {
	case "check":
		if !j.Sched {
			return
		}
		title, body, prio, todo := core.Summary(app.Machines())
		certs, due := app.CertNotice()
		imgs, fresh := app.ImageNotice()
		if !todo && !due && !fresh && c.NotifyMode != "zawsze" {
			return
		}
		if len(certs) > 0 {
			body += "\n" + strings.Join(certs, "\n")
			if !todo {
				title, prio = "Baldur: kończy się certyfikat", 4
			}
		}
		if len(imgs) > 0 {
			body += "\n" + strings.Join(imgs, "\n")
			if !todo && !due {
				title = "Baldur: nowsze obrazy Dockera"
			}
		}
		m = notify.Msg{Title: title, Body: body, Prio: prio, Tags: []string{"baldur"}}
	case "upgrade", "install", "tool", "reboot", "create", "docker", "restore", "destroy", "stack":
		if c.NotifyJobs != "1" && len(j.Broken()) == 0 { // usługa, która nie wstała po aktualizacji – zawsze
			return
		}
		m = notify.Msg{Title: "Baldur: " + j.Title, Body: j.Result, Prio: 3, Tags: []string{"baldur"}}
		if !j.Ok {
			m.Prio = 4
		}
	default:
		return
	}
	m.Click = c.PublicURL
	for _, err := range notify.Send(t, localize(c.Lang, m)) {
		log.Printf("notification: %v", err)
	}
}

// localize – treść powiadomienia w języku z ustawień
func localize(lang string, m notify.Msg) notify.Msg {
	m.Title, m.Body, m.Open = i18n.T(lang, m.Title), i18n.T(lang, m.Body), i18n.T(lang, "Otwórz Baldura")
	return m
}

func notifyTargets(c config.Config) notify.Targets {
	return notify.Targets{HA: c.NotifyHA, Ntfy: c.NotifyNtfy, NtfyToken: c.NtfyToken, PushToken: c.PushToken, PushUser: c.PushUser}
}

// sendTermNotice – terminal to root na wszystkim: wpis w dzienniku i (domyślnie) powiadomienie
func sendTermNotice(app *core.App, title, ip string) {
	log.Printf("terminal: %s opened from %s", title, ip)
	c := app.Config()
	t := notifyTargets(c)
	if !t.Any() || c.NotifyTerm == "0" {
		return
	}
	m := notify.Msg{Title: "Baldur: otwarto terminal", Body: title + " · z adresu " + ip, Prio: 4, Tags: []string{"baldur", "terminal"}, Click: c.PublicURL}
	for _, err := range notify.Send(t, localize(c.Lang, m)) {
		log.Printf("notification: %v", err)
	}
}

// testNtfy – próbna wiadomość tylko na kanał ntfy (przepis, który go właśnie ustawił)
func testNtfy(app *core.App) error {
	c := app.Config()
	return errors.Join(notify.Send(notify.Targets{Ntfy: c.NotifyNtfy, NtfyToken: c.NtfyToken},
		localize(c.Lang, notify.Msg{Title: "Baldur – próba powiadomienia", Body: "Powiadomienia Baldura będą przychodzić tutaj.", Prio: 3, Tags: []string{"baldur"}, Click: c.PublicURL}))...)
}
