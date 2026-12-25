package core

import (
	"log"
	"os"
	"strings"
	"testing"

	"github.com/blaoyne/baldur/internal/config"
)

func TestMask(t *testing.T) {
	m := newMasker(maskInput{
		secrets: []string{"baldur@pve!baldur=1234-abcd-ef", "1234-abcd-ef", "https://ntfy.sh/tajny-temat"},
		hosts:   []string{"thor.dom.kowalski.pl", "192.168.7.5", "sif", "thor", "docker", "żuk"},
		users:   []string{"root", "jan"},
	})
	in := `11:40:22 root@thor.dom.kowalski.pl (thor, THOR; sif sif) jan@thor /home/jan/x /home/ewa/y docker compose
ip 192.168.7.5 192.168.7.5:8006 10.0.0.1 127.0.0.1 0.0.0.0 fe80::1c2d:3eff:fe4f:5a6b ::1 mac AA:BB:CC:DD:EE:FF
token baldur@pve!baldur=1234-abcd-ef inny@pam!x=zzz-yyy Bearer abc.def sekret=xyz123 "password": "ala ma"
https://ntfy.sh/tajny-temat http://u:p@sklep.kowalski.pl/x mail jan.k@firma.pl odcisk SHA256:AbCdEfGhIjKlMnOpQrStUvWxYz0123456789abcd
ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIabcdefghijk jan@laptop
Hit:1 http://deb.debian.org/debian trixie InRelease
libssl3t64 1:3.5.4-1~deb13u1 app.js:120 baldur.sh python3.13 Acquire::http::Timeout żuk`
	out := m.mask(in)
	for _, bad := range []string{"thor", "THOR", "sif", "kowalski", "jan", "ewa", "192.168", "10.0.0.1", "fe80", "AA:BB", "1234-abcd", "zzz-yyy", "abc.def", "xyz123", "ala ma", "tajny", "u:p@", "firma", "AbCdEf", "AAAAC3", "żuk"} {
		if strings.Contains(out, bad) {
			t.Errorf("zostało %q w:\n%s", bad, out)
		}
	}
	for _, ok := range []string{"11:40:22", "root@host-1 (host-1, host-1; host-2 host-2) user-1@host-1", "docker compose", "127.0.0.1 0.0.0.0", " ::1 ", "http://deb.debian.org/debian trixie",
		"libssl3t64 1:3.5.4-1~deb13u1 app.js:120 baldur.sh python3.13 Acquire::http::Timeout", "ip ip-"} {
		if !strings.Contains(out, ok) {
			t.Errorf("popsute %q w:\n%s", ok, out)
		}
	}
}

func TestReport(t *testing.T) {
	a, _ := newTestApp(t)
	a.cfg.PveToken = "baldur@pve!baldur=bardzo-tajny-sekret"
	log.SetOutput(ServerLog)
	defer log.SetOutput(os.Stderr)
	_ = a.Check()
	waitJob(t, a)
	log.Printf("proba %s", a.cfg.PveToken)
	r := a.Report(ReportReq{Browser: "Test/1", Errors: []string{"błąd na root@pve1.example.com"}, Log: true})
	for _, bad := range []string{"tajny", "pve1", "nas1"} {
		if strings.Contains(r, bad) {
			t.Fatalf("zostało %q:\n%s", bad, r)
		}
	}
	for _, ok := range []string{Version, "Test/1", "### Dziennik serwera", "### Log zadania", "apt-get update", "admin@host-"} {
		if !strings.Contains(r, ok) {
			t.Fatalf("brak %q:\n%s", ok, r)
		}
	}
	if strings.Contains(a.Report(ReportReq{}), "### Log zadania") {
		t.Fatal("log dołączony bez zgody")
	}
}

func TestFirstRunEmpty(t *testing.T) {
	d := config.Defaults()
	if d.Pve != "" || d.Pbs != "" || d.Extra != "" {
		t.Fatalf("domyślne ustawienia wskazują czyjeś maszyny: %+v", d)
	}
	a, _ := newTestApp(t)
	a.cfg = d
	if !strings.Contains(string(a.State()), `"targets":[]`) {
		t.Fatal("pusta lista maszyn idzie do przeglądarki jako null")
	}
	if err := a.Check(); err == nil {
		t.Fatal("sprawdzanie bez adresu hosta ruszyło")
	}
	if _, err := a.Monitor(true); err == nil {
		t.Fatal("monitoring bez adresu hosta ruszył")
	}
}

func TestTimeZone(t *testing.T) {
	t.Setenv("BALDUR_TZ", "")
	a, _ := newTestApp(t)
	old := localTZ()
	defer setLocal(old)
	if err := a.SetTimeZone("Mars/Olympus"); err == nil {
		t.Fatal("przeszła zła strefa")
	}
	if err := a.SetTimeZone("Europe/Madrid"); err != nil || localTZ().String() != "Europe/Madrid" {
		t.Fatal(err, localTZ())
	}
	c, _, _ := config.Load()
	if c.TimeZone != "Europe/Madrid" {
		t.Fatalf("nie zapisana: %q", c.TimeZone)
	}
	// zapis formularza bez strefy (starsza karta) jej nie kasuje
	c.TimeZone = ""
	if err := a.SaveConfig(c); err != nil || a.cfg.TimeZone != "Europe/Madrid" {
		t.Fatal(err, a.cfg.TimeZone)
	}
}
