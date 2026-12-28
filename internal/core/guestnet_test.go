package core

import (
	"os/exec"
	"testing"
)

func TestGuestNets(t *testing.T) {
	l := confNets([]byte(`{"hostname":"x","net1":"virtio=BC:24:11:00:00:02,bridge=vmbr1,firewall=1","ipconfig1":"ip=10.0.1.5/24,gw=10.0.1.1","net10":"name=eth9,bridge=b,ip=manual","net0":"name=eth0,bridge=vmbr0,hwaddr=BC:24:11:00:00:01,ip=dhcp,tag=10,type=veth"}`))
	if len(l) != 3 || l[0].Name != "eth0" || !l[0].DHCP || l[0].VLAN != 10 || l[0].MAC != "bc:24:11:00:00:01" || l[1].Name != "net1" || l[1].IP != "10.0.1.5/24" || l[1].GW != "10.0.1.1" || l[1].MAC != "bc:24:11:00:00:02" || l[2].IP != "" {
		t.Fatalf("%+v", l)
	}
	if m := liveIPs([]byte(`[{"name":"lo","hwaddr":"00:00:00:00:00:00","inet":"127.0.0.1/8"},{"name":"eth0","hwaddr":"bc:24:11:00:00:01","inet":"10.0.0.7/24"}]`)); m["bc:24:11:00:00:01"] != "10.0.0.7/24" {
		t.Fatal(m)
	}
	ag := `[{"name":"eth0","hardware-address":"BC:24:11:00:00:01","ip-addresses":[{"ip-address":"fe80::1","ip-address-type":"ipv6","prefix":64},{"ip-address":"10.0.0.8","ip-address-type":"ipv4","prefix":24}]}]`
	for _, s := range []string{ag, `{"result":` + ag + `}`} {
		if m := liveIPs([]byte(s)); m["bc:24:11:00:00:01"] != "10.0.0.8/24" {
			t.Fatal(m)
		}
	}
	var h []GuestNet
	for _, s := range []string{"N|eno1|10.0.0.2/24|", "N|docker0|172.17.0.1/16|0", "N|eno1.20|10.0.20.2/24|1", "G|eno1|10.0.0.1"} {
		h = hostNetLine(h, s)
	}
	if len(h) != 2 || h[0].GW != "10.0.0.1" || h[0].DHCP || h[1].VLAN != 20 || !h[1].DHCP {
		t.Fatalf("%+v", h)
	}
	if v := viewApps(&Apps{Nets: h}); v.Nets != nil {
		t.Fatal("podgląd widzi adresy")
	}
}

func TestHostNet(t *testing.T) {
	r, err := parseHostNet([]string{"I|eno1|eth|1|10000|aa:aa:aa:aa:aa:01|vmbr0|", "I|eno2|eth||-1|aa:aa:aa:aa:aa:02||", "I|vmbr0|bridge|1|10000|aa:aa:aa:aa:aa:01||1",
		"A|vmbr0|10.0.0.2/24", "R|vmbr0|10.0.0.1",
		"M|qemu|200|1|haos", "C|net0|virtio=BC:24:11:00:00:09,bridge=vmbr0,tag=20", `J|[{"name":"eth0","hardware-address":"bc:24:11:00:00:09","ip-addresses":[{"ip-address":"10.0.20.9","ip-address-type":"ipv4","prefix":24}]}]`,
		"M|lxc|101|1|media", "C|net0|name=eth0,bridge=vmbr0,hwaddr=BC:24:11:00:00:01,ip=dhcp", "L|eth0@if7|10.0.0.77/24", "L|docker0|172.17.0.1/16", "M|lxc|102|0|stoi", "@end"})
	if err != nil || len(r.Ifs) != 3 || r.Ifs[0].In != "vmbr0" || r.Ifs[0].Speed != 10000 || r.Ifs[1].Up || !r.Ifs[2].Aware || r.Ifs[2].GW != "10.0.0.1" || len(r.Ifs[2].IPs) != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	g := r.Guests
	if len(g) != 3 || g[0].Name != "media" || g[0].Nets[0].IP != "10.0.0.77/24" || !g[0].Nets[0].DHCP || g[1].Run || g[2].Nets[0].IP != "10.0.20.9/24" || g[2].Nets[0].VLAN != 20 {
		t.Fatalf("%+v", g)
	}
	for _, c := range []string{hostNetMapCmd, hostNetCmd} {
		if o, err := exec.Command("sh", "-n", "-c", c).CombinedOutput(); err != nil {
			t.Fatal(string(o))
		}
	}
	b, _ := exec.Command("sh", "-c", hostNetMapCmd).Output()
	if _, err := parseHostNet(splitLines(string(b))); err != nil {
		t.Fatal(string(b))
	}
}

func splitLines(s string) (l []string) {
	for s != "" {
		i := 0
		for i < len(s) && s[i] != '\n' {
			i++
		}
		l = append(l, s[:i])
		s = s[min(i+1, len(s)):]
	}
	return
}
