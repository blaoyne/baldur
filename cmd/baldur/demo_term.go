package main

// Tryb pokazowy: udawana powłoka (terminal) i udawane wyniki du/df/find (mapa dysku).

import (
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/blaoyne/baldur/internal/core"
)

type fakeShell struct {
	mu     sync.Mutex
	pr     *io.PipeReader
	pw     *io.PipeWriter
	line   []rune
	host   string
	closed bool
	ch     chan string
}

func (d *demo) shell(spec, cmd string, cols, rows int) (core.TermConn, error) {
	host := strings.TrimPrefix(spec[strings.Index(spec, "@")+1:], "")
	if i := strings.Index(host, "."); i > 0 {
		host = host[:i]
	}
	if id, ok := strings.CutPrefix(cmd, "exec pct enter "); ok {
		host = "ct" + id
		for _, c := range demoCts {
			if c.id == id {
				host = c.name
			}
		}
	}
	pr, pw := io.Pipe()
	f := &fakeShell{pr: pr, pw: pw, host: host, ch: make(chan string, 512)}
	go func() {
		for s := range f.ch {
			if _, err := pw.Write([]byte(s)); err != nil {
				break
			}
		}
		pw.Close()
	}()
	go func() {
		time.Sleep(150 * time.Millisecond)
		f.mu.Lock()
		defer f.mu.Unlock()
		f.out(fmt.Sprintf("Linux %s 6.8.12-4-pve #1 SMP PREEMPT_DYNAMIC x86_64\r\n\r\nTryb pokazowy Baldura – udawana powłoka (%dx%d).\r\nSpróbuj: ls, uptime, df -h, free -h, exit\r\n\r\n", host, cols, rows))
		f.prompt()
	}()
	return f, nil
}

// out – pod f.mu
func (f *fakeShell) out(s string) {
	if !f.closed {
		f.ch <- s
	}
}
func (f *fakeShell) prompt() { f.out("\x1b[1;32mroot@" + f.host + "\x1b[0m:\x1b[1;34m~\x1b[0m# ") }

func (f *fakeShell) Read(b []byte) (int, error) { return f.pr.Read(b) }
func (f *fakeShell) Resize(c, r int) error {
	return nil
}
func (f *fakeShell) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.closed {
		f.closed = true
		close(f.ch)
	}
	return nil
}

func (f *fakeShell) Write(b []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return 0, io.ErrClosedPipe
	}
	var echo strings.Builder
	for _, r := range string(b) {
		switch r {
		case '\r', '\n':
			echo.WriteString("\r\n")
			cmd := strings.TrimSpace(string(f.line))
			f.line = nil
			echo.WriteString(f.answer(cmd))
			if cmd == "exit" {
				f.out(echo.String())
				f.closed = true
				close(f.ch)
				return len(b), nil
			}
			echo.WriteString("\x1b[1;32mroot@" + f.host + "\x1b[0m:\x1b[1;34m~\x1b[0m# ")
		case 0x7f, 0x08:
			if len(f.line) > 0 {
				f.line = f.line[:len(f.line)-1]
				echo.WriteString("\b \b")
			}
		case 0x03:
			f.line = nil
			echo.WriteString("^C\r\n\x1b[1;32mroot@" + f.host + "\x1b[0m:\x1b[1;34m~\x1b[0m# ")
		default:
			if r >= 32 {
				f.line = append(f.line, r)
				echo.WriteRune(r)
			}
		}
	}
	f.out(echo.String())
	return len(b), nil
}

func (f *fakeShell) answer(cmd string) string {
	switch strings.Fields(cmd + " x")[0] {
	case "x":
		return ""
	case "ls":
		return "\x1b[1;34mbackup\x1b[0m  \x1b[1;34mdocker\x1b[0m  notatki.txt  \x1b[1;32mskrypt.sh\x1b[0m\r\n"
	case "uptime":
		return " " + time.Now().Format("15:04:05") + " up 12 days,  4:02,  1 user,  load average: 0.21, 0.18, 0.15\r\n"
	case "df":
		return "Filesystem                    Size  Used Avail Use% Mounted on\r\n/dev/mapper/pve-vm--" + f.host + "  32G   14G   17G  46% /\r\n"
	case "free":
		return "               total        used        free      shared  buff/cache   available\r\nMem:           4.0Gi       1.2Gi       1.9Gi        12Mi       0.9Gi       2.8Gi\r\nSwap:          512Mi          0B       512Mi\r\n"
	case "exit":
		return "logout\r\n"
	}
	return "-bash: " + strings.Fields(cmd)[0] + ": tryb pokazowy zna tylko kilka poleceń\r\n"
}

// demoDisk – odpowiedzi na polecenia mapy dysku
func demoDisk(cmd string) ([]string, bool) {
	switch {
	case strings.Contains(cmd, "thinpool"):
		return strings.Split(`##lvs
pve|data|twi-aotz--|1508942807040|37.91|1.42|
pve|vm-102-disk-0|Vwi-aotz--|536870912000|41.20||data
pve|vm-111-disk-0|Vwi-aotz--|214748364800|38.10||data
pve|vm-109-disk-0|Vwi-aotz--|34359738368|61.00||data
pve|vm-109-disk-1|Vwi-aotz--|268435456000|28.40||data
pve|vm-112-disk-0|Vwi-aotz--|107374182400|11.90||data
pve|vm-119-disk-0|Vwi-aotz--|42949672960|12.40||data
pve|vm-107-disk-0|Vwi-aotz--|107374182400|30.80||data
pve|vm-1001-disk-0|Vwi-aotz--|34359738368|72.50||data
pve|vm-1001-disk-1|Vwi-aotz--|4194304|3.10||data
pve|vm-115-disk-0|Vwi---tz--|8589934592|44.00||data
pve|snap_vm-102-disk-0_przedValhalla|Vri---tz-k|536870912000|39.80||data
pve|root|-wi-ao----|269427478528||||
##sto
local-lvm|thinpool|data
local-lvm|vgname|pve
##vm
/etc/pve/lxc/102.conf|docker
/etc/pve/lxc/107.conf|proxy
/etc/pve/lxc/109.conf|git
/etc/pve/lxc/111.conf|web
/etc/pve/lxc/112.conf|tools
/etc/pve/lxc/119.conf|panel
/etc/pve/qemu-server/1001.conf|homeassistant
##end`, "\n"), true
	case strings.Contains(cmd, "df -B1"):
		return []string{
			"/dev/mapper/pve-vm--102--disk--0 34359738368 15032385536 17448304640 /",
			"/dev/sdb1 1000204886016 612032385536 388172500480 /mnt/dane",
		}, true
	case strings.Contains(cmd, "docker info"):
		return []string{"/var/lib/docker"}, true
	case strings.Contains(cmd, "docker ps -a"):
		return []string{"jellyfin/jellyfin:latest", "lscr.io/linuxserver/qbittorrent:latest"}, true
	case strings.Contains(cmd, "docker image ls"):
		return []string{
			`{"Repository":"jellyfin/jellyfin","Tag":"latest","Size":"1.52GB","ID":"a1b2c3"}`,
			`{"Repository":"lscr.io/linuxserver/qbittorrent","Tag":"latest","Size":"212MB","ID":"d4e5f6"}`,
			`{"Repository":"<none>","Tag":"<none>","Size":"980MB","ID":"0badc0de"}`,
		}, true
	case strings.Contains(cmd, " du -x "):
		G := int64(1 << 30)
		M := int64(1 << 20)
		rows := []struct {
			b int64
			p string
		}{
			{6 * G, "/var/lib/docker"}, {2*G + 300*M, "/var/log/journal"}, {2*G + 700*M, "/var/log"}, {400 * M, "/var/cache/apt"}, {9*G + 700*M, "/var"},
			{1*G + 200*M, "/usr/lib"}, {300 * M, "/usr/share"}, {1*G + 600*M, "/usr"},
			{2*G + 100*M, "/root/backup"}, {2*G + 200*M, "/root"},
			{180 * M, "/opt/skrypty"}, {180 * M, "/opt"}, {40 * M, "/etc"}, {14 * G, "/"},
		}
		var out []string
		out = append(out, "##/")
		for _, r := range rows {
			out = append(out, fmt.Sprintf("%d\t%s", r.b, r.p))
		}
		out = append(out, "##/mnt/dane", fmt.Sprintf("%d\t/mnt/dane/filmy", 410*G), fmt.Sprintf("%d\t/mnt/dane/seriale", 150*G), fmt.Sprintf("%d\t/mnt/dane", 570*G))
		return out, true
	case strings.Contains(cmd, "find "):
		return []string{
			fmt.Sprintf("%d\t/mnt/dane/filmy/Dune.Part.Two.2024.2160p.mkv", 58<<21),
			fmt.Sprintf("%d\t/root/backup/homeassistant_2026-12-20.tar", 6291456),
			fmt.Sprintf("%d\t/var/log/journal/system@0001.journal", 128<<11),
		}, true
	}
	return nil, false
}
