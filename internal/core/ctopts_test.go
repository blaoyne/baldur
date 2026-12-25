package core

import (
	"strings"
	"testing"
)

func TestCtPlan(t *testing.T) {
	lines := []string{
		`@j config {"arch":"amd64","cores":2,"features":"nesting=1","hostname":"web","memory":4096,"swap":512,"net0":"name=eth0,bridge=vmbr0,firewall=1,gw=192.168.50.1,hwaddr=BC:24:11:AA:BB:CC,ip=192.168.50.50/24,type=veth","onboot":1,"rootfs":"local-zfs:subvol-111-disk-0,size=32G","startup":"order=3","tags":"prod;web","unprivileged":1}`,
		`@j status {"status":"running"}`,
		`@j bridges [{"iface":"vmbr1"},{"iface":"vmbr0"}]`,
		`@cpus 12`,
	}
	cur, err := parseCtOpts(111, lines)
	if err != nil || cur.Cores != 2 || cur.Memory != 4096 || cur.IP != "192.168.50.50/24" || cur.Gateway != "192.168.50.1" || cur.DiskGB != 32 || !cur.Nesting || cur.Order != "3" || cur.Tags != "prod web" || !cur.Running || len(cur.Bridges) != 2 {
		t.Fatalf("%+v %v", cur, err)
	}
	w := *cur
	if ch, cmds, err := ctPlan(cur, &w); err != nil || len(ch) != 0 || len(cmds) != 0 {
		t.Fatalf("bez zmian: %v %v %v", ch, cmds, err)
	}
	w.Cores, w.Memory, w.Keyctl, w.IP, w.Gateway, w.DiskGB, w.Order, w.UpDelay, w.Desc, w.Tags = 4, 2048, true, "192.168.50.60/24", "192.168.50.1", 40, "", "30", "to jest 'test'", ""
	ch, cmds, err := ctPlan(cur, &w)
	if err != nil || len(cmds) != 2 {
		t.Fatalf("%v %v", cmds, err)
	}
	c := cmds[0]
	for _, want := range []string{"pct set 111 ", "--cores 4", "--memory 2048", "--features 'nesting=1,keyctl=1'", "--startup 'up=30'", "hwaddr=BC:24:11:AA:BB:CC", "ip=192.168.50.60/24", "firewall=1", `--description 'to jest '\''test'\'''`, "--delete 'tags'"} {
		if !strings.Contains(c, want) {
			t.Fatalf("brak %q w %s", want, c)
		}
	}
	if cmds[1] != "pct resize 111 rootfs 40G" {
		t.Fatal(cmds[1])
	}
	restart, risk := 0, 0
	for _, x := range ch {
		if x.Restart {
			restart++
		}
		if x.Risk != "" {
			risk++
		}
	}
	if restart != 1 || risk != 3 { // funkcje po restarcie; ryzyko: mniej RAM-u, sieć, dysk
		t.Fatalf("restart %d ryzyko %d: %+v", restart, risk, ch)
	}
	for name, mod := range map[string]func(o *CtOpts){
		"zmniejszenie dysku": func(o *CtOpts) { o.DiskGB = 16 },
		"brama poza siecią":  func(o *CtOpts) { o.IP, o.Gateway = "10.0.0.5/24", "192.168.50.1" },
		"obcy bridge":        func(o *CtOpts) { o.Bridge = "vmbr9" },
		"zła nazwa":          func(o *CtOpts) { o.Hostname = "web; rm -rf /" },
		"zły tag":            func(o *CtOpts) { o.Tags = "a$b" },
		"za dużo rdzeni":     func(o *CtOpts) { o.Cores = 64 },
		"zły DNS":            func(o *CtOpts) { o.DNS = "1.1.1.1;id" },
	} {
		x := *cur
		mod(&x)
		if _, _, err := ctPlan(cur, &x); err == nil {
			t.Fatalf("%s: przeszło", name)
		}
	}
}

func TestNodePlan(t *testing.T) {
	cur, err := parseNodeOpts([]string{"@name pve1", `@j dns {"dns1":"192.168.50.1","search":"example.com"}`, `@j time {"timezone":"Europe/Berlin"}`, `@j config {"description":"host"}`})
	if err != nil || cur.DNS1 != "192.168.50.1" || cur.Timezone != "Europe/Berlin" {
		t.Fatal(cur, err)
	}
	w := *cur
	w.DNS2, w.BootDelay, w.WOL, w.Timezone = "1.1.1.1", "30", "aa:bb:cc:dd:ee:ff", "Europe/Oslo"
	ch, cmds, err := nodePlan(cur, &w)
	if err != nil || len(ch) != 4 || len(cmds) != 3 || cmds[0] != "pvesh set /nodes/pve1/dns --search 'example.com' --dns1 '192.168.50.1' --dns2 '1.1.1.1'" ||
		!strings.Contains(cmds[1], "/time --timezone 'Europe/Oslo'") || cmds[2] != "pvesh set /nodes/pve1/config --startall-onboot-delay 30 --wakeonlan 'aa:bb:cc:dd:ee:ff'" {
		t.Fatalf("%v %v %v", ch, cmds, err)
	}
	for _, mod := range []func(o *NodeOpts){
		func(o *NodeOpts) { o.DNS1 = "" },
		func(o *NodeOpts) { o.DNS2 = "x; id" },
		func(o *NodeOpts) { o.Timezone = "../../etc/passwd" },
		func(o *NodeOpts) { o.WOL = "zz" },
		func(o *NodeOpts) { o.BootDelay = "9999" },
	} {
		x := *cur
		mod(&x)
		if _, _, err := nodePlan(cur, &x); err == nil {
			t.Fatalf("przeszło: %+v", x)
		}
	}
}
