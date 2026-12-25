package core

import (
	"context"
	"encoding/base64"
	"io"
	"strconv"
	"strings"
	"testing"
)

type echoConn struct {
	pr *io.PipeReader
	pw *io.PipeWriter
}

func (e *echoConn) Read(b []byte) (int, error)  { return e.pr.Read(b) }
func (e *echoConn) Write(b []byte) (int, error) { go e.pw.Write(b); return len(b), nil }
func (e *echoConn) Resize(int, int) error       { return nil }
func (e *echoConn) Close() error                { return e.pw.Close() }

func TestTerm(t *testing.T) {
	a, _ := newTestApp(t)
	old := ShellFunc
	defer func() { ShellFunc = old }()
	var gotSpec, gotCmd string
	ShellFunc = func(spec, cmd string, c, r int) (TermConn, error) {
		gotSpec, gotCmd = spec, cmd
		pr, pw := io.Pipe()
		return &echoConn{pr, pw}, nil
	}
	if _, err := a.TermOpen("ct:12;rm", 80, 24); err == nil {
		t.Fatal("zły numer kontenera przeszedł")
	}
	if _, err := a.TermOpen("host:root@obcy", 80, 24); err == nil {
		t.Fatal("host spoza ustawień przeszedł")
	}
	r, err := a.TermOpen("ct:101", 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	if gotSpec != a.Config().Pve || gotCmd != "exec pct enter 101" {
		t.Fatalf("zła powłoka: %q %q", gotSpec, gotCmd)
	}
	id := r["id"].(string)
	if err := a.TermWrite(id, "ąb\r"); err != nil {
		t.Fatal(err)
	}
	var got string
	var from int64
	for !strings.Contains(got, "ąb") {
		res, err := a.TermRead(id, from)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := base64.StdEncoding.DecodeString(res["data"].(string))
		got += string(b)
		from = res["next"].(int64)
	}
	a.TermClose(id)
	if len(a.Terms()) != 0 {
		t.Fatal("sesja nie zamknięta")
	}
}

func TestDiskScanParse(t *testing.T) {
	run := func(_ context.Context, cmd string) ([]string, error) {
		switch {
		case strings.Contains(cmd, "df -B1"):
			return []string{"/dev/sda1 34359738368 15032385536 17448304640 /"}, nil
		case strings.Contains(cmd, " du -x "):
			return []string{"##/", "1073741824\t/var/log", "2147483648\t/var", "3221225472\t/"}, nil
		}
		return nil, nil
	}
	r, err := diskScan(context.Background(), run, "/")
	if err != nil {
		t.Fatal(err)
	}
	if r.Tree.B != 3221225472 || len(r.Tree.K) != 1 || r.Tree.K[0].P != "/var" || len(r.Disks) != 1 {
		t.Fatalf("drzewo: %+v", r.Tree)
	}
}

func TestParseSpeed(t *testing.T) {
	var l []string
	for i := 0; i <= 22; i++ {
		l = append(l, "@d "+strconv.Itoa(i*500)+" "+strconv.Itoa(i*6_250_000)) // 100 Mbit/s
	}
	for i := 0; i <= 22; i++ {
		l = append(l, "@u "+strconv.Itoa(i*500)+" "+strconv.Itoa(i*625_000)) // 10 Mbit/s
	}
	l = append(l, "@rtt 0.041", "@probe https://fsn1-speed.hetzner.com/10GB.bin 206 5000000", "@curl d 4 1237500000 206×4,", "@end")
	r := parseSpeed(l)
	if r.Probe != "Hetzner fsn1 206 5000000" || r.CurlD != "4 zapytań, 1238 MB (900 Mbit/s), kody 206×4" {
		t.Fatalf("%q / %q", r.Probe, r.CurlD)
	}
	if r.Err != "" || int(r.Down/1e6+0.5) != 100 || int(r.Up/1e6+0.5) != 10 || int(r.RTT) != 41 || len(r.DS) != 22 {
		t.Fatalf("%+v", r)
	}
	if r2 := parseSpeed([]string{"@err brak curl"}); r2.Err != "brak curl" {
		t.Fatal(r2.Err)
	}
}

func TestParseOokla(t *testing.T) {
	l := []string{"@ookla",
		`@j {"type":"testStart","isp":"Example ISP","interface":{"name":"vmbr0"},"server":{"name":"Example Net","location":"Berlin"}}`,
		`@j {"type":"ping","ping":{"latency":21.9,"progress":1}}`,
		`@j {"type":"download","download":{"bandwidth":100000000,"progress":0.5}}`,
		`@j {"type":"upload","upload":{"bandwidth":7000000,"progress":0.5}}`,
		`@j {"type":"result","ping":{"latency":21.95},"download":{"bandwidth":113781250},"upload":{"bandwidth":6973750},"result":{"url":"https://www.speedtest.net/result/c/x"}}`,
		"@end"}
	r := parseSpeed(l)
	if r.Err != "" || !r.Ookla || int(r.Down/1e6+0.5) != 910 || int(r.Up/1e6*10+0.5) != 558 || r.Server != "Example Net, Berlin" || r.Dev != "vmbr0" || len(r.DS) != 1 {
		t.Fatalf("%+v", r)
	}
	if e := parseSpeed([]string{"@ookla", `@j {"type":"log","level":"error","message":"Cannot open socket"}`, "@end"}); !strings.Contains(e.Err, "Cannot open socket") {
		t.Fatal(e.Err)
	}
}
