package core

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type pipeConn struct {
	io.WriteCloser
	out io.ReadCloser
	cmd *exec.Cmd
}

func (p *pipeConn) Read(b []byte) (int, error) { return p.out.Read(b) }

// jak zerwana sesja SSH: maszyna widzi tylko zamknięte wejście i wyjście, nikt nie zabija procesów
func (p *pipeConn) Close() error { p.WriteCloser.Close(); return p.out.Close() }

func localStream(env ...string) func(string, string) (io.ReadWriteCloser, error) {
	return func(_, cmd string) (io.ReadWriteCloser, error) {
		c := exec.Command("sh", "-c", cmd)
		c.Env = append(os.Environ(), env...)
		in, _ := c.StdinPipe()
		r, w, _ := os.Pipe()
		c.Stdout, c.Stderr = w, w
		if err := c.Start(); err != nil {
			return nil, err
		}
		w.Close()
		go func() { _ = c.Wait() }()
		return &pipeConn{in, r, c}, nil
	}
}

// udawany docker: „logs” ma swój znak w argumentach, żeby dało się policzyć procesy
const fakeDockLogs = `#!/bin/bash
for x; do n=$x; done
case "$1" in
inspect) [ -e "$FD/$n" ] || { echo "Error response from daemon: No such container: $n" >&2; exit 1; }; cat "$FD/$n" ;;
logs) echo "$*" >> "$FD/wywolania"
  case "$n" in
  cichy) echo "2026-12-28T10:00:00.5Z jedna linia"; exec -a "dockerlogs-$FD" sleep 300 ;;
  stoi) echo "2026-12-28T10:00:00Z start"; echo "2026-12-28T10:00:01Z \e[31mpadło\e[0m" | sed 's/\\e/\x1b/g'; exit 0 ;;
  wraca) if [ -e "$FD/raz" ]; then echo "2026-12-28T10:00:09Z drugie życie"; echo "t3 exited 1" > "$FD/wraca"; else touch "$FD/raz"; echo "2026-12-28T10:00:00Z pierwsze życie"; echo "t2 running 0" > "$FD/wraca"; fi; exit 0 ;;
  gaduła|duzy) yes "2026-12-28T10:00:00Z $(printf 'x%.0s' {1..200})" ;;
  esac ;;
esac
`

func dlogEnv(t *testing.T) (*App, string) {
	d := t.TempDir()
	_ = os.WriteFile(filepath.Join(d, "docker"), []byte(fakeDockLogs), 0o755)
	for n, s := range map[string]string{"cichy": "t1 running 0", "stoi": "t1 exited 137", "wraca": "t1 running 0", "duzy": "t1 running 0"} {
		_ = os.WriteFile(filepath.Join(d, n), []byte(s+"\n"), 0o644)
	}
	old := StreamFunc
	StreamFunc = localStream("FD="+d, "PATH="+d+":"+os.Getenv("PATH"))
	t.Cleanup(func() { StreamFunc = old })
	a := testApp(t, &localRun{})
	a.cfg.Pve, a.cfg.Extra = "root@pve1", "root@h1"
	return a, d
}

func dlogAll(t *testing.T, a *App, id string) (l []string, last map[string]any) {
	t.Helper()
	from := int64(0)
	for i := 0; i < 100; i++ {
		r, err := a.DlogRead(id, from)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range r["lines"].([][]any) {
			if len(x) == 3 {
				l = append(l, "[ponownie]")
			} else {
				l = append(l, fmt.Sprint(x[0], " ", x[1]))
			}
		}
		from = r["next"].(int64)
		if r["end"] == true {
			return l, r
		}
	}
	t.Fatal("brak końca")
	return nil, nil
}

func procs(pat string) int {
	out, _ := exec.Command("pgrep", "-fc", pat).Output()
	n := 0
	_, _ = fmt.Sscan(string(out), &n)
	return n
}

func TestDlogStopped(t *testing.T) {
	a, d := dlogEnv(t)
	o, err := a.DlogOpen("host:root@h1", "stoi", 5000)
	if err != nil {
		t.Fatal(err)
	}
	l, r := dlogAll(t, a, o["id"].(string))
	if len(l) != 2 || l[0] != "1798452000000 start" || !strings.Contains(l[1], "\x1b[31mpadło") || r["state"] != "exited" || r["code"] != 137 {
		t.Fatalf("%q %v", l, r)
	}
	if b, _ := os.ReadFile(filepath.Join(d, "wywolania")); string(b) != "logs -t --tail 5000 -f stoi\n" {
		t.Fatal(string(b))
	}
	// kontener uruchomiony ponownie jest czytany dalej, od chwili zatrzymania
	o, _ = a.DlogOpen("host:root@h1", "wraca", 200)
	l, r = dlogAll(t, a, o["id"].(string))
	if len(l) != 3 || l[1] != "[ponownie]" || !strings.HasSuffix(l[2], "drugie życie") || r["code"] != 1 {
		t.Fatalf("%q %v", l, r)
	}
	o, _ = a.DlogOpen("host:root@h1", "nie-ma", 200)
	if _, r = dlogAll(t, a, o["id"].(string)); !strings.Contains(r["why"].(string), "No such container") {
		t.Fatal(r)
	}
	for _, bad := range []string{"x; reboot", "-f", "", "a b", "$(id)"} {
		if _, err := a.DlogOpen("host:root@h1", bad, 200); err == nil {
			t.Fatal(bad)
		}
	}
	if _, err := a.DlogOpen("host:root@obcy", "stoi", 200); err == nil {
		t.Fatal("obca maszyna")
	}
}

func TestDlogNoLeftovers(t *testing.T) {
	a, d := dlogEnv(t)
	for i := 0; i < 20; i++ {
		o, err := a.DlogOpen("host:root@h1", "cichy", 200)
		if err != nil {
			t.Fatal(i, err)
		}
		r, _ := a.DlogRead(o["id"].(string), 0)
		if len(r["lines"].([][]any)) != 1 {
			t.Fatal(r)
		}
		_ = a.DlogClose(o["id"].(string))
		time.Sleep(20 * time.Millisecond)
	}
	for i := 0; procs("dockerlogs-"+d) > 0; i++ {
		if i > 50 {
			t.Fatal("zostały procesy docker logs: ", procs("dockerlogs-"+d))
		}
		time.Sleep(100 * time.Millisecond)
	}
	// limit na jedno połączenie, zwalniany po zamknięciu
	x, _ := a.DlogOpen("host:root@h1", "cichy", 200)
	_, _ = a.DlogOpen("host:root@h1", "cichy", 200)
	if _, err := a.DlogOpen("host:root@h1", "cichy", 200); err == nil {
		t.Fatal("trzeci log na jednym połączeniu")
	}
	if _, err := a.DlogOpen("ct:101", "cichy", 200); err != nil {
		t.Fatal("inne połączenie:", err)
	}
	_ = a.DlogClose(x["id"].(string))
	time.Sleep(200 * time.Millisecond)
	if _, err := a.DlogOpen("host:root@h1", "cichy", 200); err != nil {
		t.Fatal(err)
	}
	for id := range a.dlogs.m {
		_ = a.DlogClose(id)
	}
	if r, _ := a.DlogRead(x["id"].(string), 0); r["gone"] != true {
		t.Fatal(r)
	}
}

func TestDlogFlood(t *testing.T) {
	a, _ := dlogEnv(t)
	o, err := a.DlogOpen("host:root@h1", "duzy", 200)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(2500 * time.Millisecond)
	d := a.dlogGet(o["id"].(string))
	d.mu.Lock()
	size, n, top := d.size, len(d.lines), d.base+int64(len(d.lines))
	d.mu.Unlock()
	if size > dlogBytes || n > dlogLines || top*200 > 4*dlogRate {
		t.Fatalf("bufor %d B, %d linii, przeczytane %d linii", size, n, top)
	}
	r, _ := a.DlogRead(o["id"].(string), 0)
	if r["lost"].(int64) == 0 || len(r["lines"].([][]any)) > dlogOutMax {
		t.Fatal(r["lost"], len(r["lines"].([][]any)))
	}
	_ = a.DlogClose(o["id"].(string))
}
