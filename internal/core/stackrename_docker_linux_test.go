package core

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestStackRenameRealDocker(t *testing.T) {
	a, sh, _ := dockEnv(t)
	t.Setenv("BALDUR_TRIES", "14")
	const T, D = "host:root@pve", "/tmp/baldur-nazwa"
	clean := func() {
		sh("docker rm -fv rn-obcy; for p in rnstary rnnowy; do for i in $(docker ps -aq --filter label=com.docker.compose.project=$p); do docker rm -fv $i; done; docker network rm ${p}_default; docker volume rm ${p}_dane; rm -rf /root/.baldur/stacks/$p; done; rm -rf /tmp/baldur-nazwa /root/.baldur/stacks/rnstary.dawne*")
	}
	clean()
	defer clean()
	yml := "services:\n  web:\n    image: bb:1\n    command: sleep 9999\n    stop_grace_period: 0s\n    volumes:\n      - dane:/dane\n      - /anonim\n      - ./obok:/obok\n    environment:\n      A: ${A}\n  stala:\n    image: bb:1\n    container_name: rn-stala\n    command: sh -c 'test ! -e /dane/zepsute && sleep 9999'\n    stop_grace_period: 0s\n    restart: \"no\"\n    volumes: [dane:/dane]\nvolumes:\n  dane:\n"
	_ = os.MkdirAll(D+"/rnstary/obok", 0o755)
	_ = os.WriteFile(D+"/rnstary/compose.yaml", []byte(yml), 0o640)
	_ = os.WriteFile(D+"/rnstary/.env", []byte("A=jeden\nCOMPOSE_PROJECT_NAME=rnstary\n"), 0o600)
	if o := sh("cd " + D + "/rnstary && docker compose up -d"); !strings.Contains(o, "Started") {
		t.Fatal(o)
	}
	sh("docker exec rnstary-web-1 sh -c 'echo wazne > /dane/p; echo anon > /anonim/p; echo obok > /obok/p'")
	ren := func(from, to string) *Job {
		t.Helper()
		if err := a.StackRename(StackEdit{Target: T, Proj: from, New: to}); err != nil {
			t.Fatal(err)
		}
		for range 900 { // nieudana próba czeka na usługi i wraca, więc trwa dłużej niż doneJob
			time.Sleep(100 * time.Millisecond)
			a.mu.Lock()
			j := a.job
			run := j == nil || j.Running
			a.mu.Unlock()
			if !run {
				return j
			}
		}
		t.Fatal("zadanie się nie kończy")
		return nil
	}
	data := func(c string) string { return sh("docker exec " + c + " cat /dane/p /anonim/p /obok/p") }
	left := func(p string) string {
		return sh("docker ps -aq --filter label=com.docker.compose.project=" + p + "; docker network ls -q --filter label=com.docker.compose.project=" + p)
	}

	// ktoś obcy w sieci stacka: odmowa, nic się nie zmienia
	id := sh("docker inspect -f '{{.Id}}' rnstary-web-1")
	sh("docker run -d --name rn-obcy --network rnstary_default bb:1 sleep 9999")
	if j := ren("rnstary", "rnnowy"); j.Ok || !strings.Contains(j.Result, "rn-obcy") || sh("docker inspect -f '{{.Id}}' rnstary-web-1") != id {
		t.Fatalf("obcy: %+v", j)
	}
	sh("docker rm -f rn-obcy")

	// nowe kontenery nie wstają: wraca dawny stack z danymi
	sh("docker exec rnstary-web-1 sh -c 'echo > /dane/zepsute'")
	if j := ren("rnstary", "rnnowy"); j.Ok || !strings.Contains(j.Result, "dawn") {
		t.Fatalf("zepsute: %+v", j)
	}
	if data("rnstary-web-1") != "wazne\nanon\nobok" || left("rnnowy") != "" || sh("cat "+D+"/rnstary/compose.yaml") != strings.TrimSpace(yml) {
		t.Fatalf("powrót: %q %q", data("rnstary-web-1"), left("rnnowy"))
	}
	if o := sh("docker ps -a --format '{{.Names}}' | grep -E 'rn' | sort | tr '\\n' ' '"); o != "rn-stala rnstary-web-1" {
		t.Fatalf("po powrocie: %q", o)
	}
	sh("rm -f $(docker volume inspect -f '{{.Mountpoint}}' rnstary_dane)/zepsute; docker start rn-stala")

	j := ren("rnstary", "rnnowy")
	if !j.Ok {
		t.Fatalf("%+v %v", j, j.Queue[0].Log)
	}
	if data("rnnowy-web-1") != "wazne\nanon\nobok" || left("rnstary") != "" {
		t.Fatalf("po zmianie: %q %q %v", data("rnnowy-web-1"), left("rnstary"), j.Queue[0].Log)
	}
	if o := sh("docker inspect -f '{{range .Mounts}}{{println .Name .Source}}{{end}}' rnnowy-web-1"); !strings.Contains(o, "rnstary_dane") || !strings.Contains(o, D+"/rnnowy/obok") {
		t.Fatal(o)
	}
	if o := sh("cd " + D + "/rnnowy && cat .env compose.yaml && stat -c %a .env compose.yaml && docker compose up -d 2>&1"); !strings.Contains(o, "PROJECT_NAME=rnnowy") || !strings.Contains(o, "name: rnstary_dane") || !strings.Contains(o, "600\n640") || strings.Contains(o, "Created") || strings.Contains(o, "Recreate") {
		t.Fatal(o)
	}
	// edycja po zmianie nazwy działa, a zajęta nazwa jest odrzucana
	f, err := a.StackRead(T, "rnnowy")
	if err != nil || f.Why != "" || len(f.Vers) != 0 {
		t.Fatalf("%v %+v", err, f)
	}
	// zatrzymany stack dostaje nową nazwę i zostaje zatrzymany; z powrotem pod dawną
	sh("docker stop rnnowy-web-1 rn-stala")
	if j := ren("rnnowy", "rnstary"); !j.Ok {
		if !strings.Contains(j.Result, "wolumeny po stacku") {
			t.Fatalf("%+v", j)
		}
	} else {
		t.Fatal("dawna nazwa ma wolumeny, więc miała być odmowa")
	}
	if j := ren("rnnowy", "rntrzeci"); !j.Ok || sh("docker ps -q --filter label=com.docker.compose.project=rntrzeci") != "" || left("rnnowy") != "" {
		t.Fatalf("zatrzymany: %+v %v", j, j.Queue[0].Log)
	}
	sh("docker start rntrzeci-web-1")
	if o := data("rntrzeci-web-1"); o != "wazne\nanon\nobok" {
		t.Fatal(o)
	}
	sh("cd " + D + "/rntrzeci && docker compose down -v; docker volume rm rnstary_dane")
}
