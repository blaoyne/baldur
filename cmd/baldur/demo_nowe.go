package main

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"sync"
)

// Pokaz: stan dysków, znaczniki, wgrywanie plików i obrazy Dockera

func demoImgs(out func(string)) {
	c := func(n, img, id, svc string) {
		out("C|/" + n + "|" + img + "|" + id + "|/opt/media|media|" + svc + "|/opt/media/docker-compose.yml|")
	}
	c("immich_server", "ghcr.io/immich-app/immich-server:v4", "i1", "immich-server")
	c("immich_postgres", "ghcr.io/immich-app/postgres:19-vectorchord1.5.0", "i2", "database")
	c("sonarr", "lscr.io/linuxserver/sonarr:latest", "i1", "sonarr")
	c("radarr", "lscr.io/linuxserver/radarr:latest", "i1", "radarr")
	out("C|/stary_test|nginx:latest|i1|||||")
	out("C|/portal|ghcr.io/example/portal:latest|i1|/data/compose/3|portal|web|/data/compose/3/docker-compose.yml|")
	out("F|/opt/media/docker-compose.yml")
}

var demoTag = struct {
	sync.Mutex
	style string
	on    map[string]string
}{style: "color-map=prod:c0392b", on: map[string]string{"lxc:101": "docker;media;prod;torrent;vlan10", "lxc:102": "docker;prod", "qemu:1001": "prod"}}

func demoTags(id, def string) string {
	demoTag.Lock()
	defer demoTag.Unlock()
	if t, ok := demoTag.on[id]; ok {
		return t
	}
	return def
}

var demoGone = map[string]bool{}
var reDemoSet = regexp.MustCompile(`(pct|qm) set (\d+) (?:--tags '([^']*)'|(--delete tags))`)
var reDemoStyle = regexp.MustCompile(`--tag-style '([^']*)'`)

func (d *demo) demo413(ctx context.Context, spec, cmd string, stdin []byte, out func(string)) (int, bool) {
	say := func(ms int, l ...string) {
		for _, x := range l {
			d.sleep(ctx, ms)
			out(x)
		}
	}
	switch {
	case strings.Contains(cmd, "vlan_filtering"):
		d.sleep(ctx, 900)
		say(0, "I|eno1|eth|1|10000|3c:ec:ef:00:00:01|vmbr6|", "I|eno2|eth|0|-1|3c:ec:ef:00:00:02||", "I|eno3|eth|0|-1|3c:ec:ef:00:00:03||", "I|eno4|eth|1|10000|3c:ec:ef:00:00:04|vmbr9|", "I|enp4s0|eth|0|-1|3c:ec:ef:00:00:05|vmbr1|", "I|enp8s0|eth|1|1000|3c:ec:ef:00:00:09|vmbr0|",
			"I|vmbr6|bridge|1|10000|3c:ec:ef:00:00:01||0", "I|vmbr9|bridge|1|10000|3c:ec:ef:00:00:04||1", "I|vmbr0|bridge|1|1000|3c:ec:ef:00:00:09||1", "I|vmbr1|bridge|0||3c:ec:ef:00:00:05||0", "A|vmbr0|192.168.50.179/24", "R|vmbr0|192.168.50.100")
		for i, m := range [][4]string{{"101", "media", "vmbr9", "10"}, {"102", "docker", "vmbr9", "10"}, {"107", "proxy", "vmbr0", ""}, {"109", "git", "vmbr0", ""}, {"111", "web", "vmbr9", "20"}, {"119", "panel", "vmbr0", ""}} {
			t, ip := "", fmt.Sprintf("192.168.50.%d/24", 151+i)
			if m[3] != "" {
				t, ip = ",tag="+m[3], fmt.Sprintf("10.10.%s.%d/24", m[3], 21+i)
			}
			run := "1"
			if m[0] == "109" {
				run = "0"
			}
			say(0, "M|lxc|"+m[0]+"|"+run+"|"+m[1], fmt.Sprintf("C|net0|name=eth0,bridge=%s,hwaddr=BC:24:11:00:00:%02d,ip=%s%s", m[2], i+10, ip, t))
			if m[0] == "101" {
				say(0, "C|net1|name=eth1,bridge=vmbr6,hwaddr=BC:24:11:00:00:20,ip=dhcp", "L|eth1|192.168.60.52/24")
			}
		}
		say(0, "M|qemu|1001|1|homeassistant", "C|net0|virtio=BC:24:11:00:00:30,bridge=vmbr9,tag=20", `J|[{"hardware-address":"bc:24:11:00:00:30","ip-addresses":[{"ip-address":"10.10.20.30","prefix":24}]}]`, "@end")
		return 0, true
	case strings.Contains(cmd, "@nosmart"):
		d.sleep(ctx, 500)
		if strings.Contains(spec, "nas") {
			say(0, "@d sda 234441648 0 KINGSTON SA400", "@nosmart", "@end")
			return 0, true
		}
		if strings.Contains(spec, "pbs") {
			say(0, "@d sda 11721045168 1 ST6000VN001", `@j {"model_name":"ST6000VN001-2BB186","serial_number":"DEMO0003","smart_status":{"passed":true},"temperature":{"current":38},"power_on_time":{"hours":31200},"power_cycle_count":44,"ata_smart_attributes":{"table":[{"id":5,"name":"Reallocated_Sector_Ct","value":100,"raw":{"value":8,"string":"8"}},{"id":197,"name":"Current_Pending_Sector","value":100,"raw":{"value":0,"string":"0"}}]}}`, "@end")
			return 0, true
		}
		say(0, "@d nvme0n1 3907029168 0 Samsung", `@j {"model_name":"Samsung SSD 980 PRO 2TB","serial_number":"DEMO0001","smart_status":{"passed":true},"temperature":{"current":44},"power_on_time":{"hours":14100},"power_cycle_count":61,"nvme_smart_health_information_log":{"available_spare":100,"available_spare_threshold":10,"percentage_used":7,"data_units_written":182000000}}`,
			"@d sda 937703088 0 INTEL", `@j {"model_name":"INTEL SSDSC2KB480G8","serial_number":"DEMO0002","smart_status":{"passed":true},"temperature":{"current":29},"power_on_time":{"hours":40210},"power_cycle_count":23,"logical_block_size":512,"ata_smart_attributes":{"table":[{"id":5,"name":"Reallocated_Sector_Ct","value":100,"raw":{"value":0,"string":"0"}},{"id":233,"name":"Media_Wearout_Indicator","value":96,"raw":{"value":0,"string":"0"}},{"id":241,"name":"Host_Writes_32MiB","value":100,"raw":{"value":3100000,"string":"3100000"}}]}}`, "@end")
		return 0, true
	case strings.Contains(cmd, "@style /p"):
		demoTag.Lock()
		l := []string{"@style " + demoTag.style}
		for k, v := range demoTag.on {
			l = append(l, "@t "+k+" "+v)
		}
		demoTag.Unlock()
		say(0, append(l, "@end")...)
		return 0, true
	case strings.Contains(cmd, "--tags '") || strings.Contains(cmd, "--delete tags") || strings.Contains(cmd, "tag-style"):
		d.sleep(ctx, 500)
		demoTag.Lock()
		for _, m := range reDemoSet.FindAllStringSubmatch(cmd, -1) {
			demoTag.on[map[string]string{"pct": "lxc:", "qm": "qemu:"}[m[1]]+m[2]] = m[3]
		}
		if m := reDemoStyle.FindStringSubmatch(cmd); m != nil {
			demoTag.style = m[1]
		}
		demoTag.Unlock()
		return 0, true
	case strings.Contains(cmd, ".baldur-") || strings.Contains(cmd, "@nodir"): // wgrywanie: naprawdę, ale w katalogu pokazu
		cmd = strings.ReplaceAll(cmd, "/root", "/tmp/baldur-pokaz")
		_ = exec.Command("mkdir", "-p", "/tmp/baldur-pokaz").Run()
		if _, c, ok := strings.Cut(cmd, " -- "); ok && strings.HasPrefix(cmd, "pct exec") {
			cmd = c
		}
		c := exec.CommandContext(ctx, "sh", "-c", cmd)
		c.Stdin = strings.NewReader(string(stdin))
		b, _ := c.CombinedOutput()
		for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			out(strings.ReplaceAll(l, "/tmp/baldur-pokaz", "/root"))
		}
		return c.ProcessState.ExitCode(), true
	case strings.Contains(string(stdin), `echo "@none"`):
		f := strings.Fields(cmd)
		id := f[len(f)-1]
		d.sleep(ctx, 500)
		if demoGone[id] {
			say(0, "@none", "@end")
			return 0, true
		}
		say(0, "@snaps 1", "@c hostname: "+demoCtName(id), "@c rootfs: local-lvm:vm-"+id+"-disk-0,size=8G", "@c mp0: local-lvm:vm-"+id+"-disk-1,mp=/dane,size=20G", "@c mp1: /mnt/nas/media,mp=/media", "@st stopped", "@jobs 1", "@end")
		return 0, true
	case d.stack(ctx, string(stdin), say):
		return 0, true
	case strings.Contains(cmd, "/feature --feature snapshot"):
		say(200, `{"hasFeature":`+map[bool]string{true: "0", false: "1"}[strings.Contains(cmd, "/lxc/109/")]+`}`)
		return 0, true
	case cmd == "cat /etc/pve/.vmlist":
		say(200, `{"version":1,"ids":{"101":{},"102":{},"107":{},"109":{},"111":{},"112":{},"1001":{}}}`)
		return 0, true
	case strings.HasPrefix(cmd, "pct destroy "):
		say(500, `  Logical volume "vm-112-disk-0" successfully removed`, `  Logical volume "vm-112-disk-1" successfully removed`, "purging CT from related configurations..")
		demoGone[strings.Fields(cmd)[2]] = true
		return 0, true
	case strings.Contains(string(stdin), "pvesm extractconfig"):
		f := strings.Fields(cmd)
		id := f[len(f)-2]
		name, extra := demoCtName(id), []string{}
		if id == "101" {
			extra = []string{"@c mp0: /mnt/nas/media,mp=/media", "@b mp0: /mnt/nas/media,mp=/media"}
		}
		if id == "109" {
			extra = []string{"@c mp0: local-lvm:vm-109-disk-1,mp=/repo,size=64G", "@b mp0: local-lvm:vm-109-disk-1,mp=/repo,size=64G"}
		}
		d.sleep(ctx, 900)
		if n := map[string]string{"104": "wiki", "118": "old-shop"}[id]; n != "" {
			say(0, "@b hostname: "+n, "@b rootfs: local-lvm:vm-"+id+"-disk-0,size=16G", `@next "120"`, `@sto [{"storage":"local-lvm","type":"lvmthin","avail":1029654839296}]`, "@end")
			return 0, true
		}
		say(0, append([]string{"@have 1", "@c hostname: " + name, "@c rootfs: local-lvm:vm-" + id + "-disk-0,size=32G", "@st running", "@b hostname: " + name, "@b rootfs: local-lvm:vm-" + id + "-disk-0,size=32G"}, extra...)...)
		say(0, `@next "120"`, `@sto [{"storage":"local-lvm","type":"lvmthin","avail":1029654839296},{"storage":"pve-store","type":"dir","avail":812345678900}]`, "@end")
		return 0, true
	case strings.Contains(cmd, "baldur-przywroc-"):
		demoRestore = string(stdin)
		return 0, true
	case strings.Contains(string(stdin), "baldur-przywroc-"):
		f := strings.Fields(cmd)
		id := f[len(f)-2]
		if strings.Contains(demoRestore, "--force 1") {
			say(700, "@@ Zatrzymanie CT "+id)
			say(1500, "@@ Przywracanie CT "+id, "recovering backed-up configuration from 'pbs:backup/ct/"+id+"'", "Logical volume \"vm-"+id+"-disk-0\" created.", "restoring 'pbs:backup/ct/"+id+"' now..", "progress 20% (155.1 MiB of 775.8 MiB in 3s)", "progress 60% (465.4 MiB of 775.8 MiB in 8s)", "restore complete (775.804 MiB processed in 12.5s, average 62.303 MiB/s)")
			say(1200, "@@ Uruchomienie")
			return 0, true
		}
		say(700, "@@ Przywracanie do CT "+id)
		say(1500, "recovering backed-up configuration", "Logical volume \"vm-"+id+"-disk-0\" created.", "restoring now..", "progress 30% (232.7 MiB of 775.8 MiB in 4s)", "progress 70% (543.0 MiB of 775.8 MiB in 9s)", "restore complete (775.804 MiB processed in 12.5s, average 62.303 MiB/s)")
		say(700, "@@ Odłączenie od sieci i od katalogów hosta", "net0: odłączona")
		return 0, true
	case strings.HasPrefix(cmd, "pct snapshot"), strings.HasPrefix(cmd, "vzdump "):
		say(900, "Logical volume created.")
		return 0, true
	case strings.Contains(cmd, `sh -c 'f=$(mktemp)`) && strings.Contains(string(stdin), "docker compose --progress plain \"${A[@]}\""):
		s := string(stdin)
		i := strings.Index(s, "\nS=(")
		n := strings.ReplaceAll(strings.TrimSpace(strings.SplitN(s[i+4:], ")", 2)[0]), "'", "")
		say(900, "@@ Pobieranie: "+n, " Image pulling", " 23044ebffeaa Pulling fs layer 0B", " 2079e6235c79 Pulling fs layer 0B", " 2079e6235c79 Extracting 5B", " 2079e6235c79 Extracting 6B", " 23044ebffeaa Pull complete 0B", " 2079e6235c79 Pull complete 0B", " Image pulled", "@@ Uruchamianie: "+n, " Container recreated", " Container started", "@@ Sprawdzenie", "stary obraz usunięty", "@ok")
		return 0, true
	}
	return 0, false
}

var demoRestore string

func demoCtName(id string) string {
	if n := map[string]string{"101": "media", "102": "docker", "107": "proxy", "109": "git", "111": "web", "112": "tools", "119": "panel"}[id]; n != "" {
		return n
	}
	return "ct" + id
}
