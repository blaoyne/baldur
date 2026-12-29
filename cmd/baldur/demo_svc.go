package main

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/blaoyne/baldur/internal/core"
)

const demoServices = `films.example.com http://media:8096
photos.example.com http://media:2283
git.example.com http://git:3000
www.example.com http://web
stats.example.com http://docker:3001
home.example.com homeassistant
proxy.example.com proxy`

// demoProbe – udawane odpowiedzi: „stats” nie działa, wspólny certyfikat kończy się za 19 dni
func demoProbe(u string) core.Svc {
	time.Sleep(time.Duration(120+len(u)*7) * time.Millisecond)
	s := core.Svc{URL: u, At: time.Now().Unix(), OK: true, Code: 200, Ms: int64(8 + len(u)%17), CertCN: "*.example.com", CertFP: "demo", CertEnd: time.Now().Add(19*24*time.Hour + 5*time.Hour).Unix()}
	if strings.Contains(u, "stats") {
		s.OK, s.Code, s.Err = false, 502, "odpowiedź 502"
	}
	return s
}

func demoDigest(c string) string { return "sha256:" + strings.Repeat(c, 64) }

// demoApps – udawane kontenery i usługi
func demoApps(spec, cmd string) []string {
	ago := func(h int) string {
		return time.Now().Add(-time.Duration(h) * time.Hour).UTC().Format(time.RFC3339Nano)
	}
	n := 0
	ct := func(name, st, code, health, ports string, h int) string {
		n++
		return fmt.Sprintf("C|%064d|/%s|%s|%s|%s|%s|%s|%s", n, name, st, code, ago(h), ago(h), health, ports) + demoStackOf(name)
	}
	u := func(name, desc string) string { return "U|running|" + name + ".service loaded active running " + desc }
	sys := []string{u("cron", "Regular background program processing daemon"), u("dbus", "D-Bus System Message Bus"), u("ssh", "OpenBSD Secure Shell server"), u("systemd-journald", "Journal Service"), u("systemd-logind", "User Login Management"), "P|0.0.0.0:22|ssh.service", "@end"}
	id := ""
	if m := regexp.MustCompile(`pct exec (\d+)`).FindStringSubmatch(cmd); m != nil {
		id = m[1]
	}
	switch id {
	case "101":
		return append([]string{"@docker ok", ct("immich_server", "running", "0", "healthy", "0.0.0.0#2283,::#2283,", 98), ct("immich_postgres", "running", "0", "healthy", "", 98), ct("immich_redis", "running", "0", "healthy", "", 98), ct("immich_machine_learning", "exited", "137", "", "", 5), ct("metube", "running", "0", "healthy", "0.0.0.0#8081,", 40), ct("old_test", "running", "0", "", "0.0.0.0#8085,", 900), "F|/opt/immich/docker-compose.yml", "F|/opt/metube/compose.yaml",
			u("jellyfin", "Jellyfin Media Server"), u("docker", "Docker Application Container Engine"), u("containerd", "containerd container runtime"), "P|0.0.0.0:8096|jellyfin.service"}, sys...)
	case "102":
		return append([]string{"@docker ok", ct("uptime-kuma", "running", "0", "healthy", "0.0.0.0#3001,", 300), ct("dozzle", "running", "0", "", "0.0.0.0#8080,", 300), u("docker", "Docker Application Container Engine")}, sys...)
	case "107":
		return append([]string{u("openresty", "NGINX proxy"), u("npm", "Nginx Proxy Manager"), "P|0.0.0.0:80|openresty.service", "P|0.0.0.0:443|openresty.service", "P|0.0.0.0:81|openresty.service", "P|127.0.0.1:3000|npm.service"}, sys...)
	case "109":
		return append([]string{u("gitea", "Gitea (Git with a cup of tea)"), "P|*:3000|gitea.service", "U|failed|backup-git.service loaded failed failed Nightly git dump"}, sys...)
	case "111":
		return append([]string{u("nginx", "A high performance web server"), u("php8.4-fpm", "The PHP 8.4 FastCGI Process Manager"), "P|0.0.0.0:80|nginx.service"}, sys...)
	}
	if strings.Contains(spec, "pve") {
		return append([]string{u("pveproxy", "PVE API Proxy Server"), u("pvedaemon", "PVE API Daemon"), "P|*:8006|pveproxy.service"}, sys...)
	}
	if strings.Contains(spec, "pbs") {
		return append([]string{u("proxmox-backup", "Proxmox Backup API Server"), u("proxmox-backup-proxy", "Proxmox Backup API Proxy Server"), "P|*:8007|proxmox-backup-proxy.service"}, sys...)
	}
	return append([]string{u("octoprint", "The snappy web interface for your 3D printer"), "P|0.0.0.0:5000|octoprint.service"}, sys...)
}

var reDemoDock = regexp.MustCompile(`; n='?\\?'*([A-Za-z0-9_.-]+)'?[^;]*; a='?\\?'*([a-z]+)`)
