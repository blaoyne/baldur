package core

import (
	"bufio"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var started = time.Now()

// SelfStat – stan maszyny, na której działa sam Baldur.
// Czytane lokalnie z /proc – w kontenerze lxcfs pokazuje pamięć i czas pracy kontenera.
type SelfStat struct {
	Host      string  `json:"host"`
	OS        string  `json:"os"`
	Uptime    float64 `json:"uptime"`
	Load      string  `json:"load"`
	CPUs      int     `json:"cpus"`
	MemTotal  uint64  `json:"memTotal"`
	MemAvail  uint64  `json:"memAvail"`
	DiskUsed  uint64  `json:"diskUsed"`
	DiskTotal uint64  `json:"diskTotal"`
	ProcRSS   uint64  `json:"procRss"`
	ProcUp    int64   `json:"procUp"` // sekundy od startu Baldura
	Temps     []Temp  `json:"temps"`
}

func selfStat() *SelfStat {
	s := &SelfStat{Host: selfHost(), CPUs: runtime.NumCPU(), ProcUp: int64(time.Since(started).Seconds()), Temps: []Temp{}}
	if b, err := os.ReadFile("/etc/os-release"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(l, "PRETTY_NAME=") {
				s.OS = strings.Trim(strings.TrimPrefix(l, "PRETTY_NAME="), `"`)
			}
		}
	}
	if b, err := os.ReadFile("/proc/uptime"); err == nil {
		if f := strings.Fields(string(b)); len(f) > 0 {
			s.Uptime, _ = strconv.ParseFloat(f[0], 64)
		}
	}
	if b, err := os.ReadFile("/proc/loadavg"); err == nil {
		if f := strings.Fields(string(b)); len(f) >= 3 {
			s.Load = strings.Join(f[:3], " ")
		}
	}
	s.MemTotal, s.MemAvail = memInfo("/proc/meminfo", "MemTotal:"), memInfo("/proc/meminfo", "MemAvailable:")
	// w LXC (cgroup v2) zajętość jak w Proxmoxie: memory.current bez nieaktywnej pamięci podręcznej plików;
	// MemAvailable z lxcfs potrafi pokazać prawie całą pamięć jako wolną
	if cur, ok := readUint("/sys/fs/cgroup/memory.current"); ok && s.MemTotal > 0 {
		used := cur
		if in := memInfo("/sys/fs/cgroup/memory.stat", "inactive_file"); in < used {
			used -= in / 1024 // memory.stat jest w bajtach, memInfo mnoży przez 1024
		}
		if used < s.MemTotal {
			s.MemAvail = s.MemTotal - used
		}
	}
	s.ProcRSS = memInfo("/proc/self/status", "VmRSS:")
	var fs syscall.Statfs_t
	if syscall.Statfs("/", &fs) == nil {
		s.DiskTotal = fs.Blocks * uint64(fs.Bsize)
		s.DiskUsed = (fs.Blocks - fs.Bfree) * uint64(fs.Bsize)
	}
	return s
}

func readUint(file string) (uint64, bool) {
	b, err := os.ReadFile(file)
	if err != nil {
		return 0, false
	}
	v, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
	return v, err == nil
}

// memInfo – wartość w kB z pliku w stylu /proc/meminfo, w bajtach
func memInfo(file, key string) uint64 {
	f, err := os.Open(file)
	if err != nil {
		return 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if l := sc.Text(); strings.HasPrefix(l, key) {
			if fl := strings.Fields(l[len(key):]); len(fl) > 0 {
				v, _ := strconv.ParseUint(fl[0], 10, 64)
				return v * 1024
			}
		}
	}
	return 0
}
