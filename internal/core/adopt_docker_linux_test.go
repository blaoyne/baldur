package core

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func dockEnv(t *testing.T) (a *App, sh func(string) string, job func(StackEdit) *Job) {
	t.Helper()
	if os.Getenv("BALDUR_DOCKER") == "" {
		t.Skip("bez Dockera")
	}
	t.Setenv("BALDUR_WAIT", "1")
	sh = func(c string) string {
		b, _ := exec.Command("sh", "-c", c).CombinedOutput()
		return strings.TrimSpace(string(b))
	}
	a = testApp(t, &localRun{})
	job = func(e StackEdit) *Job {
		t.Helper()
		if err := a.StackApply(e); err != nil {
			t.Fatal(err)
		}
		return doneJob(t, a)
	}
	return a, sh, job
}

func TestAdoptContainerRealDocker(t *testing.T) {
	a, sh, job := dockEnv(t)
	const T = "host:root@pve"
	clean := func() {
		sh("docker rm -fv pr-Pelny.1 pr-Pelny.1-stary pr-zly pr-zly-stary pr-host pr-host-stary; docker network rm pr-siec; docker volume rm pr_dane; rm -rf /opt/stacks/pr-* /tmp/pr\\ dane; rm -rf /root/.baldur/stacks/pr-*")
	}
	clean()
	defer clean()
	sh("mkdir -p '/tmp/pr dane'; docker network create --subnet 172.31.77.0/24 pr-siec")
	if o := sh(`docker run -d --name pr-Pelny.1 --restart unless-stopped -p 127.0.0.1:18080:80 -p 18053:53/udp -p 81 \
 -v pr_dane:/dane -v /anonim -v '/tmp/pr dane:/kat z odstepem:ro' --tmpfs /tm:size=5m \
 -e 'HASLO=a$b"c'"'"'d #x: y' -e PUSTE= -e TAK=yes -e LICZBA=0123 --label 'opis=Test: "x" $y' \
 --network pr-siec --ip 172.31.77.9 --network-alias innanazwa --add-host pve:10.0.0.1 --dns 9.9.9.9 --hostname moj-host \
 --cap-add NET_ADMIN --cap-drop MKNOD --sysctl net.ipv4.ip_forward=1 --ulimit nofile=2000:4000 --memory 64m --cpus 0.5 --shm-size 80m --pids-limit 50 \
 --log-opt max-size=5m --log-opt max-file=2 --health-cmd 'true || exit 1' --health-interval 2s --health-retries 2 --stop-timeout 1 --init -t -w /dane \
 --device /dev/null:/dev/mojnull --security-opt no-new-privileges --group-add 27 --oom-score-adj 100 --entrypoint sh bb:1 -c 'echo $HASLO; sleep 9999'`); len(o) != 64 {
		t.Fatal(o)
	}
	sh("docker exec pr-Pelny.1 sh -c 'echo wazne > /dane/plik; echo anon > /anonim/plik'")
	f, err := a.AdoptRead(T, "ct", "pr-Pelny.1")
	if err != nil {
		t.Fatal(err)
	}
	t.Log("\n" + f.Text)
	if f.Name != "pr-pelny-1" || f.Dir != "/opt/stacks" || len(f.Notes) != 0 {
		t.Fatalf("%+v", f)
	}
	e := StackEdit{Target: T, Adopt: "ct", Old: "pr-Pelny.1", Proj: f.Name, Text: f.Text, Sum: f.Sum}
	p, err := a.StackCheck(e)
	if err != nil || p.Err != "" || len(p.Diff) != 0 || len(p.Cts) != 1 || p.Cts[0].What != "recreate" {
		t.Fatalf("%v %+v", err, p)
	}
	was := sh("docker inspect -f '{{.Id}}' pr-Pelny.1")
	j := job(e)
	if !j.Ok {
		t.Fatalf("%s\n%s", j.Result, strings.Join(j.Queue[0].Log, "\n"))
	}
	if x := sh("docker inspect -f '{{.Id}}' pr-Pelny.1"); x == was {
		t.Fatal("ten sam kontener")
	}
	if x := sh("docker exec pr-Pelny.1 sh -c 'cat /dane/plik /anonim/plik; echo \"$HASLO|$TAK|$LICZBA\"; hostname'"); x != "wazne\nanon\na$b\"c'd #x: y|yes|0123\nmoj-host" {
		t.Fatalf("%q", x)
	}
	if x := sh("docker ps -a --format '{{.Names}}' | grep stary"); x != "" {
		t.Fatal(x)
	}
	// odtąd to zwykły stack
	ap, _ := a.Apps(T)
	if i := slices.IndexFunc(ap.Stacks, func(s AppStack) bool { return s.Name == "pr-pelny-1" }); i < 0 || ap.Stacks[i].Why != "" || ap.Stacks[i].Dir != "/opt/stacks/pr-pelny-1" {
		t.Fatalf("%+v", ap.Stacks)
	}
	r, err := a.StackRead(T, "pr-pelny-1")
	if err != nil || r.Text != f.Text {
		t.Fatal(err, r)
	}
	if p, err := a.StackCheck(StackEdit{Target: T, Proj: "pr-pelny-1", Text: r.Text, Sum: r.Sum}); err != nil || p.Cts[0].What != "same" {
		t.Fatalf("%v %+v", err, p)
	}
	if _, err := a.AdoptRead(T, "ct", "pr-Pelny.1"); err == nil {
		t.Fatal("przejęty drugi raz")
	}

	// nowy nie wstaje: wraca stary, bez śladu po próbie
	sh("docker run -d --name pr-zly --restart always --stop-timeout 1 bb:1 sh -c 'mkdir -p /app/conf; echo x > /app/conf/wazne.txt; sleep 9999'; sleep 1")
	was = sh("docker inspect -f '{{.Id}}' pr-zly")
	f, err = a.AdoptRead(T, "ct", "pr-zly")
	if err != nil || len(f.Notes) != 2 || !strings.Contains(f.Notes[0], "/app/conf/wazne.txt") {
		t.Fatalf("%v %+v", err, f)
	}
	e = StackEdit{Target: T, Adopt: "ct", Old: "pr-zly", Proj: "pr-zly", Text: strings.Replace(f.Text, "sleep 9999", "exit 3", 1), Sum: f.Sum}
	j = job(e)
	if j.Ok || !strings.Contains(j.Result, "stary kontener działa znowu") || j.Queue[0].Failed {
		t.Fatal(j.Result, j.Queue[0].Log)
	}
	if x := sh("docker inspect -f '{{.Id}} {{.State.Running}} {{.HostConfig.RestartPolicy.Name}}' pr-zly; ls -d /opt/stacks/pr-zly; docker ps -a --format '{{.Names}}' | grep pr-zly"); !strings.HasPrefix(x, was+" true always") || strings.HasSuffix(x, "-stary") || !strings.Contains(x, "No such file") {
		t.Fatal(x)
	}
	// a poprawny plik: stary zostaje obok, bo miał w sobie dane
	e.Text = f.Text
	if j = job(e); !j.Ok || sh("docker inspect -f '{{.State.Running}} {{.HostConfig.RestartPolicy.Name}}' pr-zly-stary") != "false no" {
		t.Fatal(j.Result, j.Queue[0].Log)
	}
	// katalog zajęty, zła nazwa usługi, sieć hosta
	sh("docker run -d --name pr-host --network host --stop-timeout 1 bb:1 sleep 9999")
	f, err = a.AdoptRead(T, "ct", "pr-host")
	if err != nil || !strings.Contains(f.Text, "network_mode: \"host\"") {
		t.Fatal(err, f)
	}
	if _, err := a.StackCheck(StackEdit{Target: T, Adopt: "ct", Old: "pr-host", Proj: "pr-zly", Text: f.Text, Sum: f.Sum}); err == nil {
		t.Fatal("zajęta nazwa przeszła")
	}
	if p, err := a.StackCheck(StackEdit{Target: T, Adopt: "ct", Old: "pr-host", Proj: "pr-host", Text: strings.Replace(f.Text, "pr-host\n", "cos\n", 2), Sum: f.Sum}); err != nil || p.Err == "" {
		t.Fatal("brak container_name przeszedł", err)
	}
	sh("docker stop pr-host")
	if j = job(StackEdit{Target: T, Adopt: "ct", Old: "pr-host", Proj: "pr-host", Text: f.Text, Sum: f.Sum}); !j.Ok || sh("docker inspect -f '{{.State.Status}}' pr-host") != "created" {
		t.Fatal(j.Result, j.Queue[0].Log)
	}
}

func TestAdoptPortainerRealDocker(t *testing.T) {
	a, sh, job := dockEnv(t)
	const T = "host:root@pve"
	clean := func() {
		sh("docker rm -fv pt-web pt-db pt-portainer; docker network rm ptstos_default; docker volume rm ptstos_dane pt_portainer; rm -rf /opt/stacks/ptstos /data/compose/77 /root/.baldur/stacks/ptstos")
	}
	clean()
	defer clean()
	yml := `version: '3'
services:
  web:
    image: ${OBRAZ}:1
    container_name: pt-web
    command: sleep 9999
    stop_grace_period: 0s
    environment:
      - HASLO=${HASLO}
      - TRYB=${TRYB:-zwykly}
      - PRE=x-${CZESC}-y
    volumes:
      - dane:/dane
      - ./lokalne:/lokalne
      - ${KAT}:/kat:ro
    ports:
      - "18099:80"
  db:
    image: bb:1
    container_name: pt-db
    command: sleep 9999
    stop_grace_period: 0s
    env_file:
      - stack.env
volumes:
  dane: {}
`
	sh("mkdir -p /data/compose/77/lokalne; docker volume create pt_portainer")
	_ = os.WriteFile("/data/compose/77/docker-compose.yml", []byte(yml), 0o644)
	_ = os.WriteFile("/data/compose/77/stack.env", []byte("ZPLIKU=1\n"), 0o644)
	if o := sh("cd /data/compose/77 && OBRAZ=bb HASLO='ta jne$1' CZESC=q KAT=/tmp docker compose -p ptstos up -d"); !strings.Contains(o, "Started") {
		t.Fatal(o)
	}
	// Portainer trzyma pliki w swoim wolumenie; na hoście tej ścieżki nie ma
	sh("m=$(docker volume inspect -f '{{.Mountpoint}}' pt_portainer); mkdir -p $m/compose/77; mv /data/compose/77/docker-compose.yml /data/compose/77/stack.env $m/compose/77/; echo l > /data/compose/77/lokalne/l; docker exec pt-web sh -c 'echo wazne > /dane/plik'")
	if _, err := a.AdoptRead(T, "stack", "ptstos"); err != nil && !strings.Contains(err.Error(), "Portainera") {
		t.Fatal(err)
	}
	sh("docker run -d --name pt-portainer -v pt_portainer:/data bb:1 sleep 9999")
	f, err := a.AdoptRead(T, "stack", "ptstos")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("\n%s\n--- .env\n%s\n--- %q", f.Text, f.Env, f.Notes)
	if f.Dir != "/opt/stacks/ptstos" || !strings.Contains(f.Text, "- /data/compose/77/lokalne:/lokalne") || !strings.Contains(f.Text, "- .env") || !strings.Contains(f.Env, "HASLO='ta jne$1'") || !strings.Contains(f.Env, "CZESC=q") || !strings.Contains(f.Env, "OBRAZ=bb") || !strings.Contains(f.Env, "KAT=/tmp") || strings.Contains(f.Env, "TRYB") {
		t.Fatal("zmienne")
	}
	e := StackEdit{Target: T, Adopt: "stack", Proj: "ptstos", Text: f.Text, Sum: f.Sum, HasEnv: f.HasEnv, Env: f.Env, EnvSum: f.EnvSum}
	p, err := a.StackCheck(e)
	if err != nil || p.Err != "" || len(p.Diff) != 4 || strings.Count(strings.Join(p.Diff, ""), "pt-db: nowa zmienna") != 4 || len(p.Cts) != 2 { // „db” czyta cały .env, więc dostaje też odtworzone zmienne
		t.Fatalf("%v %+v", err, p)
	}
	// brak zmiennej i zgubiony katalog mają być widoczne przed zmianą
	x := e
	x.Env = strings.Replace(x.Env, "HASLO=", "INNE=", 1)
	x.Text = strings.Replace(x.Text, "/data/compose/77/lokalne", "./lokalne", 1)
	if p, _ = a.StackCheck(x); !slices.Contains(p.Diff, "pt-web: inna wartość zmiennej HASLO") || !slices.Contains(p.Diff, "pt-web: inne podpięcie /lokalne (/data/compose/77/lokalne → /opt/stacks/ptstos/lokalne)") || strings.Contains(strings.Join(p.Diff, ""), "ta jne") {
		t.Fatalf("%+v", p)
	}
	j := job(e)
	if !j.Ok {
		t.Fatal(j.Result, strings.Join(j.Queue[0].Log, "\n"))
	}
	if x := sh("docker exec pt-web sh -c 'cat /dane/plik /lokalne/l; echo \"$HASLO|$TRYB|$PRE\"'; docker exec pt-db sh -c 'echo $ZPLIKU'"); x != "wazne\nl\nta jne$1|zwykly|x-q-y\n1" {
		t.Fatalf("%q", x)
	}
	r, err := a.StackRead(T, "ptstos")
	if err != nil || r.Why != "" || r.Dir != "/opt/stacks/ptstos" || r.Env != f.Env {
		t.Fatalf("%v %+v", err, r)
	}
	if p, err := a.StackCheck(StackEdit{Target: T, Proj: "ptstos", Text: r.Text, Sum: r.Sum, HasEnv: true, Env: r.Env, EnvSum: r.EnvSum}); err != nil || p.Cts[0].What != "same" {
		t.Fatalf("%v %+v", err, p)
	}
}

func TestRemoveRealDocker(t *testing.T) {
	a, sh, _ := dockEnv(t)
	const T = "host:root@pve"
	d := t.TempDir()
	clean := func() {
		sh("docker rm -fv us-a us-b us-c; docker network rm usstos_default; docker volume rm us_dane usstos_dane")
	}
	clean()
	defer clean()
	_ = os.WriteFile(d+"/compose.yaml", []byte("services:\n  a:\n    image: bb:1\n    container_name: us-a\n    command: sleep 9999\n    stop_grace_period: 0s\n    volumes: [dane:/d]\n  b:\n    image: bb:1\n    container_name: us-b\n    command: sleep 9999\n    stop_grace_period: 0s\nvolumes:\n  dane: {}\n"), 0o600)
	sh("cd " + d + " && docker compose -p usstos up -d; docker run -d --name us-c -v us_dane:/d --stop-timeout 0 bb:1 sleep 9999")
	if _, err := a.DockCtl(T, "us-c", "rm"); err == nil {
		t.Fatal("skasowany działający kontener")
	}
	if _, err := a.StackCtl(T, "usstos", "rm"); err == nil {
		t.Fatal("skasowany działający stack")
	}
	for _, x := range []string{"stop", "rm"} {
		if _, err := a.DockCtl(T, "us-c", x); err != nil {
			t.Fatal(x, err)
		}
		if _, err := a.StackCtl(T, "usstos", x); err != nil {
			t.Fatal(x, err)
		}
	}
	if x := sh("docker ps -aq --filter name=us-; docker network ls -q --filter name=usstos; docker volume ls -q | grep us | sort; ls " + d); x != "us_dane\nusstos_dane\ncompose.yaml" {
		t.Fatal(x)
	}
}
