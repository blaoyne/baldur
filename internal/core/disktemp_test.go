package core

import (
	"os/exec"
	"strings"
	"testing"
)

func TestDiskTempTake(t *testing.T) {
	b := &dtBox{loaded: true, Dev: map[string]map[string]string{}, Pts: map[string][][2]int64{}}
	b.take("h", []string{"@t nvme0n1 AAA 49", "@t nvme1n1 BBB 51", "@t sda CCC -", "@end"}, 1000)
	b.take("h", []string{"@t nvme0n1 BBB 52", "@t nvme1n1 AAA 48", "@end"}, 1300) // po restarcie zamieniły się nazwami
	b.take("h", []string{"@t nvme0n1 BBB 90"}, 1600)                              // urwane
	if p := b.Pts["h|AAA"]; len(p) != 2 || p[1] != [2]int64{1300, 48} {
		t.Fatalf("AAA: %v", p)
	}
	if p := b.Pts["h|BBB"]; len(p) != 2 || p[1][1] != 52 || b.Dev["h"]["nvme0n1"] != "BBB" {
		t.Fatalf("BBB: %v %v", p, b.Dev)
	}
	if len(b.Pts["h|CCC"]) != 0 {
		t.Fatal("dysk bez odczytu nie ma mieć punktu")
	}
}

func TestDiskTempThin(t *testing.T) {
	now := int64(100 * 86400)
	var p [][2]int64
	for at := now - 40*86400; at <= now; at += 300 {
		p = append(p, [2]int64{at, 40 + at/300%2})
	}
	q := dtThin(p, now)
	if q[0][0] < now-dtKeep || len(q) > 2300 || len(q) < 2100 || q[len(q)-1] != p[len(p)-1] {
		t.Fatalf("po odchudzeniu %d punktów, pierwszy %v", len(q), q[0])
	}
	if r := dtThin(q, now); len(r) != len(q) {
		t.Fatalf("drugie odchudzenie zmieniło liczbę: %d → %d", len(q), len(r))
	}
	for i := 1; i < len(q); i++ {
		if q[i][0] <= q[i-1][0] {
			t.Fatal("czas nie rośnie")
		}
	}
}

func TestDiskTempCmdSyntax(t *testing.T) {
	sh, err := exec.LookPath("dash")
	if err != nil {
		if sh, err = exec.LookPath("sh"); err != nil {
			t.Skip("bez powłoki")
		}
	}
	if out, err := exec.Command(sh, "-n", "-c", diskTempCmd).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	out, err := exec.Command(sh, "-c", `printf '%s' '{"temperature": {"current": 38, "x":1}}' | tr -d ' \n' | sed -n 's/.*"temperature":{"current":\([0-9]*\).*/\1/p'`).Output()
	if err != nil || strings.TrimSpace(string(out)) != "38" {
		t.Fatalf("temperatura z smartctl: %q %v", out, err)
	}
}
