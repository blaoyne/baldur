package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// demo – udawane serwery (baldur.exe -demo): Twoje maszyny z przykładowymi liczbami, bez SSH.
type demoHost struct {
	name, os, product string
	n, sec            int
	reboot            string
	done              map[string]bool // pakiety zainstalowane pojedynczo
}

type demo struct {
	monN  int
	mu    sync.Mutex
	hosts map[string]*demoHost // klucz: "self:<target>" albo "ct:<id>"
	snaps map[string][]string  // vmid → migawki (udawane API)
	tasks map[string]time.Time // UPID → kiedy zlecone
	tlog  []map[string]any     // ostatnie zadania
	jobs  []map[string]any     // zadania kopii
	tvm   map[string][]string  // UPID kopii → maszyny
	dock  map[string]string    // kontener Dockera → stan po kliknięciu
	tstop map[string]time.Time // UPID → kiedy przerwano
	gone  map[string]bool      // usunięte kopie
}

// vzdumpLog – udawany przebieg kopii: sześć linii na maszynę, jedna co 700 ms
// backing – czy trwa kopia tej maszyny (zakłada d.mu)
func (d *demo) backing(id string) bool {
	for u, ids := range d.tvm {
		if slices.Contains(ids, id) {
			if l, run := d.vzdumpLog(u); run && strings.Contains(strings.Join(l, "\n"), "Starting Backup of VM "+id+" ") && !strings.Contains(strings.Join(l, "\n"), "Finished Backup of VM "+id+" ") {
				return true
			}
		}
	}
	return false
}

func (d *demo) vzdumpLog(u string) (lines []string, running bool) {
	ids := d.tvm[u]
	if len(ids) == 0 {
		ids = []string{"102"}
	}
	all := []string{"INFO: starting new backup job: vzdump " + strings.Join(ids, " ") + " --storage pbs --mode snapshot"}
	for _, id := range ids {
		all = append(all, "INFO: Starting Backup of VM "+id+" (lxc)", "INFO: status = running", "INFO: create storage snapshot 'vzdump'",
			"INFO: creating Proxmox Backup Server archive 'ct/"+id+"/2026-12-24T20:40:00Z'", "INFO:   4% (1.3 GiB of 32.0 GiB) in 3s, read: 444.0 MiB/s, write: 124.0 MiB/s", "INFO:  38% (12.2 GiB of 32.0 GiB) in 9s, read: 78.0 MiB/s, write: 44.4 MiB/s",
			"INFO: root.pxar: had to backup 312 MiB of 8.0 GiB (compressed 96 MiB) in 6.1 s",
			"INFO: cleanup temporary 'vzdump' snapshot", "INFO: Finished Backup of VM "+id+" (00:00:04)")
	}
	all = append(all, "INFO: Backup job finished successfully", "TASK OK")
	el := time.Since(d.tasks[u])
	if st, ok := d.tstop[u]; ok {
		el = st.Sub(d.tasks[u])
	}
	n := int(el/(2*time.Second)) + 1
	if n >= len(all) {
		return all, false
	}
	lines = all[:n]
	if _, ok := d.tstop[u]; ok {
		return append(lines, "ERROR: Backup of VM "+ids[min(len(ids)-1, max(0, (n-1)/9))]+" failed - interrupted by signal", "INFO: Backup job finished with errors", "TASK ERROR: interrupted by signal"), false
	}
	return lines, true
}

var demoCts = []struct {
	id, name, os, st string
	onboot           bool
}{
	{"101", "media", "Debian GNU/Linux 12 (bookworm)", "running", true},
	{"102", "docker", "Debian GNU/Linux 13 (trixie)", "running", true},
	{"107", "proxy", "Debian GNU/Linux 13 (trixie)", "running", true},
	{"109", "git", "Debian GNU/Linux 12 (bookworm)", "running", false},
	{"111", "web", "Debian GNU/Linux 13 (trixie)", "running", true},
	{"112", "tools", "Debian GNU/Linux 13 (trixie)", "stopped", false},
}

func newDemo() *demo {
	d := &demo{hosts: map[string]*demoHost{}}
	d.hosts["self:root@pve1.example.com"] = &demoHost{"pve1", "Debian GNU/Linux 13 (trixie)", "PVE 9.3.1", 47, 35, "", nil}
	d.hosts["self:root@pbs.example.com"] = &demoHost{"pbs", "Debian GNU/Linux 13 (trixie)", "PBS 4.2.15-1", 33, 28, "", nil}
	d.hosts["self:admin@nas1.example.com"] = &demoHost{"nas1", "Ubuntu 24.04.5 LTS", "", 24, 9, "", nil}
	ns := map[string][2]int{"101": {24, 24}, "102": {14, 14}, "107": {17, 13}, "109": {29, 29}, "111": {14, 14}}
	for _, c := range demoCts {
		v := ns[c.id]
		d.hosts["ct:"+c.id] = &demoHost{c.name, c.os, "", v[0], v[1], "", nil}
	}
	return d
}

var demoPk = []string{"openssl", "libssl3t64", "openssh-client", "openssh-server", "openssh-sftp-server", "libc6", "libc-bin", "tzdata",
	"curl", "libcurl4t64", "systemd", "libsystemd0", "libudev1", "udev", "nginx-common", "libxml2", "libexpat1", "python3.13",
	"libpython3.13-minimal", "libgnutls30t64", "libnss3", "sudo", "vim-common", "vim-tiny", "xxd", "libsqlite3-0", "bind9-libs",
	"bind9-host", "libpam-modules", "libpam0g", "login", "passwd", "base-files", "distro-info-data", "proxmox-kernel-6.17",
	"pve-manager", "qemu-server", "pve-container", "libpve-common-perl", "proxmox-backup-server", "proxmox-widget-toolkit", "zfsutils-linux",
	"libzfs6linux", "libnvpair3linux", "linux-firmware", "intel-microcode", "rsync"}

func (d *demo) pkgs(h *demoHost, ubuntu bool) []string {
	var out []string
	for i := 0; i < h.n; i++ {
		if h.done[demoPk[i%len(demoPk)]] && i < len(demoPk) {
			continue
		}
		name := demoPk[i%len(demoPk)]
		if i >= len(demoPk) {
			name += fmt.Sprintf("-%d", i)
		}
		src := "Debian:13.2/stable"
		if ubuntu {
			src = "Ubuntu:24.04/noble-updates"
		}
		if i < h.sec {
			src = "Debian-Security:13/stable-security"
			if ubuntu {
				src = "Ubuntu:24.04/noble-security"
			}
		}
		out = append(out, fmt.Sprintf("@p %s|1.%d.0-1|1.%d.1-1|%s", name, i, i, src))
	}
	return out
}

func (d *demo) sleep(ctx context.Context, ms int) {
	select {
	case <-time.After(time.Duration(ms) * time.Millisecond):
	case <-ctx.Done():
	}
}

var reArgs = regexp.MustCompile(`bash ~/\.baldur/baldur\.sh (.*)$`)
var rePkgs = regexp.MustCompile(`PKGS=('[^']*'|\S+)`)
var reTool = regexp.MustCompile(`TOOL=(\S+)`)
var reDemoPk = regexp.MustCompile(`PKGS=('[^']*'|\S+)`)

func (d *demo) Run(ctx context.Context, spec, cmd string, stdin []byte, out func(string)) (int, error) {
	if c, ok := d.demo413(ctx, spec, cmd, stdin, out); ok {
		return c, nil
	}
	if strings.Contains(cmd, "docker ps -q") {
		if strings.Contains(cmd, "pct exec 101 ") {
			demoImgs(out)
			out("I|i1|jellyfin/jellyfin@" + demoDigest("a"))
			out("I|i2|lscr.io/linuxserver/sonarr@" + demoDigest("b"))
		} else if strings.Contains(cmd, "pct exec 102 ") {
			out("C|/redis|redis:7|i3|")
			out("I|i3|redis@" + demoDigest("b"))
		}
		return 0, nil
	}
	if strings.Contains(cmd, "speed.cloudflare.com") && !strings.Contains(cmd, "pct exec") {
		// host: udawana Ookla
		out("@ookla")
		out(`@j {"type":"testStart","isp":"Example ISP","interface":{"name":"vmbr0"},"server":{"name":"Example Net","location":"Berlin"}}`)
		for i := 1; i <= 5; i++ {
			d.sleep(ctx, 200)
			out(fmt.Sprintf(`@j {"type":"ping","ping":{"latency":21.9,"progress":%.1f}}`, float64(i)/5))
		}
		for i := 1; i <= 60; i++ {
			d.sleep(ctx, 100)
			out(fmt.Sprintf(`@j {"type":"download","download":{"bandwidth":%.0f,"progress":%.3f}}`, 113e6*math.Min(1, float64(i)/8)+2e6*math.Sin(float64(i)), float64(i)/60))
		}
		for i := 1; i <= 60; i++ {
			d.sleep(ctx, 100)
			out(fmt.Sprintf(`@j {"type":"upload","upload":{"bandwidth":%.0f,"progress":%.3f}}`, 6.97e6*math.Min(1, float64(i)/6), float64(i)/60))
		}
		out(`@j {"type":"result","ping":{"latency":21.95},"download":{"bandwidth":113781250},"upload":{"bandwidth":6973750},"isp":"Example ISP","interface":{"name":"vmbr0"},"server":{"name":"Example Net","location":"Berlin"},"result":{"url":"https://www.speedtest.net/result/c/86dee578-c2d7-4513-a512-e6d8a0181051"}}`)
		out("@end")
		return 0, nil
	}
	if strings.Contains(cmd, "speed.cloudflare.com") {
		d.sleep(ctx, 1000)
		out("@dev eth0")
		out("@rtt 0.0412")
		out("@probe https://fsn1-speed.hetzner.com/10GB.bin 206 5000000")
		out("@src https://fsn1-speed.hetzner.com/10GB.bin")
		var b float64
		out("@phase d")
		for i := 0; i <= 22; i++ {
			d.sleep(ctx, 150)
			out(fmt.Sprintf("@d %d %.0f", i*500, b))
			b += (88e6 + 12e6*math.Sin(float64(i))) * math.Min(1, float64(i)/3) / 2
		}
		out("@curl d 4 1180000000 206×4,")
		b = 0
		out("@phase u")
		for i := 0; i <= 22; i++ {
			d.sleep(ctx, 150)
			out(fmt.Sprintf("@u %d %.0f", i*500, b))
			b += (6.9e6 + 0.3e6*math.Sin(float64(i)*1.7)) * math.Min(1, float64(i)/2) / 2
		}
		out("@curl u 12 75000000 200×12,")
		out("@end")
		return 0, nil
	}
	if strings.Contains(cmd, "proxmox-backup-debug") || strings.Contains(cmd, "proxmox-backup-manager") && (strings.Contains(cmd, " update ") || strings.Contains(cmd, "task stop")) {
		demoPBS(cmd, out)
		return 0, nil
	}
	if strings.Contains(cmd, "pvesh set /nodes/") {
		d.sleep(ctx, 500)
		return 0, nil
	}
	if strings.HasPrefix(cmd, "pct set ") || strings.HasPrefix(cmd, "pct resize ") {
		d.sleep(ctx, 600)
		if strings.HasPrefix(cmd, "pct resize") {
			out("Resizing image: new size 40G")
		}
		return 0, nil
	}
	if strings.Contains(cmd, "@free") { // tu zajęty jest .171, choć nie ma go w żadnej konfiguracji
		d.sleep(ctx, 900)
		for _, ip := range strings.Fields(strings.SplitN(strings.TrimPrefix(cmd, "LIST='"), "'", 2)[0]) {
			if !strings.HasSuffix(ip, ".171") && !strings.HasSuffix(ip, ".170") {
				out("@free " + ip)
				return 0, nil
			}
		}
		return 0, nil
	}
	if strings.Contains(cmd, "/cluster/nextid") {
		d.sleep(ctx, 500)
		for _, l := range []string{
			`@j nextid "120"`,
			`@j rstore [{"storage":"local-lvm","type":"lvmthin","avail":1029654839296,"total":1497295290368,"active":1},{"storage":"pve-store","type":"dir","avail":812345678900,"total":2000000000000,"active":1}]`,
			`@j bridges [{"iface":"vmbr9","type":"bridge","comments":"servers, 10 Gb\n"},{"iface":"vmbr0","type":"bridge","cidr":"192.168.50.179/24","gateway":"192.168.50.100","comments":"home network\n"},{"iface":"vmbr1","type":"bridge","comments":"eth1\n"}]`,
			`@j jobs [{"id":"backup-a1","schedule":"tue *-*-1..7,15..21 07:05","vmid":"101,102,109","storage":"pbs","enabled":1},{"id":"backup-c3","schedule":"1:01","vmid":"111,107,112,119","storage":"pbs","enabled":1}]`,
			`@j res [{"name":"media","vmid":101},{"name":"docker","vmid":102},{"name":"panel","vmid":119}]`, "@bak 101", "@bak 120",
			`@j tmpl [{"volid":"local:vztmpl/debian-12-standard_12.7-1_amd64.tar.zst","size":126000000},{"volid":"local:vztmpl/debian-13-standard_13.1-2_amd64.tar.zst","size":131000000},{"volid":"local:vztmpl/ubuntu-24.04-standard_24.04-2_amd64.tar.zst","size":141000000}]`,
			"@net name=eth0,bridge=vmbr0,gw=192.168.50.100,ip=192.168.50.161/24,type=veth", "@net name=eth0,bridge=vmbr9,gw=10.10.10.1,ip=10.10.10.21/24,tag=10,type=veth", "@net name=eth0,bridge=vmbr9,gw=10.10.10.1,ip=10.10.10.24/24,tag=10,type=veth",
			"@ip 192.168.50.161", "@ip 192.168.50.162", "@ip 192.168.50.165", "@ip 192.168.50.170",
		} {
			out(l)
		}
		return 0, nil
	}
	if strings.HasPrefix(cmd, "pct create") || strings.Contains(cmd, "; pct create") {
		for _, l := range []string{"extracting archive '/var/lib/vz/template/cache/debian-13-standard_13.1-2_amd64.tar.zst'", "Total bytes read: 523847680 (500MiB, 210MiB/s)", "Detected container architecture: amd64", "Creating SSH host key 'ssh_host_ed25519_key' - this may take some time ...", "done: SHA256:Qy7… root@nowy"} {
			d.sleep(ctx, 700)
			out(l)
		}
		return 0, nil
	}
	if strings.HasPrefix(cmd, "pct exec") && strings.Contains(cmd, `cat > "$f"`) { // krok przepisu
		sc := string(stdin)
		l := []string{"Reading package lists...", "Setting up (demo) ..."}
		switch {
		case strings.Contains(sc, "@@token"):
			l = []string{"user admin added with role admin", "@@token tk_demo0123456789demo0123456789"}
		case strings.HasSuffix(sc, "}\nwait_http\n"):
			l = []string{"strona odpowiada po 4 s"}
		case strings.Contains(sc, "docker compose --progress plain pull"):
			l = []string{"Image pulled", "Container started"}
		}
		for _, x := range l {
			d.sleep(ctx, 500)
			out(x)
		}
		return 0, nil
	}
	if strings.Contains(cmd, "pvesh get /storage/") {
		out(`{"storage":"pbs","type":"pbs","datastore":"nas","server":"192.168.50.20"}`)
		return 0, nil
	}
	if strings.HasPrefix(cmd, "pct start") {
		d.sleep(ctx, 1500)
		out("sieć działa po 3 s")
		return 0, nil
	}
	if strings.Contains(cmd, "dist-upgrade' </dev/null") {
		for _, l := range []string{"Hit:1 http://deb.debian.org/debian trixie InRelease", "Reading package lists...", "Calculating upgrade...", "0 upgraded, 0 newly installed, 0 to remove and 0 not upgraded."} {
			d.sleep(ctx, 500)
			out(l)
		}
		return 0, nil
	}
	if m := reDemoDock.FindStringSubmatch(cmd); m != nil {
		d.sleep(ctx, 2500)
		d.mu.Lock()
		if d.dock == nil {
			d.dock = map[string]string{}
		}
		st := map[bool]string{true: "exited", false: "running"}[m[2] == "stop"]
		if m[2] == "rm" {
			st = "gone"
		}
		d.dock[m[1]] = st
		d.mu.Unlock()
		out("@st " + st + " 0")
		return 0, nil
	}
	if strings.Contains(cmd, "docker ps -aq --no-trunc") {
		d.sleep(ctx, 500)
		if strings.Contains(cmd, "ip -o -4 addr") {
			out("N|eno1|192.168.50." + map[bool]string{true: "20", false: "30"}[strings.Contains(spec, "pbs")] + "/24|0")
			out("G|eno1|192.168.50.1")
		}
		for _, l := range demoApps(spec, cmd) {
			if f := strings.Split(l, "|"); f[0] == "C" && len(f) > 8 {
				d.mu.Lock()
				if d.dock[strings.TrimPrefix(f[2], "/")] == "gone" {
					d.mu.Unlock()
					continue
				}
				if st := d.dock[strings.TrimPrefix(f[2], "/")]; st != "" {
					f[3], f[4], f[5], f[6], f[7] = st, "0", time.Now().UTC().Format(time.RFC3339Nano), time.Now().UTC().Format(time.RFC3339Nano), ""
					l = strings.Join(f, "|")
				}
				d.mu.Unlock()
			}
			out(l)
		}
		return 0, nil
	}
	if strings.Contains(cmd, "@noapt") {
		key := "self:" + spec
		if m := regexp.MustCompile(`pct exec (\d+)`).FindStringSubmatch(cmd); m != nil {
			key = "ct:" + m[1]
			out("@virt lxc")
		} else {
			out("@virt none")
		}
		for _, p := range []string{"curl", "jq", "tmux", "lsof", "ethtool"} {
			out("@have " + p)
		}
		out("@none s-tui")
		d.mu.Lock()
		if h := d.hosts[key]; h != nil {
			for k := range h.done {
				if p, ok := strings.CutPrefix(k, "prog:"); ok {
					out("@have " + p)
				}
			}
		}
		d.mu.Unlock()
		out("@end")
		return 0, nil
	}
	if l, ok := demoDisk(cmd); ok {
		d.sleep(ctx, 400)
		for _, x := range l {
			out(x)
		}
		return 0, nil
	}
	if strings.Contains(cmd, "/sys/class/net/") {
		s := float64(time.Now().Unix())
		out(fmt.Sprintf("@net enp8s0 %.0f %.0f", s*180000+math.Sin(s/40)*9e6, s*42000))
		out(fmt.Sprintf("@net eno4 %.0f %.0f", s*30000, s*15000+math.Sin(s/25)*2e6))
		if strings.Contains(cmd, "ping") {
			out(fmt.Sprintf("@rtt %.3f", 12+2*math.Sin(s/30)))
		}
		return 0, nil
	}
	if strings.HasPrefix(cmd, "pvesh get /cluster/resources") {
		out(d.resources())
		return 0, nil
	}
	m := reArgs.FindStringSubmatch(cmd)
	if m == nil {
		d.sleep(ctx, 300)
		return 0, nil
	}
	args := strings.Fields(m[1])
	var want []string
	if pm := rePkgs.FindStringSubmatch(cmd); pm != nil {
		want = strings.Fields(strings.Trim(pm[1], "'"))
	}
	switch args[0] {
	case "status":
		d.status(spec, out)
	case "reboot":
		out("@# " + strings.Replace(args[1], "ct:", "ct", 1) + " x")
		out("@@ Restart kontenera")
		d.sleep(ctx, 800)
		out("@end 0")
	case "list":
		for _, c := range demoCts {
			out(fmt.Sprintf("@ct %s %s %s", c.id, c.st, c.name))
		}
		out("@vm 1001 running homeassistant")
		out("@end 0")
	case "run":
		mode := args[1]
		fails := 0
		var targets []string
		auto := false
		for _, a := range args[2:] {
			if a == "auto" {
				auto = true
			} else if !strings.HasPrefix(a, "x") {
				targets = append(targets, a)
			}
		}
		if auto {
			var cts []string
			for _, c := range demoCts {
				out(fmt.Sprintf("@ct %s %s %s", c.id, c.st, c.name))
				cts = append(cts, "ct:"+c.id)
			}
			out("@vm 1001 running homeassistant")
			targets = append(cts, targets...)
		}
		if (mode == "upgrade" || mode == "install" || mode == "tool") && len(targets) > 0 {
			slug := strings.ReplaceAll(targets[0], ":", "")
			id := time.Now().Format("20060102-150405") + "-" + slug
			out("@= log pve1:/var/log/baldur/" + id + ".log")
			out("@= job " + id + " unit:baldur-" + slug)
		}
		for _, t := range targets {
			key := t
			if t == "self" {
				key = "self:" + spec
			}
			d.mu.Lock()
			h := d.hosts[key]
			d.mu.Unlock()
			if h == nil { // kontener świeżo utworzony w kreatorze
				out("@# " + strings.Replace(t, "ct:", "ct", 1) + " nowy")
				for _, l := range []string{"@@ Instalacja zsh i git", "@: Setting up zsh (5.9-8+b14) ...", "@@ Oh My Zsh (/root/.oh-my-zsh)", "@: utworzono /root/.zshrc (motyw robbyrussell, wtyczki: git, podpowiedzi, kolorowanie)", "@: domyślna powłoka root: /usr/bin/zsh", "@= upgraded 1", "@done"} {
					d.sleep(ctx, 400)
					out(l)
				}
				continue
			}
			if t == "self" {
				out("@# self " + h.name)
			} else {
				out("@# ct" + strings.TrimPrefix(t, "ct:") + " " + h.name)
				for _, c := range demoCts {
					if "ct:"+c.id == t && c.st != "running" {
						out("@= skipped zatrzymany")
						out("@done")
						h = nil
					}
				}
				if h == nil {
					continue
				}
			}
			if mode == "toolplan" || mode == "tool" {
				tool := ""
				if tm := reTool.FindStringSubmatch(cmd); tm != nil {
					tool = tm[1]
				}
				d.tool(ctx, t, h, mode, tool, strings.Trim(strings.TrimPrefix(reDemoPk.FindString(cmd), "PKGS="), "'"), out)
				out("@done")
				continue
			}
			if mode == "plan" || mode == "install" {
				d.pick(ctx, t, h, mode, want, out)
				out("@done")
				continue
			}
			if !d.work(ctx, spec, t, h, mode, out) {
				fails++
			}
			out("@done")
		}
		out(fmt.Sprintf("@end %d", fails))
	}
	return 0, nil
}

func (d *demo) work(ctx context.Context, spec, t string, h *demoHost, mode string, out func(string)) bool {
	out("@= hostname " + h.name)
	out("@= os " + h.os)
	if h.product != "" {
		out("@= product " + h.product)
	}
	if mode == "upgrade" && strings.HasPrefix(t, "ct:") {
		out("@@ Snapshot przed aktualizacją (baldur" + time.Now().Format("200601021504") + ")")
		d.sleep(ctx, 700)
		out("@= snapshot baldur" + time.Now().Format("200601021504"))
	}
	out("@@ Odświeżanie list pakietów (apt-get update)")
	for _, l := range []string{"Hit:1 http://deb.debian.org/debian trixie InRelease", "Get:2 http://security.debian.org/debian-security trixie-security InRelease [43.4 kB]", "Reading package lists..."} {
		d.sleep(ctx, 250)
		out("@: " + l)
	}
	d.mu.Lock()
	pk := d.pkgs(h, strings.Contains(h.os, "Ubuntu"))
	d.mu.Unlock()
	n, sec := len(pk), 0
	for _, p := range pk {
		if strings.Contains(p, "security") {
			sec++
		}
	}
	for _, p := range pk {
		out(p)
	}
	if n > 0 && h.name == "docker" { // pokaz: dist-upgrade, który coś usuwa
		out("@r libavcodec60|7:6.1.1-4+b4")
		out("@r libx264-164|2:0.164.3108")
	}
	out(fmt.Sprintf("@= count %d", n))
	out(fmt.Sprintf("@= security %d", sec))
	if n > 0 {
		if strings.Contains(h.name, "pve") {
			out("@= willboot jądro")
		} else if n > 10 {
			out("@= willboot system")
		}
		for _, u := range []string{"cron", "docker", "nginx", "ssh"} {
			out("@n " + u)
		}
	}
	if mode == "upgrade" {
		if n > 0 {
			out(fmt.Sprintf("@@ Instalacja %d aktualizacji (apt-get dist-upgrade)", n))
			for i, p := range pk {
				name := strings.SplitN(strings.TrimPrefix(p, "@p "), "|", 2)[0]
				out(fmt.Sprintf("@: Preparing to unpack .../%s_1.%d.1-1_amd64.deb ...", name, i))
				for _, pc := range []int{5, 20, 45, 70, 95, 100} {
					out(fmt.Sprintf("@: (Reading database ... %d%%", pc))
				}
				out(fmt.Sprintf("@: Unpacking %s (1.%d.1-1) over (1.%d.0-1) ...", name, i, i))
				d.sleep(ctx, 120)
				out(fmt.Sprintf("@: Setting up %s (1.%d.1-1) ...", name, i))
				if i%7 == 3 {
					out("@: Processing triggers for man-db (2.13.1-1) ...")
				}
				if i%11 == 5 {
					out("@: W: Possible missing firmware /lib/firmware/amdgpu/ip_discovery.bin for module amdgpu")
				}
			}
			out("@: Processing triggers for libc-bin (2.41-12) ...")
		}
		out("@@ Sprzątanie (autoremove --purge, autoclean)")
		d.sleep(ctx, 500)
		out(fmt.Sprintf("@= upgraded %d", n))
		d.mu.Lock()
		if h.product == "PVE 9.3.1" {
			h.reboot = "kernel 6.17.2-1-pve → 6.17.4-2-pve"
		}
		h.n, h.sec = 0, 0
		d.mu.Unlock()
	}
	if h.reboot != "" {
		out("@= reboot " + h.reboot)
	}
	return true
}

func (d *demo) status(spec string, out func(string)) {
	d.mu.Lock()
	defer d.mu.Unlock()
	h := d.hosts["self:"+spec]
	if h == nil {
		out("brak hosta")
		return
	}
	out("@= hostname " + h.name)
	out("@= os " + h.os)
	if h.product != "" {
		out("@= product " + h.product)
	}
	now := time.Now().Unix()
	// czujniki jak na prawdziwych maszynach
	sec := time.Now().Second()
	switch h.name {
	case "pve1":
		out(fmt.Sprintf("@tmp coretemp|Package id 0|%d|100000", 52000+sec*40))
		for i := 0; i < 4; i++ {
			out(fmt.Sprintf("@tmp coretemp|Core %d|%d|100000", i, 48000+i*1500))
		}
		out("@tmp nvme|Composite|41850|84850")
	case "pbs":
		out("@tmp acpitz|temp1|27800|")
		out("@tmp drivetemp|temp1|38000|60000")
	case "nas1":
		out("@tmp k10temp|Tctl|61250|")
		out("@tmp amdgpu|edge|55000|")
	}
	switch h.name {
	case "pve1":
		out("@= uptime 1051200")
		out("@= load 1.84 1.62 1.55")
		out("@= cpus 8")
		out("@= mem 33500000000 10100000000")
		out("@= disk 38000000000 98000000000")
		type r struct {
			VMID   int     `json:"vmid"`
			Name   string  `json:"name"`
			Type   string  `json:"type"`
			Status string  `json:"status"`
			CPU    float64 `json:"cpu"`
			Mem    float64 `json:"mem"`
			MaxMem float64 `json:"maxmem"`
			Uptime float64 `json:"uptime"`
		}
		var rs []r
		for i, c := range demoCts {
			var id int
			fmt.Sscan(c.id, &id)
			x := r{VMID: id, Name: c.name, Type: "lxc", Status: c.st, MaxMem: float64(2+i) * 1073741824}
			if c.st == "running" {
				x.CPU, x.Mem, x.Uptime = 0.01*float64(i+1), float64(1+i)*300e6, 1000000
			}
			rs = append(rs, x)
		}
		rs = append(rs, r{VMID: 1001, Name: "homeassistant", Type: "qemu", Status: "running", CPU: 0.04, Mem: 3.1e9, MaxMem: 4294967296, Uptime: 1000000})
		b, _ := json.Marshal(rs)
		out("@res " + string(b))
		for _, c := range demoCts {
			ob := "0"
			if c.onboot {
				ob = "1"
			}
			out("@onboot " + c.id + " " + ob)
		}
		out("@onboot 1001 1")
		for _, x := range []int{-2, -26} {
			out("@snap 101 baldur" + time.Now().Add(time.Duration(x)*time.Hour).Format("200601021504"))
		}
		out("@stor local-lvm lvmthin 250000000000 145000000000")
		out("@stor local dir 98000000000 38000000000")
		for _, c := range demoCts {
			if c.st != "running" {
				continue
			}
			x := d.hosts["ct:"+c.id]
			out(fmt.Sprintf("@ctup %s %d 0 %d %d", c.id, x.n, x.sec, now-12*86400))
		}
	case "pbs":
		out("@= uptime 2073600")
		out("@= load 0.21 0.30 0.28")
		out("@= cpus 4")
		out("@= mem 8300000000 5100000000")
		out("@= disk 9000000000 31000000000")
		out("@= pbstasks 1")
		out("@ds backup 1320000000000 3960000000000")
	default:
		out("@= uptime 1641600")
		out("@= load 0.35 0.40 0.38")
		out("@= cpus 4")
		out("@= mem 4100000000 2300000000")
		out("@= disk 21000000000 58000000000")
	}
	out(fmt.Sprintf("@= pending %d", h.n))
	out(fmt.Sprintf("@= security %d", h.sec))
	out(fmt.Sprintf("@= lastapt %d", now-12*86400))
	if h.reboot != "" {
		out("@= reboot " + h.reboot)
	}
	out("@end 0")
}

func (d *demo) RunWithPassword(ctx context.Context, spec, cmd, password string, out func(string)) (int, error) {
	out("[sudo] password for admin: ••••")
	d.sleep(ctx, 600)
	return 0, nil
}
func (d *demo) TestKey(string) error              { return nil }
func (d *demo) Forget(string)                     {}
func (d *demo) Rtt(string) (time.Duration, error) { return 2500 * time.Microsecond, nil }

// pick – plan na sucho / instalacja wybranych (openssl ciągnie libssl3t64, jak w prawdziwym apt)
func (d *demo) pick(ctx context.Context, t string, h *demoHost, mode string, want []string, out func(string)) {
	out("@= hostname " + h.name)
	d.mu.Lock()
	all := d.pkgs(h, strings.Contains(h.os, "Ubuntu"))
	d.mu.Unlock()
	have := map[string]string{}
	for _, p := range all {
		have[strings.SplitN(strings.TrimPrefix(p, "@p "), "|", 2)[0]] = p
	}
	var go_ []string
	add := func(n string) {
		if p, ok := have[n]; ok {
			for _, x := range go_ {
				if x == p {
					return
				}
			}
			go_ = append(go_, p)
		}
	}
	for _, n := range want {
		add(n)
		if n == "openssl" {
			add("libssl3t64")
		}
		if n == "openssh-server" {
			add("openssh-client")
			add("openssh-sftp-server")
		}
	}
	if mode == "plan" {
		d.sleep(ctx, 500)
		for _, p := range go_ {
			out(p)
		}
		out(fmt.Sprintf("@= count %d", len(go_)))
		return
	}
	if strings.HasPrefix(t, "ct:") {
		out("@@ Snapshot przed aktualizacją (baldur" + time.Now().Format("200601021504") + ")")
		d.sleep(ctx, 600)
	}
	out("@@ Odświeżanie list pakietów (apt-get update)")
	d.sleep(ctx, 500)
	out("@: Reading package lists...")
	for _, p := range go_ {
		out(p)
	}
	out(fmt.Sprintf("@= count %d", len(go_)))
	out(fmt.Sprintf("@@ Instalacja %d pakietów (apt-get install --only-upgrade)", len(go_)))
	for _, p := range go_ {
		f := strings.Split(strings.TrimPrefix(p, "@p "), "|")
		out(fmt.Sprintf("@: Unpacking %s (%s) over (%s) ...", f[0], f[2], f[1]))
		d.sleep(ctx, 300)
		out(fmt.Sprintf("@: Setting up %s (%s) ...", f[0], f[2]))
		d.mu.Lock()
		if h.done == nil {
			h.done = map[string]bool{}
		}
		h.done[f[0]] = true
		d.mu.Unlock()
	}
	out(fmt.Sprintf("@= upgraded %d", len(go_)))
}

// tool – narzędzia serwisowe w pokazie (stare jądra na PVE/PBS i w części kontenerów)
func (d *demo) tool(ctx context.Context, t string, h *demoHost, mode, tool, progs string, out func(string)) {
	out("@= hostname " + h.name)
	out("@= os " + h.os)
	d.mu.Lock()
	if h.done == nil {
		h.done = map[string]bool{}
	}
	cleaned := h.done["tool:"+tool]
	d.mu.Unlock()
	d.sleep(ctx, 400)
	switch tool {
	case "progs":
		want := strings.Fields(progs)
		out("@@ Odświeżanie list pakietów (apt-get update)")
		out("@: Hit:1 http://deb.debian.org/debian trixie InRelease")
		d.sleep(ctx, 500)
		out("@@ Instalacja: " + strings.Join(want, " "))
		for _, p := range want {
			d.sleep(ctx, 400)
			out("@: Unpacking " + p + " ...")
			out("@: Setting up " + p + " ...")
			d.mu.Lock()
			h.done["prog:"+p] = true
			d.mu.Unlock()
		}
		out(fmt.Sprintf("@= upgraded %d", len(want)))
		out("@= note zainstalowane: " + strings.Join(want, ", "))
		return
	case "trim":
		n := int64(len(h.name)*len(h.name)) * 1_100_000_000
		if t == "ct:101" {
			n = 249_000_000_000
		}
		if cleaned || t == "ct:107" {
			n = 0
		}
		out(fmt.Sprintf("@= free %d", n))
		if mode == "tool" {
			out("@@ Oddawanie pustego miejsca hostowi (pct fstrim " + strings.TrimPrefix(t, "ct:") + ")")
			d.sleep(ctx, 900)
			out("@: /var/lib/lxc/" + strings.TrimPrefix(t, "ct:") + "/rootfs/: 97.7 GiB (104904470528 bytes) trimmed")
			out(fmt.Sprintf("@= trimmed %d", n))
			out(fmt.Sprintf("@= note gotowe – odzyskane %d GB", n/1_000_000_000))
			d.mu.Lock()
			h.done["tool:trim"] = true
			d.mu.Unlock()
			return
		}
	case "autoremove":
		var rm []string
		switch {
		case cleaned:
		case h.product != "":
			rm = []string{"proxmox-kernel-7.0.14-34-pve-signed|7.0.14-34", "proxmox-kernel-7.0.12-2-pve-signed|7.0.12-2"}
		case strings.Contains(h.os, "Ubuntu"):
			rm = []string{"linux-image-6.8.0-151-generic|6.8.0-151.151", "linux-headers-6.8.0-151|6.8.0-151.151", "linux-modules-6.8.0-151-generic|6.8.0-151.151"}
		case t == "ct:101" || t == "ct:109":
			rm = []string{"libpython3.11-minimal|3.11.2-6", "python3.11-minimal|3.11.2-6"}
		}
		for _, r := range rm {
			f := strings.SplitN(r, "|", 2)
			out("@p " + f[0] + "|" + f[1] + "||usunięcie")
		}
		out(fmt.Sprintf("@= count %d", len(rm)))
		if len(rm) == 0 {
			out("@= note nic do usunięcia ✓")
		} else {
			out(fmt.Sprintf("@= note zwolni %d MB", len(rm)*137))
		}
		if mode == "tool" && len(rm) > 0 {
			out(fmt.Sprintf("@@ Usuwanie %d niepotrzebnych pakietów (apt-get autoremove --purge)", len(rm)))
			for _, r := range rm {
				out("@: (Reading database ... 100%")
				out("@: Removing " + strings.SplitN(r, "|", 2)[0] + " ...")
				d.sleep(ctx, 300)
			}
			out("@: Processing triggers for initramfs-tools ...")
			out(fmt.Sprintf("@= upgraded %d", len(rm)))
		}
	case "clean":
		n := 0
		if !cleaned {
			n = (len(h.name)*37 + 11) << 20
		}
		out(fmt.Sprintf("@= free %d", n))
		if mode == "tool" {
			out("@@ Czyszczenie pobranych paczek (apt-get clean)")
			d.sleep(ctx, 300)
			out(fmt.Sprintf("@: zwolniono %d MB", n>>20))
		}
	case "fix":
		out("@= count 0")
		out("@= note nic do naprawy ✓")
		if mode == "tool" {
			out("@@ Dokończenie przerwanych instalacji (dpkg --configure -a)")
			out("@@ Naprawa zależności (apt-get -f install)")
			out("@: 0 upgraded, 0 newly installed, 0 to remove and 0 not upgraded.")
		}
	case "journal":
		if strings.Contains(h.os, "Ubuntu") {
			out("@= skipped wymaga roota i systemd")
			return
		}
		size := "1.1G"
		if cleaned {
			size = "200.0M"
		}
		out("@= note dziennik zajmuje " + size)
		if mode == "tool" {
			out("@@ Przycinanie dziennika do 200 MB (journalctl --vacuum-size=200M)")
			d.sleep(ctx, 400)
			out("@: Vacuuming done, freed 912.0M of archived journals from /var/log/journal.")
		}
	}
	if mode == "tool" {
		out("@= note gotowe")
		d.mu.Lock()
		h.done["tool:"+tool] = true
		d.mu.Unlock()
	}
}

// resources – udawane /cluster/resources: obciążenie faluje, liczniki sieci i dysku rosną
func (d *demo) resources() string {
	d.mu.Lock()
	d.monN++
	n := float64(d.monN)
	lock := map[string]bool{}
	for _, ids := range d.tvm {
		for _, id := range ids {
			lock[id] = d.backing(id)
		}
	}
	d.mu.Unlock()
	t := float64(time.Now().Unix())
	wave := func(seed, base, amp float64) float64 { return base + amp*(0.5+0.5*math.Sin(t/37+seed)) }
	var items []string
	items = append(items, fmt.Sprintf(`{"type":"node","node":"pve1","status":"online","cpu":%.3f,"maxcpu":12,"mem":%.0f,"maxmem":33554432000,"disk":30700000000,"maxdisk":269000000000,"uptime":%d}`,
		wave(0, 0.08, 0.1), wave(1, 9.2e9, 1.5e9), 4*86400+7200))
	sizes := map[string][3]float64{"101": {1, 2, 8}, "102": {2, 4, 32}, "107": {2, 2, 16}, "109": {1, 1, 8}, "111": {2, 4, 32}, "112": {1, 1, 8}, "119": {2, 0.6, 34}}
	list := append([]struct {
		id, name, os, st string
		onboot           bool
	}{}, demoCts...)
	list = append(list, struct {
		id, name, os, st string
		onboot           bool
	}{"119", "panel", "Debian GNU/Linux 13 (trixie)", "running", true})
	for i, c := range list {
		z := sizes[c.id]
		f := float64(i + 1)
		if c.st != "running" {
			items = append(items, fmt.Sprintf(`{"vmid":%s,"name":"%s","type":"lxc","node":"pve1","status":"stopped","maxcpu":%.0f,"maxmem":%.0f,"maxdisk":%.0f}`, c.id, c.name, z[0], z[1]*1073741824, z[2]*1073741824))
			continue
		}
		items = append(items, fmt.Sprintf(`{"vmid":%s,"name":"%s","type":"lxc","node":"pve1","status":"running"%s,"cpu":%.4f,"maxcpu":%.0f,"mem":%.0f,"maxmem":%.0f,"disk":%.0f,"maxdisk":%.0f,"netin":%.0f,"netout":%.0f,"diskread":%.0f,"diskwrite":%.0f,"uptime":%d}`,
			c.id, c.name, map[bool]string{true: `,"lock":"backup"`}[lock[c.id]]+fmt.Sprintf(`,"tags":%q`, demoTags("lxc:"+c.id, map[string]string{"107": "nginx;proxy"}[c.id])), wave(f, 0.005*f, 0.04*f), z[0], wave(f*2, z[1]*1073741824*0.3, z[1]*1073741824*0.2), z[1]*1073741824, z[2]*1073741824*(0.15+0.05*f), z[2]*1073741824,
			n*f*180000, n*f*60000, n*f*20000, n*f*90000, 86400*int(f)))
	}
	items = append(items, `{"type":"storage","storage":"pbs","plugintype":"pbs","node":"pve1","status":"available","disk":780000000000,"maxdisk":1000000000000}`)
	items = append(items, `{"vmid":1001,"name":"homeassistant","type":"qemu","node":"pve1","status":"running","cpu":0.03,"maxcpu":2,"mem":2400000000,"maxmem":4294967296,"disk":0,"maxdisk":34359738368,"netin":`+fmt.Sprintf("%.0f", n*400000)+`,"netout":`+fmt.Sprintf("%.0f", n*120000)+`,"diskread":0,"diskwrite":`+fmt.Sprintf("%.0f", n*50000)+`,"uptime":345600}`)
	return "[" + strings.Join(items, ",") + "]"
}

// api – udawane API Proxmoxa (karta maszyny w trybie pokazowym)
func (d *demo) api(method, path string, form url.Values) (json.RawMessage, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.snaps == nil {
		d.snaps = map[string][]string{"101": {"przedAktualizacja"}, "102": {"baldur202612220304", "przedValhalla"}}
		d.tasks = map[string]time.Time{}
	}
	now := time.Now().Unix()
	js := func(v any) (json.RawMessage, error) { b, _ := json.Marshal(v); return b, nil }
	p, q, _ := strings.Cut(path, "?")
	qs, _ := url.ParseQuery(q)
	parts := strings.Split(strings.Trim(p, "/"), "/") // nodes pve1 lxc 101 …
	switch {
	case p == "/version":
		return js(map[string]string{"version": "9.3.1"})
	case p == "/access/permissions":
		return js(map[string]map[string]int{"/vms": {"VM.Audit": 1, "VM.PowerMgmt": 1, "VM.Snapshot": 1, "VM.Backup": 1}})
	case p == "/cluster/resources":
		d.mu.Unlock()
		r := d.resources()
		d.mu.Lock()
		return json.RawMessage(r), nil
	case strings.HasSuffix(p, "/rrddata"):
		step, n := map[string]int64{"hour": 60, "day": 1800, "week": 10800, "month": 43200, "year": 604800}[qs.Get("timeframe")], int64(70)
		if step == 0 {
			step = 60
		}
		if strings.Contains(p, "/storage/") { // historia magazynu: powolny przyrost i jeden skok
			z := map[string][3]float64{"local": {32e9, 269e9, 0.4e9}, "local-lvm": {434e9, 1509e9, 46e9}, "pbs": {3013e9, 6000e9, 120e9}}[parts[3]]
			var out []map[string]any
			for i := int64(0); i < n; i++ {
				f := float64(i) / float64(n)
				u := z[0] - z[2]*(1-f)*0.35 + z[2]*0.01*math.Sin(float64(i))
				if i < 44 {
					u -= z[2] * 0.65
				}
				out = append(out, map[string]any{"time": now - (n-i)*step, "used": u, "total": z[1]})
			}
			return js(out)
		}
		node := len(parts) == 3
		seed := float64(len(p))
		var out []map[string]any
		for i := int64(0); i < n; i++ {
			t := now - (n-i)*step
			x := float64(i)
			w := 0.5 + 0.5*math.Sin(x/7+seed) + 0.25*math.Sin(x/2.3)
			pt := map[string]any{"time": t, "cpu": 0.02 + 0.08*w, "netin": 20000 + 90000*w, "netout": 8000 + 30000*w}
			if node {
				pt["memused"], pt["memtotal"], pt["iowait"], pt["loadavg"] = 8.5e9+1.5e9*w, 33554432000.0, 0.01+0.02*w, 1+2*w
				pt["swapused"], pt["swaptotal"], pt["arcsize"] = 2.9e9+0.1e9*w, 12884901888.0, 0.0
				pt["pressurecpusome"], pt["pressureiosome"], pt["pressurememorysome"] = 1+3*w*w, 0.2+0.5*w, 0.0
			} else {
				if len(parts) > 3 && parts[2] == "lxc" {
					id, _ := strconv.Atoi(parts[3])
					pt["disk"] = float64(id-98)*6e9 + float64(id%5-1)*x*2.4e8
				}
				pt["mem"], pt["maxmem"], pt["diskread"], pt["diskwrite"] = 0.4e9+0.5e9*w, 2147483648.0, 3000+3000*math.Abs(w), 40000+60000*math.Abs(w)
			}
			out = append(out, pt)
		}
		return js(out)
	case node0(parts) && strings.HasSuffix(p, "/status"):
		return js(map[string]any{"cpuinfo": map[string]any{"model": "Intel(R) Xeon(R) D-1521 CPU @ 2.40GHz", "cpus": 12, "sockets": 1},
			"kversion": "Linux 7.0.14-36-pve #1 SMP PREEMPT_DYNAMIC PMX 7.0.14-36 (2026-12-19T08:37Z)", "pveversion": "pve-manager/9.3.1/4cbab754a7da645d",
			"boot-info": map[string]any{"mode": "efi", "secureboot": 0}, "swap": map[string]any{"total": 12884901888, "used": 3135242240},
			"ksm": map[string]any{"shared": 0}, "loadavg": []string{"2.52", "2.44", "2.76"}, "wait": 0.0008,
			"memory": map[string]any{"total": 33621270528, "used": 11231170560}, "rootfs": map[string]any{"total": 269405413376, "used": 30709874688}})
	case strings.HasSuffix(p, "/network") && method == "GET":
		var l []map[string]any
		for i, n := range []string{"eno1", "eno2", "eno3", "eno4", "enp4s0", "enp5s0", "enp6s0", "enp7s0", "enp8s0"} {
			_ = i
			l = append(l, map[string]any{"iface": n, "type": "eth", "active": 1})
		}
		for i, b := range [][4]string{{"vmbr6", "eno1", "", "camera network"}, {"vmbr9", "eno4", "", "servers, 10 Gb"}, {"vmbr0", "enp8s0", "192.168.50.179/24", "home network"}, {"vmbr1", "enp4s0", "", "eth1"}} {
			m := map[string]any{"iface": b[0], "type": "bridge", "active": 1, "autostart": 1, "bridge_ports": b[1], "comments": b[3] + "\n"}
			if b[2] != "" {
				m["cidr"], m["gateway"] = b[2], "192.168.50.100"
			}
			if i < 2 {
				m["bridge_vlan_aware"] = i
			}
			l = append(l, m)
		}
		return js(l)
	case p == "/cluster/backup" || strings.HasPrefix(p, "/cluster/backup/") && len(parts) == 3:
		if d.jobs == nil {
			d.jobs = []map[string]any{
				{"id": "backup-c3", "enabled": 1, "schedule": "1:01", "storage": "pbs", "vmid": "101,102,107,111", "mode": "snapshot", "compress": "zstd", "prune-backups": "keep-daily=7,keep-last=14,keep-weekly=1", "mailto": "admin@example.com", "notes-template": "{{guestname}}"},
				{"id": "backup-a1", "enabled": 1, "schedule": "sun 03:30", "storage": "pbs", "all": 1, "exclude": "109", "mode": "snapshot", "compress": "zstd", "prune-backups": "keep-weekly=4,keep-monthly=6"},
				{"id": "backup-b2", "enabled": 0, "schedule": "Tue *-*-1..7,15..21 07:05:00", "storage": "pbs", "vmid": "1001", "mode": "stop", "prune-backups": "keep-monthly=12", "comment": "monthly"},
			}
		}
		if method == "POST" && len(parts) == 2 {
			j := map[string]any{"id": fmt.Sprintf("backup-n%d", len(d.jobs)+1)}
			for k := range form {
				j[k] = form.Get(k)
			}
			for _, k := range []string{"enabled", "all"} {
				if s, ok := j[k].(string); ok {
					j[k] = map[string]int{"1": 1}[s]
				}
			}
			d.jobs = append(d.jobs, j)
			return js(nil)
		}
		if method == "DELETE" && len(parts) == 3 {
			d.jobs = slices.DeleteFunc(d.jobs, func(j map[string]any) bool { return j["id"] == parts[2] })
			return js(nil)
		}
		for i, j := range d.jobs {
			j["next-run"] = now + int64(50000+86400*2*i)
			if len(parts) == 3 && j["id"] == parts[2] {
				if method == "PUT" {
					for _, k := range strings.Split(form.Get("delete"), ",") {
						delete(j, k)
					}
					for k := range form {
						if k != "delete" {
							j[k] = form.Get(k)
						}
					}
					for _, k := range []string{"enabled", "all"} {
						if s, ok := j[k].(string); ok {
							j[k] = map[string]int{"1": 1}[s]
						}
					}
					return js(nil)
				}
				return js(j)
			}
		}
		if len(parts) == 3 {
			return nil, errors.New("404 no such job")
		}
		return js(d.jobs)
	case p == "/cluster/backup-info/not-backed-up":
		return js([]map[string]any{{"vmid": 112, "name": "git", "type": "lxc"}, {"vmid": 119, "name": "panel", "type": "lxc"}})
	case strings.HasSuffix(p, "/lxc") && len(parts) == 3 && method == "GET":
		return js([]map[string]any{{"vmid": "101", "name": "media"}, {"vmid": 102, "name": "docker"}, {"vmid": 107, "name": "proxy"}, {"vmid": 109, "name": "git"}, {"vmid": 111, "name": "web"}, {"vmid": 119, "name": "panel"}})
	case strings.HasSuffix(p, "/config") && len(parts) == 5 && method == "GET":
		cfg := `{"arch":"amd64","cores":2,"features":"nesting=1","hostname":"docker","memory":4096,"swap":512,"net0":"name=eth0,bridge=vmbr0,gw=192.168.50.1,hwaddr=BC:24:11:AA:BB:CC,ip=192.168.50.52/24,type=veth","onboot":1,"rootfs":"local-lvm:vm-102-disk-0,size=32G","startup":"order=2","tags":"prod","description":"Usługi domowe\n\nkopia co noc\n","unprivileged":1}`
		if parts[3] == "101" { // jedna maszyna z dwiema kartami i dwiema bramami
			cfg = strings.Replace(cfg, `"onboot":1`, `"net1":"name=eth1,bridge=vmbr1,tag=10,gw=192.168.60.1,hwaddr=BC:24:11:AA:BB:CD,ip=192.168.60.52/24,type=veth","onboot":1`, 1)
		}
		return json.RawMessage(cfg), nil
	case strings.HasSuffix(p, "/dns"):
		return js(map[string]string{"dns1": "192.168.50.1", "dns2": "1.1.1.1", "search": "example.com"})
	case strings.HasSuffix(p, "/time"):
		return js(map[string]any{"timezone": "Europe/Berlin", "time": now, "localtime": now + 3600})
	case strings.HasSuffix(p, "/config") && len(parts) == 3 && method == "GET":
		return js(map[string]string{"description": "Główny host domowy", "digest": "x"})
	case strings.HasSuffix(p, "/status/current"):
		st := map[string]any{"status": "running", "uptime": 86400, "tags": demoTags(map[string]string{"qemu": "qemu:", "lxc": "lxc:"}[parts[2]]+parts[3], "")}
		if parts[3] == "112" {
			st = map[string]any{"status": "stopped"}
		}
		if d.backing(parts[3]) {
			st["lock"] = "backup"
		}
		return js(st)
	case strings.HasSuffix(p, "/storage") && method == "GET":
		return js([]map[string]any{{"storage": "local", "type": "dir", "active": 1, "used": 32e9, "total": 269e9}, {"storage": "local-lvm", "type": "lvmthin", "active": 1, "used": 434e9, "total": 1509e9}, {"storage": "pbs", "type": "pbs", "active": 1, "used": 3013e9, "total": 6000e9}})
	case strings.HasSuffix(p, "/feature") && method == "GET":
		return js(map[string]any{"hasFeature": map[bool]int{true: 1}[len(parts) < 4 || parts[3] != "109"]})
	case strings.HasSuffix(p, "/snapshot") && method == "GET":
		id := parts[3]
		out := []map[string]any{{"name": "current", "description": "You are here!"}}
		for i, s := range d.snaps[id] {
			out = append(out, map[string]any{"name": s, "snaptime": now - int64(86400*(len(d.snaps[id])-i)), "description": "Z Baldura"})
		}
		return js(out)
	case method == "PUT" && strings.Contains(p, "/content/"):
		v, _ := url.PathUnescape(p[strings.Index(p, "/content/")+9:])
		demoProtSet[v] = form.Get("protected") == "1"
		return js(nil)
	case method == "DELETE" && strings.Contains(p, "/content/"):
		if d.gone == nil {
			d.gone = map[string]bool{}
		}
		v, _ := url.PathUnescape(p[strings.Index(p, "/content/")+9:])
		d.gone[v] = true
		return js(nil)
	case strings.HasSuffix(p, "/content"):
		var out []map[string]any
		ids := []string{qs.Get("vmid")}
		if ids[0] == "" { // cały magazyn: jedna maszyna z kopią sprzed trzech dni, jedna bez kopii
			ids = []string{"101", "102", "107", "109", "111", "112", "1001", "104", "118"}
		}
		for n, id := range ids {
			if d.backing(id) { // kopia, która właśnie powstaje, nie ma jeszcze rozmiaru
				out = append(out, map[string]any{"volid": demoBk(id, now-10), "vmid": id, "ctime": now - 10})
			}
			for i := 0; i < 6; i++ {
				age := int64(86400*i + 3600*3)
				if id == "112" && len(ids) > 1 {
					age += 3 * 86400
				}
				ver := map[string]string{"state": "ok"}
				if id == "107" || (id == "101" && (i == 1 || i == 2)) {
					ver = nil
				}
				if d.gone[demoBk(id, demoEpoch-age)] {
					continue
				}
				out = append(out, map[string]any{"volid": demoBk(id, demoEpoch-age), "protected": demoProt(demoBk(id, demoEpoch-age), i == 5), "vmid": id, "ctime": demoEpoch - age, "size": 1.2e9*float64(n+1) + float64(i)*1e7, "notes": demoNote(id), "verification": ver})
			}
		}
		return js(out)
	case strings.HasSuffix(p, "/tasks") || strings.Contains(p, "/tasks") && !strings.Contains(p, "UPID"):
		var out []map[string]any
		for i := len(d.tlog) - 1; i >= 0; i-- {
			t := d.tlog[i]
			if v := qs.Get("vmid"); v != "" && t["id"] != v {
				continue
			}
			if v := qs.Get("typefilter"); v != "" && t["type"] != v {
				continue
			}
			u := t["upid"].(string)
			if st, ok := d.tasks[u]; ok && t["endtime"] == nil {
				if t["type"] == "vzdump" {
					if _, run := d.vzdumpLog(u); !run {
						t["endtime"], t["status"] = time.Now().Unix(), "OK"
						if _, stopped := d.tstop[u]; stopped {
							t["status"] = "interrupted by signal"
						}
					}
				} else if time.Since(st) > 4*time.Second {
					t["endtime"], t["status"] = st.Unix()+4, "OK"
				}
			}
			if qs.Get("source") == "active" && t["endtime"] != nil {
				continue
			}
			out = append(out, t)
		}
		if qs.Get("source") == "active" {
			return js(out)
		}
		out = append(out, map[string]any{"upid": "UPID:pve1:1:1:1:vzdump::root@pam:", "type": "vzdump", "starttime": now - 3*3600, "endtime": now - 3*3600 + 780, "status": "OK", "user": "root@pam"})
		if qs.Get("typefilter") == "" {
			for i, x := range [][3]string{{"vzsnapshot", "OK", "baldur@pve!baldur"}, {"push_file", "OK", "baldur@pve!baldur"}, {"vzstart", "OK", "root@pam"},
				{"vzstart", "startup for container failed: volume 'local-lvm:vm-101-disk-0' does not exist", "root@pam"}, {"vzshutdown", "OK", "baldur@pve!baldur"},
				{"imgdel", "OK", "root@pam"}, {"vncproxy", "OK", "root@pam"}, {"vzcreate", "OK", "baldur@pve!baldur"}} {
				vm := qs.Get("vmid")
				if vm == "" {
					vm = strconv.Itoa(101 + i%4)
				}
				s := now - int64(5+i*7)*3600
				out = append(out, map[string]any{"upid": fmt.Sprintf("UPID:pve1:2:%d:1:%s:%s:%s:", i, x[0], vm, x[2]), "type": x[0], "id": vm, "starttime": s, "endtime": s + int64(3+i*4), "status": x[1], "user": x[2]})
			}
		}
		if qs.Get("typefilter") == "vzdump" {
			out = append(out, map[string]any{"type": "vzdump", "starttime": now - 27*3600, "endtime": now - 27*3600 + 720, "status": "OK", "user": "root@pam"},
				map[string]any{"type": "vzdump", "id": "109", "starttime": now - 51*3600, "endtime": now - 51*3600 + 120, "status": "job errors", "user": "root@pam"})
		}
		return js(out)
	case strings.Contains(p, "/tasks/") && strings.HasSuffix(p, "/status"):
		u, _ := url.PathUnescape(parts[3])
		st := d.tasks[u]
		if strings.Contains(u, ":vzdump:") {
			_, run := d.vzdumpLog(u)
			switch _, stopped := d.tstop[u]; {
			case run:
				return js(map[string]any{"status": "running", "starttime": st.Unix()})
			case stopped:
				return js(map[string]any{"status": "stopped", "exitstatus": "interrupted by signal", "starttime": st.Unix()})
			}
			return js(map[string]any{"status": "stopped", "exitstatus": "OK", "starttime": st.Unix()})
		}
		if time.Since(st) < 12*time.Second {
			return js(map[string]any{"status": "running"})
		}
		return js(map[string]any{"status": "stopped", "exitstatus": "OK"})
	case strings.Contains(p, "/tasks/") && strings.HasSuffix(p, "/log"):
		u, _ := url.PathUnescape(parts[3])
		all, _ := d.vzdumpLog(u)
		n := len(all)
		lg := []map[string]any{}
		for i, l := range all[:n] {
			lg = append(lg, map[string]any{"n": i + 1, "t": l})
		}
		return js(lg)
	}
	// działania
	if method == "DELETE" && len(parts) == 4 && parts[2] == "tasks" {
		u, _ := url.PathUnescape(parts[3])
		if d.tstop == nil {
			d.tstop = map[string]time.Time{}
		}
		d.tstop[u] = time.Now()
		return js(nil)
	}
	if method == "POST" || method == "DELETE" {
		var vms []string
		id, typ := "", "zadanie"
		if len(parts) >= 4 {
			id = parts[3]
		}
		switch {
		case strings.HasSuffix(p, "/vzdump"):
			id, typ = form.Get("vmid"), "vzdump"
			vms = strings.Split(id, ",")
			if id == "" {
				vms = []string{"101", "102", "107", "111", "112", "1001"}
			}
			if strings.Contains(id, ",") || id == "" { // zadanie na kilka maszyn: Proxmox nie podaje numeru
				id = ""
			}
		case strings.Contains(p, "/status/"):
			typ = "vz" + parts[len(parts)-1]
		case strings.HasSuffix(p, "/rollback"):
			typ = "vzrollback"
		case method == "DELETE":
			typ = "vzdelsnapshot"
			name := parts[len(parts)-1]
			var keep []string
			for _, s := range d.snaps[id] {
				if s != name {
					keep = append(keep, s)
				}
			}
			d.snaps[id] = keep
		case strings.HasSuffix(p, "/snapshot"):
			typ = "vzsnapshot"
			d.snaps[id] = append(d.snaps[id], form.Get("snapname"))
		}
		u := fmt.Sprintf("UPID:pve1:%08X:%08X:%08X:%s:%s:baldur@pve!baldur:", now%99999, now%77777, now, typ, id)
		d.tasks[u] = time.Now()
		if vms != nil {
			if d.tvm == nil {
				d.tvm = map[string][]string{}
			}
			d.tvm[u] = vms
		}
		d.tlog = append(d.tlog, map[string]any{"upid": u, "type": typ, "id": id, "starttime": now, "user": "baldur@pve!baldur"})
		return js(u)
	}
	return nil, fmt.Errorf("Proxmox odmówił: brak %s", p)
}

// node0 – ścieżka /nodes/<węzeł>/status (a nie status maszyny)
func node0(parts []string) bool {
	return len(parts) == 3 && parts[0] == "nodes" && parts[2] == "status"
}

// demoBk – nazwa kopii jak na serwerze kopii (czas w UTC)
func demoBk(id string, at int64) string {
	return "pbs:backup/ct/" + id + "/" + time.Unix(at, 0).UTC().Format(time.RFC3339)
}

// demoWan – tydzień opóźnień łącza z wieczornym tłokiem, pojedynczymi skokami i krótką przerwą dziś i przedwczoraj
func demoWan() [][2]float64 {
	now := time.Now().Unix()
	var out [][2]float64
	for m := int64(7*24*60 - 1); m >= 0; m-- {
		t := now - m*60
		v := 12 + math.Sin(float64(t)/900) + 5*math.Max(0, math.Sin(float64(t%86400)/86400*2*math.Pi+2.4))
		switch h := (t / 60) * 7919 % 997; {
		case h < 6:
			v += 25 + float64(h)*6
		case h < 200:
			v += float64(h) / 90
		}
		if m >= 230 && m < 242 || m >= 3000 && m < 3041 {
			v = -1
		}
		out = append(out, [2]float64{float64(t), math.Round(v*10) / 10})
	}
	return out
}

// demoEpoch – stały punkt czasu, żeby nazwy kopii nie zmieniały się między odczytami
var demoEpoch = time.Now().Unix()

// demoDiskTemps – trzy tygodnie: dzień cieplejszy od nocy, nocna kopia podgrzewa dyski
func demoDiskTemps(ts []string) (map[string]map[string]string, map[string][][2]int64) {
	dev, pts := map[string]map[string]string{}, map[string][][2]int64{}
	add := func(t, d string, base float64) {
		if dev[t] == nil {
			dev[t] = map[string]string{}
		}
		dev[t][d] = d
		now, step := time.Now().Unix(), int64(1800)
		for at := now - 21*86400; at <= now; at += step {
			if at > now-2*86400 {
				step = 300
			}
			h := float64(at%86400) / 3600
			v := base + 2.5*math.Sin((h-9)/24*2*math.Pi) + math.Sin(float64(at)/5000)
			if h > 0.5 && h < 2.5 {
				v += 9
			}
			pts[t+"|"+d] = append(pts[t+"|"+d], [2]int64{at, int64(math.Round(v))})
		}
	}
	for _, t := range ts {
		switch {
		case strings.Contains(t, "nas"):
		case strings.Contains(t, "pbs"):
			add(t, "sda", 37)
		default:
			add(t, "nvme0n1", 43)
			add(t, "sda", 29)
		}
	}
	return dev, pts
}

var demoProtSet = map[string]bool{}

func demoProt(v string, def bool) int {
	if x, ok := demoProtSet[v]; ok {
		def = x
	}
	if def {
		return 1
	}
	return 0
}

func demoNote(id string) string {
	if n := map[string]string{"104": "wiki", "118": "old-shop"}[id]; n != "" {
		return n + " " + id
	}
	return "ct" + id + ", nocny"
}
