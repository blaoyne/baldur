package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// Przejmowanie w trybie pokazowym: „old_test” (kontener bez compose) i „tools” (stack z Portainera).

var reDemoOld = regexp.MustCompile(`(?m)^O='([^']*)'`)

const demoToolsYml = "services:\n  uptime-kuma:\n    image: louislam/uptime-kuma:2\n    container_name: uptime-kuma\n    volumes:\n      - ./kuma:/app/data\n    ports:\n      - \"3001:3001\"\n    environment:\n      TOKEN: ${TOKEN}\n    restart: unless-stopped\n\n  dozzle:\n    image: amir20/dozzle:latest\n    container_name: dozzle\n    volumes:\n      - /var/run/docker.sock:/var/run/docker.sock:ro\n    ports:\n      - \"8080:8080\"\n    restart: unless-stopped\n"

func demoInspect(name, svc, img string, env []string, port string, mounts ...[2]string) map[string]any {
	ms := []any{}
	for _, m := range mounts {
		ms = append(ms, map[string]any{"Type": "bind", "Source": m[0], "Destination": m[1], "RW": !strings.HasSuffix(m[1], ".sock"), "Propagation": "rprivate"})
	}
	lab := map[string]string{}
	if svc != "" {
		lab["com.docker.compose.service"] = svc
	}
	return map[string]any{"Id": "aa" + name, "Name": "/" + name, "Image": "sha256:1", "Config": map[string]any{"Image": img, "Env": env, "Labels": lab}, "Mounts": ms,
		"HostConfig": map[string]any{"NetworkMode": "bridge", "RestartPolicy": map[string]any{"Name": "unless-stopped"}, "PortBindings": map[string]any{port + "/tcp": []any{map[string]string{"HostPort": map[string]string{"80": "8085"}[port] + map[bool]string{true: "", false: port}[port == "80"]}}}}}
}

var reDemoNew = regexp.MustCompile(`(?m)^N='?([a-z0-9_-]+)'?$`)

// demoRename – zmiana nazwy stacka w trybie pokazowym
func demoRename(step, p, script string, say func(ms int, l ...string)) {
	enc := func(k, v string) string { return k + " " + base64.StdEncoding.EncodeToString([]byte(v)) }
	n := ""
	if m := reDemoNew.FindStringSubmatch(script); m != nil {
		n = m[1]
	}
	switch step {
	case "rename-read":
		f := demoStacks[p]
		if f == nil {
			say(600, "@e nie ma już takiego stacka")
			return
		}
		say(900, "@nd /opt/"+n, enc("@c", f.text), "@env", enc("@v", f.env), enc("@j", "{}"), "@end")
	case "rename-check":
		say(700, enc("@j", "{}"), "@end")
	case "rename-go":
		say(900, "@@ Zatrzymanie stacka", " Container "+p+" Stopped")
		say(700, "@@ Zapis plików")
		say(900, "@@ Nowe kontenery", " Container "+n+" Created")
		say(900, "@@ Uruchomienie", " Container "+n+" Started")
		say(1500, "@@ Sprawdzenie, czy usługi działają")
		demoStacks[n] = demoStacks[p]
		delete(demoStacks, p)
		for k, x := range demoStackBy {
			if x[0] == p {
				demoStackBy[k] = [3]string{n, strings.Replace(x[1], "/"+p+"/", "/"+n+"/", 1), x[2]}
			}
		}
		say(900, "katalog: /opt/"+n, "@ok")
	}
}

func demoAdopt(step, p, script, text, env string, say func(ms int, l ...string)) {
	enc := func(k string, v any) string {
		b, ok := v.([]byte)
		if !ok {
			b, _ = json.Marshal(v)
		}
		return k + " " + base64.StdEncoding.EncodeToString(b)
	}
	old := ""
	if m := reDemoOld.FindStringSubmatch(script); m != nil {
		old = m[1]
	}
	stack := strings.Contains(script, "ten stack nie jest z Portainera")
	cts := []any{demoInspect(old, "", "nginx:latest", []string{"TZ=Europe/Berlin", "PATH=/bin"}, "80", [2]string{"/srv/www", "/usr/share/nginx/html"})}
	if stack {
		cts = []any{demoInspect("uptime-kuma", "uptime-kuma", "louislam/uptime-kuma:2", []string{"TOKEN=example", "PATH=/bin"}, "3001", [2]string{"/data/compose/3/kuma", "/app/data"}),
			demoInspect("dozzle", "dozzle", "amir20/dozzle:latest", []string{"PATH=/bin"}, "8080", [2]string{"/var/run/docker.sock", "/var/run/docker.sock"})}
	}
	img := []any{map[string]any{"Id": "sha256:1", "Config": map[string]any{"Env": []string{"PATH=/bin"}}}}
	switch step {
	case "adopt-read":
		say(900)
		if stack {
			say(0, "@d /opt/stacks/"+p, "@old /data/compose/3", enc("@c", []byte(demoToolsYml)), enc("@u", []byte(`{"services":{"uptime-kuma":{"image":"louislam/uptime-kuma:2","environment":{"TOKEN":"${TOKEN}"}}}}`)))
		} else {
			say(0, "@d /opt/stacks", "@in /etc/nginx/conf.d/default.conf")
		}
		say(0, enc("@o", cts), enc("@m", img), "@end")
	case "adopt-check":
		if !strings.Contains(text, "services:") {
			say(700, "@x yaml: line 1: mapping values are not allowed in this context", "@bad")
			return
		}
		cfg := `{"services":{"old_test":{"image":"nginx:latest","container_name":"old_test","environment":{"TZ":"Europe/Berlin"},"volumes":[{"type":"bind","source":"/srv/www","target":"/usr/share/nginx/html"}],"ports":[{"target":80,"published":"8085"}]}}}`
		if stack {
			tok := `"example"`
			if !strings.Contains(env, "TOKEN=example") {
				tok = `""`
			}
			cfg = fmt.Sprintf(`{"services":{"uptime-kuma":{"image":"louislam/uptime-kuma:2","container_name":"uptime-kuma","environment":{"TOKEN":%s},"volumes":[{"type":"bind","source":"/data/compose/3/kuma","target":"/app/data"}],"ports":[{"target":3001,"published":"3001"}]},"dozzle":{"image":"amir20/dozzle:latest","container_name":"dozzle","volumes":[{"type":"bind","source":"/var/run/docker.sock","target":"/var/run/docker.sock","read_only":true}],"ports":[{"target":8080,"published":"8080"}]}}}`, tok)
		}
		say(900, enc("@j", []byte(cfg)), enc("@o", cts), enc("@m", img), "@end")
	case "adopt-pull":
		say(800, "@@ Pobranie brakujących obrazów", "@ok")
	case "adopt-create":
		say(900, "@@ Nowy kontener obok starego", enc("@o", cts[0]), enc("@n", cts[0]), "@ok")
	case "adopt-undo":
		say(300, "@ok")
	case "adopt-switch", "adopt-stack":
		if step == "adopt-switch" {
			say(700, "@@ Zatrzymanie starego")
			demoStackBy[old] = [3]string{p, "/opt/stacks/" + p + "/compose.yaml", "nginx:latest"}
		} else {
			say(700, "@@ Zapis plików")
			for _, n := range []string{"uptime-kuma", "dozzle"} {
				x := demoStackBy[n]
				demoStackBy[n] = [3]string{p, "/opt/stacks/" + p + "/compose.yaml", x[2]}
			}
		}
		demoStacks[p] = &demoFiles{text, env}
		say(900, "@@ Uruchomienie", " Container "+p+" Started")
		say(1500, "@@ Sprawdzenie, czy usługi działają")
		if step == "adopt-switch" {
			say(1200, "@ok", "stary kontener został, zatrzymany: "+old+"-stary")
		} else {
			say(1200, "@ok")
		}
	}
}
