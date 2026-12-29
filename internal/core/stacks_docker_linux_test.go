package core

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Na prawdziwym Dockerze, tylko gdy ktoś go wskaże: BALDUR_DOCKER=1 i obrazy bb:1, bb:2 z powłoką busybox.
func TestStackRealDocker(t *testing.T) {
	if os.Getenv("BALDUR_DOCKER") == "" {
		t.Skip("bez Dockera")
	}
	t.Setenv("BALDUR_WAIT", "1")
	sh := func(c string) string {
		b, _ := exec.Command("sh", "-c", c).CombinedOutput()
		return strings.TrimSpace(string(b))
	}
	d := filepath.Join(t.TempDir(), "stos")
	_ = os.MkdirAll(d, 0o755)
	file, env := filepath.Join(d, "compose.yaml"), filepath.Join(d, ".env")
	base := "services:\n  web:\n    image: bb:1\n    container_name: st-web\n    command: sleep 9999\n    stop_grace_period: 0s\n    env_file: .env\n    volumes: [dane:/dane]\n  db:\n    image: bb:1\n    container_name: st-db\n    command: sleep 9999\n    stop_grace_period: 0s\n    environment:\n      HASLO: ${HASLO}\n  stary:\n    image: bb:1\n    container_name: st-stary\n    command: sleep 9999\n    stop_grace_period: 0s\nvolumes:\n  dane: {}\n"
	_ = os.WriteFile(file, []byte(base), 0o640)
	_ = os.WriteFile(env, []byte("HASLO=ta$$jne\nINNE=1\n"), 0o600)
	down := func() {
		sh("docker rm -f st-web st-db st-stary st-nowy; docker volume rm stos_dane; rm -rf /root/.baldur/stacks/stos; docker images --format '{{.Repository}}:{{.Tag}}' | grep ^baldur-poprzednia/stos: | xargs -r docker image rm")
	}
	down()
	defer down()
	if o := sh("cd " + d + " && docker compose up -d"); !strings.Contains(o, "Started") {
		t.Fatal(o)
	}
	sh("docker exec st-web sh -c 'echo wazne > /dane/plik'")
	r := &localRun{}
	a := testApp(t, r)
	const T = "host:root@pve"

	ap, err := a.Apps(T)
	if err != nil || len(ap.Stacks) != 1 || ap.Stacks[0].Name != "stos" || ap.Stacks[0].Why != "" || ap.Cts[0].Proj != "stos" || ap.Cts[0].Image != "bb:1" {
		t.Fatalf("%v %+v", err, ap)
	}
	rd := func() *StackFiles {
		t.Helper()
		f, err := a.StackRead(T, "stos")
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	f := rd()
	if f.Text != base || !f.HasEnv || !strings.Contains(f.Env, "HASLO=ta$$jne") || f.File != file || len(f.Vers) != 0 {
		t.Fatalf("%+v", f)
	}
	ed := func(f *StackFiles) StackEdit {
		return StackEdit{Target: T, Proj: "stos", Text: f.Text, Sum: f.Sum, HasEnv: f.HasEnv, Env: f.Env, EnvSum: f.EnvSum}
	}
	plan := func(e StackEdit) map[string]string {
		t.Helper()
		p, err := a.StackCheck(e)
		if err != nil || p.Err != "" {
			t.Fatalf("%v %+v", err, p)
		}
		m := map[string]string{}
		for _, c := range p.Cts {
			m[c.Svc] = c.What
			if c.Img {
				m[c.Svc] += "+obraz"
			}
		}
		return m
	}
	ids := func() string { return sh("docker inspect -f '{{.Id}}' st-web st-db") }

	// bez zmian: nic się nie ruszy
	if m := plan(ed(f)); m["web"] != "same" || m["db"] != "same" || m["stary"] != "same" {
		t.Fatal("bez zmian:", m)
	}
	// błędny YAML niczego nie zmienia
	e := ed(f)
	e.Text = strings.Replace(base, "  db:", " db:", 1)
	if p, err := a.StackCheck(e); err != nil || p.Err == "" || strings.Contains(p.Err, ".baldur-") {
		t.Fatalf("zły YAML: %v %+v", err, p)
	}
	was := ids()
	if err := a.StackApply(e); err != nil {
		t.Fatal(err)
	}
	if j := doneJob(t, a); j.Ok || j.Queue[0].Failed || ids() != was || rd().Text != base {
		t.Fatalf("zły YAML zastosowany: %+v", j)
	}
	// sam .env: „web” czyta go przez env_file, „db” przez podstawienie
	e = ed(f)
	e.Env = "HASLO=ta$$jne\nINNE=2\n"
	if m := plan(e); m["web"] != "recreate" || m["db"] != "same" {
		t.Fatal(".env:", m)
	}
	// zmiana obrazu i usunięta usługa
	e = ed(f)
	e.Text = strings.Replace(base[:strings.Index(base, "  stary:")], "image: bb:1", "image: bb:2", 1) + "volumes:\n  dane: {}\n"
	if m := plan(e); m["web"] != "recreate+obraz" || m["db"] != "same" || m["stary"] != "gone" {
		t.Fatal("obraz:", m)
	}
	// plik zmieniony w terminalu podczas edycji nie jest nadpisany
	_ = os.WriteFile(file, []byte(base+"# z terminala\n"), 0o640)
	if _, err := a.StackCheck(e); err == nil || !strings.Contains(err.Error(), "w międzyczasie") {
		t.Fatal(err)
	}
	_ = a.StackApply(e)
	if j := doneJob(t, a); j.Ok || !strings.Contains(rd().Text, "# z terminala") {
		t.Fatal("nadpisany")
	}
	_ = os.WriteFile(file, []byte(base), 0o640)
	e.Rm = []string{"stary"}
	if err := a.StackApply(e); err != nil {
		t.Fatal(err)
	}
	if j := doneJob(t, a); !j.Ok {
		t.Fatalf("%s %+v", j.Result, j.Queue[0])
	}
	if sh("docker inspect -f '{{.Config.Image}}' st-web") != "bb:2" || !strings.Contains(sh("docker inspect st-stary"), "o such") || sh("docker exec st-web cat /dane/plik") != "wazne" {
		t.Fatal("po zmianie:", sh("docker ps -a"))
	}
	if o := sh("stat -c %a " + file + " " + env + "; ls -a " + d); !strings.HasPrefix(o, "640\n600") || strings.Contains(o, ".baldur-") {
		t.Fatal("prawa albo śmieci:", o)
	}
	f = rd()
	if len(f.Vers) != 1 || !f.Vers[0].Kept || sh("stat -c %a /root/.baldur/stacks/stos/*/env") != "600" {
		t.Fatalf("%+v", f.Vers)
	}
	// poprawny YAML, ale usługa nie wstaje; potem powrót
	e = ed(f)
	e.Text = strings.Replace(f.Text, "command: sleep 9999\n    stop_grace_period: 0s\n    env_file", "command: sh -c 'echo zle; exit 3'\n    restart: always\n    stop_grace_period: 0s\n    env_file", 1)
	if err := a.StackApply(e); err != nil {
		t.Fatal(err)
	}
	j := doneJob(t, a)
	if j.Ok || !j.Queue[0].Failed || strings.Join(j.Queue[0].Bad, "") != "st-web" {
		t.Fatalf("%s %+v", j.Result, j.Queue[0])
	}
	if l, err := a.DockTail(T, "st-web"); err != nil || len(l) == 0 || l[0] != "zle" {
		t.Fatal(l, err)
	}
	if strings.Contains(strings.Join(j.Queue[0].Log, "\n"), "zle") {
		t.Fatal("log kontenera w logu zadania")
	}
	f = rd()
	if err := a.StackRestore(StackEdit{Target: T, Proj: "stos", Ver: f.Vers[0].ID}); err != nil {
		t.Fatal(err)
	}
	if j := doneJob(t, a); !j.Ok || sh("docker inspect -f '{{.State.Status}} {{.Config.Image}}' st-web") != "running bb:2" {
		t.Fatalf("powrót: %s %+v", j.Result, j.Queue[0])
	}
	// powrót do pierwszej wersji, gdy znacznik obrazu w międzyczasie się przesunął
	old := sh("docker image inspect -f '{{.Id}}' bb:1")
	sh("docker tag bb:2 bb:1")
	f = rd()
	first := f.Vers[len(f.Vers)-1].ID
	if err := a.StackRestore(StackEdit{Target: T, Proj: "stos", Ver: first}); err != nil {
		t.Fatal(err)
	}
	if j := doneJob(t, a); !j.Ok || sh("docker inspect -f '{{.Image}}' st-web") != old || rd().Text != base {
		t.Fatalf("pierwsza wersja: %s %+v", j.Result, j.Queue[0])
	}
	sh("docker tag " + old + " bb:1")
	// cały stack zatrzymany: widać go, da się czytać i uruchomić
	if _, err := a.StackCtl(T, "stos", "stop"); err != nil {
		t.Fatal(err)
	}
	if rd().Text != base || sh("docker ps -q") != "" {
		t.Fatal("zatrzymany")
	}
	if ap, err := a.StackCtl(T, "stos", "start"); err != nil || ap.Cts[0].State != "running" {
		t.Fatal(err)
	}
	// bez .env i utworzenie go; dowiązanie zostaje dowiązaniem
	_ = os.Remove(env)
	_ = os.Rename(file, filepath.Join(d, "prawdziwy.yaml"))
	_ = os.Symlink("prawdziwy.yaml", file)
	f = rd()
	if f.HasEnv {
		t.Fatal("ma .env")
	}
	e = ed(f)
	e.HasEnv, e.Env, e.Text = true, "HASLO=nowe\n", strings.Replace(f.Text, "    container_name: st-db", "    container_name: st-nowy", 1)
	if err := a.StackApply(e); err != nil {
		t.Fatal(err)
	}
	if j := doneJob(t, a); !j.Ok || sh("stat -c %a "+env) != "600" || sh("readlink "+file) != "prawdziwy.yaml" || !strings.Contains(sh("docker exec st-nowy env"), "HASLO=nowe") {
		t.Fatalf(".env: %s %+v", j.Result, j.Queue[0].Log)
	}
	// brakujący obraz: nic się nie zmienia
	f = rd()
	was = f.Text
	e = ed(f)
	e.Text = strings.Replace(was, "image: bb:1", "image: 127.0.0.1:1/nie/ma:1", 1)
	_ = a.StackApply(e)
	if j := doneJob(t, a); j.Ok || j.Queue[0].Failed || rd().Text != was || sh("docker inspect -f '{{.State.Status}}' st-web") != "running" {
		t.Fatalf("obraz: %s", j.Result)
	}
	// ponowne zastosowanie bez zmian nie tworzy wersji
	n := len(rd().Vers)
	if err := a.StackApply(ed(rd())); err != nil {
		t.Fatal(err)
	}
	if j := doneJob(t, a); !j.Ok || len(rd().Vers) != n || n > 5 {
		t.Fatal("ponownie:", j.Result, n)
	}
}
