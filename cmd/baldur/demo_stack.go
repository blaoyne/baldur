package main

import (
	"context"
	"encoding/base64"
	"regexp"
	"strings"
	"time"
)

// Stacki w trybie pokazowym: pliki trzymane w pamięci, „databse” w compose udaje usługę, która nie wstaje.

var demoStackBy = map[string][3]string{ // kontener → projekt, plik, obraz
	"immich_server":           {"immich", "/opt/immich/docker-compose.yml", "ghcr.io/immich-app/immich-server:release"},
	"immich_machine_learning": {"immich", "/opt/immich/docker-compose.yml", "ghcr.io/immich-app/immich-machine-learning:release"},
	"immich_postgres":         {"immich", "/opt/immich/docker-compose.yml", "ghcr.io/immich-app/postgres:14"},
	"immich_redis":            {"immich", "/opt/immich/docker-compose.yml", "docker.io/valkey/valkey:8"},
	"metube":                  {"metube", "/opt/metube/compose.yaml", "ghcr.io/alexta69/metube:latest"},
	"old_test":                {"", "", "nginx:latest"},
	"uptime-kuma":             {"tools", "/data/compose/3/docker-compose.yml", "louislam/uptime-kuma:2"},
	"dozzle":                  {"tools", "/data/compose/3/docker-compose.yml", "amir20/dozzle:latest"},
}

func demoStackOf(name string) string {
	x := demoStackBy[name]
	if x[0] == "" {
		return "|" + x[2] + "||||"
	}
	return "|" + x[2] + "|" + x[0] + "|" + x[1][:strings.LastIndex(x[1], "/")] + "|" + x[1] + "|"
}

type demoFiles struct{ text, env string }

var (
	demoStacks = map[string]*demoFiles{
		"immich": {"name: immich\n\nservices:\n  immich-server:\n    container_name: immich_server\n    image: ghcr.io/immich-app/immich-server:${IMMICH_VERSION:-release}\n    volumes:\n      - ${UPLOAD_LOCATION}:/data\n      - /etc/localtime:/etc/localtime:ro\n    env_file:\n      - .env\n    ports:\n      - \"2283:2283\"\n    depends_on:\n      - redis\n      - database\n    restart: always\n\n  immich-machine-learning:\n    container_name: immich_machine_learning\n    image: ghcr.io/immich-app/immich-machine-learning:${IMMICH_VERSION:-release}\n    restart: always\n\n  redis:\n    container_name: immich_redis\n    image: docker.io/valkey/valkey:8\n    restart: always\n\n  database:\n    container_name: immich_postgres\n    image: ghcr.io/immich-app/postgres:14\n    environment:\n      POSTGRES_PASSWORD: ${DB_PASSWORD}\n      POSTGRES_USER: ${DB_USERNAME}\n      POSTGRES_INITDB_ARGS: \"--data-checksums\"\n    volumes:\n      - ${DB_DATA_LOCATION}:/var/lib/postgresql/data\n    restart: always\n",
			"UPLOAD_LOCATION=./library\nDB_DATA_LOCATION=./postgres\nTZ=Europe/Berlin\nIMMICH_VERSION=v2\nDB_PASSWORD=example-password\nDB_USERNAME=postgres\n"},
		"metube": {"services:\n  metube:\n    image: ghcr.io/alexta69/metube:latest\n    container_name: metube\n    ports:\n      - \"8081:8081\"\n    volumes:\n      - ./downloads:/downloads\n    restart: unless-stopped\n", ""},
	}
	demoStackVers = map[string][]*demoFiles{"immich": {{"name: immich\n", ""}, {"name: immich\n", ""}}}
	reDemoProj    = regexp.MustCompile(`(?m)^P=\'([a-z0-9_-]+)\'`)
	reDemoFn      = regexp.MustCompile(`(?s)(newc|newe)\(\) \{ cat <<\'BALDUR\'\n(.*?)BALDUR`)
	reDemoSvc     = regexp.MustCompile(`(?m)^  ([a-z0-9-]+):\s*$`)
)

func (d *demo) stack(ctx context.Context, script string, say func(ms int, l ...string)) bool {
	if !strings.HasPrefix(script, "# stack:") {
		return false
	}
	step, _, _ := strings.Cut(strings.TrimPrefix(script, "# stack:"), "\n")
	p := ""
	if m := reDemoProj.FindStringSubmatch(script); m != nil {
		p = m[1]
	}
	d.mu.Lock()
	f := demoStacks[p]
	vers := len(demoStackVers[p])
	d.mu.Unlock()
	n := map[string]string{}
	for _, m := range reDemoFn.FindAllStringSubmatch(script, -1) {
		b, _ := base64.StdEncoding.DecodeString(strings.ReplaceAll(m[2], "\n", ""))
		n[m[1]] = string(b)
	}
	if strings.HasPrefix(step, "adopt-") {
		demoAdopt(step, p, script, n["newc"], n["newe"], say)
		return true
	}
	if strings.HasPrefix(step, "rename-") {
		demoRename(step, p, script, say)
		return true
	}
	if step == "tail" {
		say(300, "Initializing Immich", "Error: getaddrinfo ENOTFOUND databse", "worker exited with code 1", "Initializing Immich", "Error: getaddrinfo ENOTFOUND databse", "worker exited with code 1")
		return true
	}
	if step == "ctl" {
		say(1500, "@ok")
		return true
	}
	if f == nil {
		say(300, "@e nie ma już takiego stacka")
		return true
	}
	b64 := func(k, s string) string { return k + " " + base64.StdEncoding.EncodeToString([]byte(s)) }
	switch step {
	case "read":
		file := "/opt/stacks/" + p + "/compose.yaml"
		for _, x := range demoStackBy {
			if x[0] == p {
				file = x[1]
			}
		}
		say(700, "@w ", "@d "+file[:strings.LastIndex(file, "/")], "@f "+file, "@n "+file[:strings.LastIndex(file, "/")]+"/.env", b64("@c", f.text))
		if f.env != "" {
			say(0, "@env", b64("@v", f.env))
		}
		for i := 0; i < vers; i++ {
			say(0, "@ver "+time.Now().Add(-time.Duration(i*200+3)*time.Hour).Format("20060102150405")+" "+map[bool]string{true: "1", false: "0"}[i == 0])
		}
		say(0, "@end")
	case "check":
		if strings.Contains(n["newc"], "\t") || !strings.Contains(n["newc"], "services:") {
			say(900, "@x yaml: line 4, column 2: found character that cannot start any token", "@bad")
			return true
		}
		names := map[string]string{"immich-server": "immich_server", "immich-machine-learning": "immich_machine_learning", "redis": "immich_redis", "database": "immich_postgres", "metube": "metube"}
		part := func(s, svc string) string {
			_, s, _ = strings.Cut(s, "\n  "+svc+":")
			if i := reDemoSvc.FindStringIndex(s); i != nil {
				s = s[:i[0]]
			}
			return strings.TrimSpace(s)
		}
		say(1100)
		for _, m := range reDemoSvc.FindAllStringSubmatch(n["newc"], -1) {
			h := "stary"
			if part(n["newc"], m[1]) != part(f.text, m[1]) || n["newe"] != f.env && strings.Contains(part(n["newc"], m[1]), "env_file") {
				h = "nowy"
			}
			say(0, "@h "+m[1]+" "+h, "@a "+m[1])
		}
		for _, m := range reDemoSvc.FindAllStringSubmatch(f.text, -1) {
			say(0, "@r "+m[1]+"|"+names[m[1]]+"|stary|obraz")
		}
		say(0, "@j "+base64.StdEncoding.EncodeToString([]byte(`{"services":{}}`)), "@end")
	case "pull":
		say(1200, "@@ Pobranie brakujących obrazów", "@ok")
	case "apply", "restore":
		d.mu.Lock()
		if step == "apply" {
			demoStackVers[p] = append([]*demoFiles{{f.text, f.env}}, demoStackVers[p]...)
			demoStacks[p] = &demoFiles{n["newc"], n["newe"]}
		} else if vers > 0 {
			demoStacks[p] = demoStackVers[p][0]
			if vers > 5 {
				demoStackVers[p] = demoStackVers[p][:5]
			}
		}
		bad := step == "apply" && strings.Contains(n["newc"], "databse")
		d.mu.Unlock()
		say(700, "@@ Zapis plików")
		say(900, "@@ Uruchomienie", "Container immich_redis  Running", "Container immich_postgres  Running", "Container immich_server  Recreated", "Container immich_server  Started")
		say(2500, "@@ Sprawdzenie, czy usługi działają")
		if bad {
			say(1500, "@fail immich_server", "@e nie działa: immich_server")
			return true
		}
		say(1500, "@ok")
	}
	return true
}
