package core

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSyslogParse(t *testing.T) {
	for _, c := range []struct{ in, host, app, msg string }{
		{"<30>Dec 29 03:07:01 UCG-Ultima dnsmasq-dhcp[2211]: DHCPACK(br0) 192.168.1.20\n", "UCG-Ultima", "dnsmasq-dhcp", "DHCPACK(br0) 192.168.1.20"},
		{"<4>Dec  9 03:07:01 UCG-Ultima [WAN_LOCAL-D-2147483647] DESCR=\"x\" IN=eth4 SRC=1.2.3.4", "UCG-Ultima", "", "[WAN_LOCAL-D-2147483647] DESCR=\"x\" IN=eth4 SRC=1.2.3.4"},
		{"<29>Dec 29 03:07:01 U6-Lite f492bfaabbcc,U6-Lite-6.7.1+15000: hostapd[99]: wifi0ap1: STA associated", "U6-Lite", "hostapd", "wifi0ap1: STA associated"},
		{"<34>1 2026-12-29T03:07:01.003Z nas app 12 ID47 [x@1 a=\"]\\\"\"] \ufeffstało się", "nas", "app", "stało się"},
		{"<34>1 2026-12-29T03:07:01Z - - - - - goły", "", "", "goły"},
		{"zwykły tekst", "", "", "zwykły tekst"},
		{"<13>Dec 29 03:07:01 a b\x1b[31m\x00\u202ec", "a", "", "b[31mc"},
	} {
		m, ok := parseSyslog([]byte(c.in))
		if !ok || m.Host != c.host || m.App != c.app || m.Msg != c.msg {
			t.Errorf("%q → %+v", c.in, m)
		}
	}
	if m, _ := parseSyslog([]byte("<30>Dec 29 03:07:01 a b: c")); m.Sev != 6 {
		t.Error(m)
	}
	m, _ := parseSyslog([]byte(`<14>Dec 29 03:07:01 UCG Ultima CEF:0|Ubiquiti|UniFi Network|9.3.33|544|Admin \| Access|8|UNIFIcategory=System Events UNIFIhost=Dom Router src=192.168.1.2 msg=Ktoś = wszedł do panelu`))
	if m.Host != "Dom Router" || m.App != "System Events" || m.Msg != "Ktoś = wszedł do panelu" || m.Sev != 3 || !strings.HasPrefix(m.Raw, "CEF:0|") {
		t.Errorf("%+v", m)
	}
	m, _ = parseSyslog([]byte(`<14>Dec 29 03:07:01 gw CEF:0|Ubiquiti|UniFi OS|5|1|adminActivity|1|msg="Ktoś viewed the Device list."`))
	if m.Msg != "Ktoś viewed the Device list." {
		t.Errorf("%+v", m)
	}
	for _, s := range []string{"", "\n", "<13>", "CEF:", "CEF:0|a|b", "<34>1 a b c d e [", `CEF:0|a|b|c|d|e|1|\`} { // śmieci nie mogą wywrócić programu
		parseSyslog([]byte(s))
	}
}

func FuzzSyslogParse(f *testing.F) {
	f.Add([]byte(`<14>Dec 29 03:07:01 h CEF:0|a|b|c|d|e|1|msg=x`))
	f.Fuzz(func(t *testing.T, b []byte) { parseSyslog(b) })
}

func TestSyslogServer(t *testing.T) {
	t.Setenv("BALDUR_HOME", t.TempDir())
	a := testApp(t, &localRun{})
	a.Mode = "web"
	defer a.syslogClose()
	a.SyslogStart()
	if v, err := a.Syslog("", "", 7, 0, 0); err != nil || v.On {
		t.Fatal(v, err)
	}
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	if a.SyslogSet(true, 514, 14) == nil || a.SyslogSet(true, port, 0) == nil {
		t.Fatal("złe ustawienia przeszły")
	}
	if err := a.SyslogSet(true, port, 14); err != nil {
		t.Fatal(err)
	}
	at := fmt.Sprintf("127.0.0.1:%d", port)
	u, _ := net.Dial("udp", at)
	fmt.Fprint(u, "<30>Dec 29 03:07:01 router dhcp[1]: pierwszy")
	c, err := net.Dial("tcp", at)
	if err != nil {
		t.Fatal(err)
	}
	two := "<27>Dec 29 03:07:01 ap wifi: trzeci"
	fmt.Fprintf(c, "<28>Dec 29 03:07:01 ap wifi: Drugi\n%d %s", len(two), two)
	wait := func(n int) *SysView {
		t.Helper()
		for i := 0; ; i++ {
			v, err := a.Syslog("", "", 7, 0, 0)
			if err != nil {
				t.Fatal(err)
			}
			if len(v.List) >= n {
				return v
			}
			if i > 200 {
				t.Fatalf("%+v", v)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	v := wait(3)
	if v.List[0].ID <= v.List[1].ID || len(v.Hosts) != 2 {
		t.Fatalf("%+v", v)
	}
	if r, _ := a.Syslog("drugi", "ap", 4, 0, 0); len(r.List) != 1 || r.List[0].Msg != "Drugi" {
		t.Fatalf("%+v", r)
	}
	if r, _ := a.Syslog("", "", 3, 0, 0); len(r.List) != 1 {
		t.Fatalf("%+v", r)
	}
	if r, _ := a.Syslog("", "", 7, v.List[1].ID, 0); len(r.List) != 1 {
		t.Fatalf("na żywo: %+v", r)
	}
	for i := range 700 {
		a.sys.add("192.168.1.9", fmt.Appendf(nil, "<30>Dec 29 03:07:01 nas x: %d", i))
	}
	p := wait(sysPage)
	seen := map[string]bool{}
	for k := 0; ; k++ { // strony bez powtórzeń i bez dziur
		for _, m := range p.List {
			if seen[m.Msg] {
				t.Fatal("powtórka", m.Msg)
			}
			seen[m.Msg] = true
		}
		if !p.More {
			break
		}
		p, _ = a.Syslog("", "", 7, 0, p.List[len(p.List)-1].ID)
	}
	if len(seen) != 703 {
		t.Fatal(len(seen))
	}
	// stary dzień znika, wpisy przeżywają restart
	_ = os.WriteFile(filepath.Join(syslogDir(), "2020-01-01.jsonl"), []byte("{}\n"), 0o600)
	a.SyslogStart()
	a.sys.add("192.168.1.9", []byte("<30>Dec 29 03:07:01 nas x: po starcie"))
	if fs := sysFiles(syslogDir()); len(fs) != 1 {
		t.Fatal(fs)
	}
	if r, _ := a.Syslog("nas", "", 7, 0, 0); len(r.List) != sysPage || r.List[0].Msg != "po starcie" {
		t.Fatal(r.List[0])
	}
	if err := a.SyslogSet(false, 0, 0); err != nil {
		t.Fatal(err)
	}
	if x, err := net.DialTimeout("tcp", at, time.Second); err == nil {
		x.Close()
		t.Fatal("port dalej otwarty")
	}
	if r, _ := a.Syslog("", "", 7, 0, 0); r.On || len(r.List) == 0 {
		t.Fatal("po wyłączeniu stare wpisy mają zostać", r.On, len(r.List))
	}
}

func TestSyslogOnlyHome(t *testing.T) {
	for s, want := range map[string]bool{"192.168.1.1:5": true, "10.0.0.1:5": true, "100.70.1.1:5": true, "[fd00::1]:5": true, "[::ffff:192.168.1.1]:5": true, "8.8.8.8:5": false, "[2a01::1]:5": false} {
		x, _ := net.ResolveUDPAddr("udp", s)
		if _, ok := homeAddr(x); ok != want {
			t.Error(s, ok)
		}
	}
}
