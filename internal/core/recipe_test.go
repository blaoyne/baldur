package core

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/blaoyne/baldur/internal/config"
)

func TestRecipes(t *testing.T) {
	rs, err := Recipes()
	if err != nil || len(rs) != 16 || rs[0].ID != "ntfy" || rs[15].ID != "docker" {
		t.Fatalf("%v %v", rs, err)
	}
	for _, r := range rs {
		if len(r.Steps) == 0 || r.Desc == "" || r.Icon == "" || r.Color == "" || (r.Docker && r.Steps[0].Name != "repozytorium Dockera") {
			t.Fatalf("%+v", r)
		}
		o := &RecipeOpts{ID: r.ID, Port: r.Port, Public: "https://app.example.com", Admin: r.Admin, Notify: true}
		env, err := recipeEnv(r, o, "ct", "192.168.50.60", "Europe/Berlin", "de", "haslo", "sekret")
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range r.Steps {
			c := exec.Command("bash", "-n")
			c.Stdin = strings.NewReader(string(recipeScript(env, s.Script)))
			if out, err := c.CombinedOutput(); err != nil {
				t.Fatalf("%s/%s: %s", r.ID, s.Name, out)
			}
		}
	}
}

func TestCheckRecipe(t *testing.T) {
	mk := func(id, admin string, port int, pub string) *NewCT {
		return &NewCT{Template: "local:vztmpl/debian-13-standard_13.1-2_amd64.tar.zst", Recipe: &RecipeOpts{ID: id, Admin: admin, Port: port, Public: pub}}
	}
	p := mk("forgejo", "gitadmin", 3000, "https://git.example.com/")
	if r, err := p.checkRecipe(); err != nil || r == nil || !p.Start || !p.Nesting || p.Recipe.Public != "https://git.example.com" {
		t.Fatalf("%+v %v", p, err)
	}
	for name, x := range map[string]*NewCT{
		"nazwa zastrzeżona": mk("forgejo", "admin", 3000, ""),
		"wstrzyknięcie":     mk("ntfy", "a'; id", 80, ""),
		"zły adres":         mk("ntfy", "admin", 80, "https://a.example.com/$(id)"),
		"zły port":          mk("ntfy", "admin", 0, ""),
		"nie e-mail":        mk("healthchecks", "admin", 8000, ""),
		"nie ma":            mk("../x", "admin", 80, ""),
		"konto baldur":      mk("ntfy", "baldur", 80, ""),
		"bez https":         mk("pocketid", "", 1411, "http://id.example.com"),
		"bez adresu":        mk("pocketid", "", 1411, ""),
	} {
		if _, err := x.checkRecipe(); err == nil {
			t.Fatalf("%s: przeszło", name)
		}
	}
	u := mk("ntfy", "admin", 80, "")
	u.Template = "local:vztmpl/alpine-3.22-default_20250617_amd64.tar.xz"
	if _, err := u.checkRecipe(); err == nil {
		t.Fatal("alpine przeszło")
	}
}

type recipeRunner struct {
	localRunner
	mu     sync.Mutex
	cmds   []string
	stdins []string
	fail   string
}

func (r *recipeRunner) Run(_ context.Context, _, cmd string, stdin []byte, out func(string)) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cmds = append(r.cmds, cmd)
	r.stdins = append(r.stdins, string(stdin))
	s := string(stdin)
	if r.fail != "" && strings.Contains(s, r.fail) {
		return 1, nil
	}
	if i := strings.Index(s, "\nPASS='"); i >= 0 { // usługa, która wypisze hasło
		out("haslo to " + strings.SplitN(s[i+7:], "'", 2)[0])
	}
	if strings.Contains(s, "@@token") {
		out("@@token tk_abcdefghij0123456789")
	}
	return 0, nil
}

func recipeJob(t *testing.T, run *recipeRunner, p NewCT) (*App, *Job) {
	t.Helper()
	t.Setenv("BALDUR_HOME", t.TempDir())
	cfg := config.Defaults()
	cfg.Pve = "root@pve1"
	a := New(cfg, false, run, func() {})
	t.Cleanup(a.Close)
	a.NotifyTest = func() error { return nil }
	if err := a.CreateCT(p); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 200; i++ {
		a.mu.Lock()
		on := a.job.Running
		a.mu.Unlock()
		if !on {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a, a.job
}

func TestCreateWithRecipe(t *testing.T) {
	p := NewCT{ID: 120, Hostname: "ntfy", Template: "local:vztmpl/debian-13-standard_13.1-2_amd64.tar.zst", Storage: "local-lvm", Disk: 4, Cores: 1, Memory: 512, Bridge: "vmbr0",
		IP: "192.168.50.60/24", Unpriv: true, Recipe: &RecipeOpts{ID: "ntfy", Port: 80, Admin: "admin", Notify: true, AddSvc: true}}
	run := &recipeRunner{}
	a, j := recipeJob(t, run, p)
	r := a.RecipeResult()
	if !j.Ok || r == nil || r.URL != "http://192.168.50.60" || r.Notify != "ok" || len(r.Pass) != 20 || j.Recipe != "ntfy" {
		t.Fatalf("%+v %+v", j, r)
	}
	c := a.Config()
	if c.NotifyNtfy != "http://192.168.50.60/baldur" || c.NtfyToken != "tk_abcdefghij0123456789" || !strings.Contains(c.Services, "http://192.168.50.60 ntfy") {
		t.Fatalf("%q %q %q", c.NotifyNtfy, c.NtfyToken, c.Services)
	}
	a.mu.Lock()
	js, _ := json.Marshal(j)
	a.mu.Unlock()
	for _, x := range []string{r.Pass, "tk_abcdef"} { // stan zadania i polecenia na hoście bez tajemnic
		if strings.Contains(string(js), x) || strings.Contains(strings.Join(run.cmds, "\n"), x) {
			t.Fatalf("wyciek %s", x)
		}
	}
	a.RecipeForget()
	if a.RecipeResult() != nil {
		t.Fatal("wynik został")
	}

	p.Recipe = &RecipeOpts{ID: "forgejo", Port: 3000, Admin: "gitadmin"}
	run = &recipeRunner{fail: "docker-ce-cli"}
	if p.Vlan = 4095; a.CreateCT(p) == nil {
		t.Fatal("VLAN 4095 ma być odrzucony")
	}
	p.Vlan = 30
	for name, mod := range map[string]func(p *NewCT){
		"DNS":                func(p *NewCT) { p.DNS = "1.1.1.1; id" },
		"domena":             func(p *NewCT) { p.Search = "a b" },
		"tag":                func(p *NewCT) { p.Tags = "ok $(id)" },
		"kolejność":          func(p *NewCT) { p.Order = "x" },
		"druga karta, adres": func(p *NewCT) { p.Net2 = &NewNet{Bridge: "vmbr1", IP: "1.2.3.4"} },
		"druga karta, sieć":  func(p *NewCT) { p.Net2 = &NewNet{Bridge: "vmbr1", IP: "192.168.50.61/24"} },
		"druga karta, most":  func(p *NewCT) { p.Net2 = &NewNet{Bridge: "a b", IP: "dhcp"} },
	} {
		x := p
		if mod(&x); a.CreateCT(x) == nil {
			t.Fatal("przeszło: " + name)
		}
	}
	p.DNS, p.Search, p.Tags, p.Order, p.NoFw = "192.168.50.1  1.1.1.1", "example.com", "Docker, prod", "3", true
	p.Net2 = &NewNet{Bridge: "vmbr1", Vlan: 40, IP: "DHCP"}
	a, j = recipeJob(t, run, p)
	if j.Ok || a.RecipeResult() != nil || !strings.Contains(j.Result, "instalacja Dockera") || !strings.Contains(strings.Join(run.cmds, "\n"), "nesting=1,keyctl=1") || !strings.Contains(strings.Join(run.cmds, "\n"), "name=eth0,bridge=vmbr0,tag=30,ip=") ||
		!strings.Contains(strings.Join(run.cmds, "\n"), `--net1 'name=eth1,bridge=vmbr1,tag=40,ip=dhcp' --nameserver '192.168.50.1 1.1.1.1' --searchdomain 'example.com' --tags 'docker;prod' --startup 'order=3'`) {
		t.Fatalf("%+v", j)
	}
}

func TestBackupVerify(t *testing.T) {
	t.Setenv("BALDUR_HOME", t.TempDir())
	cfg := config.Defaults()
	cfg.Pve, cfg.Pbs = "root@pve1", "root@pbs"
	run := &scriptRunner{lines: []string{`{"type":"pbs","datastore":"nas","namespace":"dom"}`}}
	a := New(cfg, false, run, func() {})
	defer a.Close()
	if _, err := a.BackupVerify(101, "pbs:backup/ct/101/2026-12-26T00:01:05Z", false); err == nil {
		t.Fatal("bez UPID ma być błąd")
	}
	last := run.cmds[len(run.cmds)-1]
	for _, w := range []string{"/admin/datastore/nas/verify", "--backup-type ct", "--backup-time 1798243265", "--ignore-verified false", "--ns "} {
		if !strings.Contains(last, w) {
			t.Fatalf("brak %q w %s", w, last)
		}
	}
	_, _ = a.BackupVerify(101, "pbs:backup/ct/101/2026-12-26T00:01:05Z", true)
	if last = run.cmds[len(run.cmds)-1]; strings.Contains(last, "--backup-time") || !strings.Contains(last, "--ignore-verified true") || !strings.Contains(last, "--backup-id ") {
		t.Fatalf("wszystkie niesprawdzone: %s", last)
	}
	for _, v := range []string{"local:backup/vzdump-lxc-101-2026.tar.zst", "pbs:backup/ct/102/2026-12-26T00:01:05Z", "pbs:backup/ct/101/2026-12-26T00:01:05Z;id"} {
		if _, err := a.BackupVerify(101, v, true); err == nil {
			t.Fatal("przeszło: " + v)
		}
	}
}
