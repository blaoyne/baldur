package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Compose ułożony z „docker inspect”: tylko to, co ktoś ustawił przy tworzeniu kontenera, bez wartości z obrazu.
// Czego nie da się oddać w compose, tego ta funkcja nie zgaduje: zwraca błąd albo uwagę.

type dkMount struct {
	Type, Name, Source, Destination, Propagation string
	RW                                           bool
}

type dkEndpoint struct {
	IPAMConfig *struct{ IPv4Address, IPv6Address string }
	Aliases    []string
}

type dkCfg struct {
	Hostname, Domainname, User, Image, WorkingDir, StopSignal, MacAddress string
	Env, Cmd, Entrypoint                                                  []string
	Labels                                                                map[string]string
	Tty, OpenStdin                                                        bool
	StopTimeout                                                           *int
	Healthcheck                                                           *struct {
		Test                                          []string
		Interval, Timeout, StartPeriod, StartInterval int64
		Retries                                       int
	}
}

type dkInspect struct {
	ID         string `json:"Id"`
	Name       string
	Image      string
	Config     dkCfg
	Mounts     []dkMount
	HostConfig struct {
		NetworkMode, IpcMode, PidMode, UTSMode, UsernsMode, CgroupnsMode, CgroupParent, Runtime, CpusetCpus string
		PortBindings                                                                                        map[string][]struct{ HostIp, HostPort string }
		RestartPolicy                                                                                       struct {
			Name              string
			MaximumRetryCount int
		}
		AutoRemove, Privileged, ReadonlyRootfs                            bool
		OomKillDisable, Init                                              *bool
		CapAdd, CapDrop, Dns, DnsSearch, DnsOptions, ExtraHosts, GroupAdd []string
		SecurityOpt, DeviceCgroupRules, Links                             []string
		Devices                                                           []struct{ PathOnHost, PathInContainer, CgroupPermissions string }
		DeviceRequests                                                    []any
		Sysctls, Tmpfs, StorageOpt                                        map[string]string
		Ulimits                                                           []struct {
			Name       string
			Hard, Soft int64
		}
		LogConfig struct {
			Type   string
			Config map[string]string
		}
		ShmSize, Memory, MemorySwap, MemoryReservation, NanoCpus, CpuShares, CpuQuota, CpuPeriod int64
		OomScoreAdj                                                                              int
		PidsLimit                                                                                *int64
		Mounts                                                                                   []struct {
			Target        string
			VolumeOptions *struct{ Subpath string }
		}
	}
	NetworkSettings struct{ Networks map[string]*dkEndpoint }
}

type dkImage struct {
	ID     string `json:"Id"`
	Config dkCfg
}

var (
	reYPlain = regexp.MustCompile(`^[A-Za-z/][A-Za-z0-9_./@-]*(:[A-Za-z0-9_./@-]+)*$`)
	reYWord  = regexp.MustCompile(`(?i)^(y|n|yes|no|on|off|true|false|null)$`)
	reAnon   = regexp.MustCompile(`^[0-9a-f]{64}$`)
	reShort  = regexp.MustCompile(`^[0-9a-f]{12}$`)
)

// yq – napis w YAML; „$” podwojone, bo compose czytałby je jako zmienną
func yq(s string) string {
	s = strings.ReplaceAll(s, "$", "$$")
	if reYPlain.MatchString(s) && !reYWord.MatchString(s) {
		return s
	}
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	_ = e.Encode(s)
	return strings.TrimSpace(b.String())
}

func yList(l []string) string {
	q := make([]string, len(l))
	for i, s := range l {
		q[i] = yq(s)
		if q[i][0] != '"' && strings.ContainsAny(q[i], ":") {
			q[i] = `"` + q[i] + `"`
		}
	}
	return "[" + strings.Join(q, ", ") + "]"
}

// projName – nazwa stacka z nazwy kontenera
func projName(s string) string {
	s = strings.Trim(regexp.MustCompile(`[^a-z0-9_-]+`).ReplaceAllString(strings.ToLower(s), "-"), "-_")
	if !reProj.MatchString(s) {
		return "stack"
	}
	return s
}

func bytesY(n int64) string {
	for _, u := range []struct {
		n int64
		s string
	}{{1 << 30, "g"}, {1 << 20, "m"}, {1 << 10, "k"}} {
		if n%u.n == 0 {
			return strconv.FormatInt(n/u.n, 10) + u.s
		}
	}
	return strconv.FormatInt(n, 10) + "b"
}

// composeFrom – treść compose.yaml dla jednego kontenera i uwagi dla człowieka
func composeFrom(c *dkInspect, img *dkImage, proj string) (string, []string, error) {
	name, h, k := strings.TrimPrefix(c.Name, "/"), &c.HostConfig, &c.Config
	switch {
	case h.AutoRemove:
		return "", nil, errors.New("ten kontener był uruchomiony z --rm i zniknie po zatrzymaniu, więc nie da się go bezpiecznie przejąć")
	case strings.HasPrefix(h.NetworkMode, "container:"):
		return "", nil, errors.New("ten kontener korzysta z sieci innego kontenera – tego Baldur nie przejmie")
	case len(h.DeviceRequests) > 0:
		return "", nil, errors.New("ten kontener ma przydzieloną kartę graficzną – tego Baldur nie przejmie")
	case len(h.StorageOpt) > 0:
		return "", nil, errors.New("ten kontener ma własne ustawienia dysku – tego Baldur nie przejmie")
	case k.Image == "" || strings.HasPrefix(k.Image, "sha256:") || regexp.MustCompile(`^[0-9a-f]{12,64}$`).MatchString(k.Image):
		return "", nil, errors.New("obraz tego kontenera nie ma nazwy, więc nie da się go wpisać do compose")
	}
	for _, m := range h.Mounts {
		if m.VolumeOptions != nil && m.VolumeOptions.Subpath != "" {
			return "", nil, errors.New("ten kontener podpina część wolumenu – tego Baldur nie przejmie")
		}
	}
	ic := dkCfg{}
	if img != nil {
		ic = img.Config
	}
	var w strings.Builder
	p := func(f string, a ...any) { fmt.Fprintf(&w, f+"\n", a...) }
	kv := func(key, v string) {
		if v != "" {
			p("    %s: %s", key, yq(v))
		}
	}
	list := func(key string, l []string) {
		if len(l) == 0 {
			return
		}
		p("    %s:", key)
		for _, s := range l {
			q := yq(s)
			if q[0] != '"' && strings.Contains(q, ":") {
				q = `"` + q + `"`
			}
			p("      - %s", q)
		}
	}
	dict := func(key string, m map[string]string) {
		if len(m) == 0 {
			return
		}
		p("    %s:", key)
		for _, s := range slices.Sorted(maps.Keys(m)) {
			v := yq(m[s])
			if v[0] != '"' {
				v = `"` + v + `"`
			}
			p("      %s: %s", yq(s), v)
		}
	}
	p("services:\n  %s:", projName(name))
	kv("image", k.Image)
	kv("container_name", name)
	host := h.NetworkMode == "host"
	if k.Hostname != "" && !strings.HasPrefix(c.ID, k.Hostname) && !host && h.UTSMode != "host" {
		p("    hostname: %q", k.Hostname)
	}
	if !host {
		kv("domainname", k.Domainname)
	}
	epSame := slices.Equal(k.Entrypoint, ic.Entrypoint)
	if !epSame {
		p("    entrypoint: %s", yList(k.Entrypoint))
	}
	if len(k.Cmd) > 0 && (!slices.Equal(k.Cmd, ic.Cmd) || !epSame) {
		p("    command: %s", yList(k.Cmd))
	}
	if k.User != ic.User {
		p("    user: %q", k.User)
	}
	if k.WorkingDir != ic.WorkingDir {
		kv("working_dir", k.WorkingDir)
	}
	if k.Tty {
		p("    tty: true")
	}
	if k.OpenStdin {
		p("    stdin_open: true")
	}
	if h.Init != nil {
		p("    init: %v", *h.Init)
	}
	if k.StopSignal != ic.StopSignal {
		kv("stop_signal", k.StopSignal)
	}
	if k.StopTimeout != nil {
		p("    stop_grace_period: %ds", *k.StopTimeout)
	}
	if x := h.RestartPolicy; x.Name != "" && x.Name != "no" {
		if x.Name == "on-failure" && x.MaximumRetryCount > 0 {
			p("    restart: \"on-failure:%d\"", x.MaximumRetryCount)
		} else {
			kv("restart", x.Name)
		}
	}
	var env []string
	for _, e := range k.Env {
		if !slices.Contains(ic.Env, e) {
			env = append(env, e)
		}
	}
	list("environment", env)
	lab := map[string]string{}
	for a, b := range k.Labels {
		if v, ok := ic.Labels[a]; (!ok || v != b) && !strings.HasPrefix(a, "com.docker.compose.") {
			lab[a] = b
		}
	}
	dict("labels", lab)
	if !host && h.NetworkMode != "none" {
		var pl []string
		for _, a := range slices.Sorted(maps.Keys(h.PortBindings)) {
			for _, b := range h.PortBindings[a] {
				s := strings.TrimSuffix(a, "/tcp")
				if b.HostPort != "" || b.HostIp != "" {
					s = b.HostPort + ":" + s
				}
				if ip := b.HostIp; strings.Contains(ip, ":") {
					s = "[" + ip + "]:" + s
				} else if ip != "" {
					s = ip + ":" + s
				}
				pl = append(pl, s)
			}
		}
		if len(pl) > 0 {
			p("    ports:")
			for _, s := range pl {
				p("      - %q", s)
			}
		}
	}
	// podpięcia: katalogi z hosta i wolumeny po nazwie, także te bez nadanej nazwy
	ms := slices.Clone(c.Mounts)
	sort.Slice(ms, func(i, j int) bool { return ms[i].Destination < ms[j].Destination })
	vols, tmp := [][2]string{}, []string{}
	if slices.ContainsFunc(ms, func(m dkMount) bool { return m.Type != "tmpfs" }) {
		p("    volumes:")
	}
	for _, m := range ms {
		switch m.Type {
		case "bind", "volume":
			src := m.Source
			if m.Type == "volume" {
				key := projName(m.Name)
				if reAnon.MatchString(m.Name) {
					key = "dane" + strconv.Itoa(len(vols)+1)
				}
				for slices.ContainsFunc(vols, func(v [2]string) bool { return v[0] == key && v[1] != m.Name }) {
					key += "-2"
				}
				if !slices.ContainsFunc(vols, func(v [2]string) bool { return v[0] == key }) {
					vols = append(vols, [2]string{key, m.Name})
				}
				src = key
			}
			p("      - type: %s\n        source: %s\n        target: %s", m.Type, yq(src), yq(m.Destination))
			if !m.RW {
				p("        read_only: true")
			}
			if m.Type == "bind" && m.Propagation != "" && m.Propagation != "rprivate" {
				p("        bind:\n          propagation: %s", m.Propagation)
			}
		case "tmpfs":
			tmp = append(tmp, m.Destination)
		default:
			return "", nil, errors.New("ten kontener ma podpięcie, którego Baldur nie zna: " + m.Type)
		}
	}
	for _, a := range slices.Sorted(maps.Keys(h.Tmpfs)) {
		if o := h.Tmpfs[a]; o != "" {
			a += ":" + o
		}
		tmp = append(tmp, a)
	}
	list("tmpfs", tmp)
	var nets []string
	switch m := h.NetworkMode; m {
	case "host", "none":
		p("    network_mode: %q", m)
	case "", "default", "bridge":
		p("    network_mode: bridge")
	default:
		nets = slices.Sorted(maps.Keys(c.NetworkSettings.Networks))
		p("    networks:")
		for i, n := range nets {
			p("      siec%d:", i+1)
			e := c.NetworkSettings.Networks[n]
			var al []string
			for _, x := range e.Aliases {
				if x != name && !(reShort.MatchString(x) && strings.HasPrefix(c.ID, x)) && x != projName(name) {
					al = append(al, x)
				}
			}
			ip := e.IPAMConfig != nil && (e.IPAMConfig.IPv4Address != "" || e.IPAMConfig.IPv6Address != "")
			if ip && e.IPAMConfig.IPv4Address != "" {
				p("        ipv4_address: %s", e.IPAMConfig.IPv4Address)
			}
			if ip && e.IPAMConfig.IPv6Address != "" {
				p("        ipv6_address: %q", e.IPAMConfig.IPv6Address)
			}
			if len(al) > 0 {
				p("        aliases: %s", yList(al))
			}
			if !ip && len(al) == 0 { // samo „siecN:” jest poprawne
				continue
			}
		}
	}
	kv("mac_address", k.MacAddress)
	var links []string
	for _, l := range h.Links {
		if a, b, ok := strings.Cut(l, ":"); ok {
			links = append(links, strings.TrimPrefix(a, "/")+":"+b[strings.LastIndex(b, "/")+1:])
		}
	}
	list("external_links", links)
	list("extra_hosts", h.ExtraHosts)
	list("dns", h.Dns)
	list("dns_search", h.DnsSearch)
	list("dns_opt", h.DnsOptions)
	if h.Privileged {
		p("    privileged: true")
	}
	if h.ReadonlyRootfs {
		p("    read_only: true")
	}
	list("cap_add", h.CapAdd)
	list("cap_drop", h.CapDrop)
	var so []string
	for _, s := range h.SecurityOpt {
		if !(h.Privileged && s == "label=disable") {
			so = append(so, s)
		}
	}
	list("security_opt", so)
	list("group_add", h.GroupAdd)
	var dv []string
	for _, d := range h.Devices {
		s := d.PathOnHost + ":" + d.PathInContainer
		if d.CgroupPermissions != "" {
			s += ":" + d.CgroupPermissions
		}
		dv = append(dv, s)
	}
	list("devices", dv)
	list("device_cgroup_rules", h.DeviceCgroupRules)
	dict("sysctls", h.Sysctls)
	if len(h.Ulimits) > 0 {
		p("    ulimits:")
		for _, u := range h.Ulimits {
			p("      %s:\n        soft: %d\n        hard: %d", u.Name, u.Soft, u.Hard)
		}
	}
	if h.PidMode == "host" {
		p("    pid: host")
	}
	if h.IpcMode == "host" || h.IpcMode == "shareable" || h.IpcMode == "none" {
		p("    ipc: %s", h.IpcMode)
	}
	if h.UTSMode == "host" {
		p("    uts: host")
	}
	kv("userns_mode", h.UsernsMode)
	if h.CgroupnsMode == "host" {
		p("    cgroup: host")
	}
	kv("cgroup_parent", h.CgroupParent)
	if h.Runtime != "" && h.Runtime != "runc" {
		kv("runtime", h.Runtime)
	}
	if h.ShmSize != 0 && h.ShmSize != 64<<20 {
		p("    shm_size: %s", bytesY(h.ShmSize))
	}
	if h.Memory > 0 {
		p("    mem_limit: %s", bytesY(h.Memory))
		if h.MemorySwap == -1 {
			p("    memswap_limit: -1")
		} else if h.MemorySwap > 0 {
			p("    memswap_limit: %s", bytesY(h.MemorySwap))
		}
	}
	if h.MemoryReservation > 0 {
		p("    mem_reservation: %s", bytesY(h.MemoryReservation))
	}
	if h.NanoCpus > 0 {
		p("    cpus: %s", strconv.FormatFloat(float64(h.NanoCpus)/1e9, 'f', -1, 64))
	}
	if h.CpuShares > 0 {
		p("    cpu_shares: %d", h.CpuShares)
	}
	if h.CpuQuota != 0 {
		p("    cpu_quota: %d", h.CpuQuota)
	}
	if h.CpuPeriod > 0 {
		p("    cpu_period: %d", h.CpuPeriod)
	}
	if h.CpusetCpus != "" {
		p("    cpuset: %q", h.CpusetCpus)
	}
	if h.PidsLimit != nil && *h.PidsLimit > 0 {
		p("    pids_limit: %d", *h.PidsLimit)
	}
	if h.OomScoreAdj != 0 {
		p("    oom_score_adj: %d", h.OomScoreAdj)
	}
	if h.OomKillDisable != nil && *h.OomKillDisable {
		p("    oom_kill_disable: true")
	}
	if l := h.LogConfig; l.Type != "" && (l.Type != "json-file" || len(l.Config) > 0) {
		p("    logging:\n      driver: %s", l.Type)
		if len(l.Config) > 0 {
			p("      options:")
			for _, a := range slices.Sorted(maps.Keys(l.Config)) {
				b, _ := json.Marshal(strings.ReplaceAll(l.Config[a], "$", "$$"))
				p("        %s: %s", yq(a), b)
			}
		}
	}
	if x := k.Healthcheck; x != nil && !reflect.DeepEqual(x, ic.Healthcheck) && len(x.Test) > 0 {
		p("    healthcheck:\n      test: %s", yList(x.Test))
		for _, t := range []struct {
			k string
			v int64
		}{{"interval", x.Interval}, {"timeout", x.Timeout}, {"start_period", x.StartPeriod}, {"start_interval", x.StartInterval}} {
			if t.v > 0 {
				p("      %s: %dms", t.k, t.v/1e6)
			}
		}
		if x.Retries > 0 {
			p("      retries: %d", x.Retries)
		}
	}
	if len(vols) > 0 {
		p("\nvolumes:")
		for _, v := range vols {
			p("  %s:\n    name: %s\n    external: true", v[0], yq(v[1]))
		}
	}
	if len(nets) > 0 {
		p("\nnetworks:")
		for i, n := range nets {
			p("  siec%d:\n    name: %s\n    external: true", i+1, yq(n))
		}
	}
	return w.String(), nil, nil
}

// ---- porównania

// zeroish – null, "", 0, false, [] i {} znaczą w odpowiedziach Dockera to samo: nic nie ustawiono
func zeroish(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == ""
	case bool:
		return !x
	case float64:
		return x == 0
	case []any:
		return len(x) == 0
	case map[string]any:
		for _, y := range x {
			if !zeroish(y) {
				return false
			}
		}
		return true
	}
	return false
}

func sameJSON(a, b any) bool {
	if zeroish(a) && zeroish(b) {
		return true
	}
	x, ok1 := a.(map[string]any)
	y, ok2 := b.(map[string]any)
	if ok1 && ok2 {
		for k := range x {
			if !sameJSON(x[k], y[k]) {
				return false
			}
		}
		for k := range y {
			if _, ok := x[k]; !ok && !zeroish(y[k]) {
				return false
			}
		}
		return true
	}
	return reflect.DeepEqual(a, b)
}

func sortedAny(v any) any {
	l, ok := v.([]any)
	if !ok {
		return v
	}
	l = slices.Clone(l)
	sort.Slice(l, func(i, j int) bool { return fmt.Sprint(l[i]) < fmt.Sprint(l[j]) })
	return l
}

// inspectDiff – czym różni się nowy kontener od starego; nazwy pól jak w „docker inspect”
func inspectDiff(oldJ, newJ []byte) ([]string, error) {
	var a, b map[string]any
	if json.Unmarshal(oldJ, &a) != nil || json.Unmarshal(newJ, &b) != nil {
		return nil, errors.New("maszyna nie odpowiedziała")
	}
	sub := func(m map[string]any, k string) map[string]any { x, _ := m[k].(map[string]any); return x }
	var out []string
	add := func(s string) {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	if a["Image"] != b["Image"] {
		add("Image")
	}
	ca, cb := sub(a, "Config"), sub(b, "Config")
	for _, k := range []string{"Env", "Cmd", "Entrypoint", "User", "WorkingDir", "Tty", "OpenStdin", "StopSignal", "StopTimeout", "Healthcheck", "MacAddress", "Domainname", "ExposedPorts"} {
		x, y := ca[k], cb[k]
		if k == "Env" {
			x, y = sortedAny(x), sortedAny(y)
		}
		if !sameJSON(x, y) {
			add("Config." + k)
		}
	}
	ha, _ := ca["Hostname"].(string)
	hb, _ := cb["Hostname"].(string)
	ia, _ := a["Id"].(string)
	ib, _ := b["Id"].(string)
	own := func(h, id string) bool { return h != "" && !strings.HasPrefix(id, h) }
	if hc := sub(a, "HostConfig"); hc["NetworkMode"] != "host" && hc["UTSMode"] != "host" && (own(ha, ia) != own(hb, ib) || own(ha, ia) && ha != hb) {
		add("Config.Hostname")
	}
	lab := func(m map[string]any) map[string]any {
		r := map[string]any{}
		for k, v := range sub(m, "Labels") {
			if !strings.HasPrefix(k, "com.docker.compose.") {
				r[k] = v
			}
		}
		return r
	}
	if !sameJSON(lab(ca), lab(cb)) {
		add("Config.Labels")
	}
	mm, nn := sub(a, "HostConfig"), sub(b, "HostConfig")
	skip := map[string]bool{"ContainerIDFile": true, "Binds": true, "Mounts": true, "ConsoleSize": true, "Annotations": true, "Links": true}
	norm := func(k string, v any) any {
		switch k {
		case "NetworkMode":
			if v == "default" {
				return "bridge"
			}
		case "RestartPolicy":
			if m, ok := v.(map[string]any); ok && m["Name"] == "no" {
				return nil
			}
		case "CapAdd", "CapDrop": // starszy Docker oddaje raz CAP_NET_ADMIN, raz NET_ADMIN – to to samo
			l, _ := v.([]any)
			o := make([]any, 0, len(l))
			for _, x := range l {
				c, _ := x.(string)
				o = append(o, strings.TrimPrefix(strings.ToUpper(c), "CAP_"))
			}
			return sortedAny(o)
		case "SecurityOpt", "ExtraHosts", "GroupAdd", "Ulimits", "Devices":
			return sortedAny(v)
		case "MemorySwappiness":
			if v == float64(-1) {
				return nil
			}
		case "PidsLimit":
			if x, ok := v.(float64); ok && x <= 0 {
				return nil
			}
		}
		return v
	}
	keys := map[string]bool{}
	for k := range mm {
		keys[k] = true
	}
	for k := range nn {
		keys[k] = true
	}
	custom := !slices.Contains([]any{"default", "bridge", "host", "none", ""}, mm["NetworkMode"])
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		if skip[k] || k == "NetworkMode" && custom {
			continue
		}
		if !sameJSON(norm(k, mm[k]), norm(k, nn[k])) {
			add("HostConfig." + k)
		}
	}
	var x, y dkInspect
	if json.Unmarshal(oldJ, &x) != nil || json.Unmarshal(newJ, &y) != nil {
		return nil, errors.New("maszyna nie odpowiedziała")
	}
	mts := func(l []dkMount) []string {
		var r []string
		for _, m := range l {
			src := m.Source
			if m.Type == "volume" {
				src = m.Name
			}
			r = append(r, fmt.Sprint(m.Type, "|", src, "|", m.Destination, "|", m.RW))
		}
		slices.Sort(r)
		return r
	}
	if !slices.Equal(mts(x.Mounts), mts(y.Mounts)) {
		add("Mounts")
	}
	if len(x.HostConfig.Links) != len(y.HostConfig.Links) {
		add("HostConfig.Links")
	}
	if custom {
		nets := func(d *dkInspect) []string {
			var r []string
			for n, e := range d.NetworkSettings.Networks {
				if e != nil && e.IPAMConfig != nil {
					n += "|" + e.IPAMConfig.IPv4Address + "|" + e.IPAMConfig.IPv6Address
				} else {
					n += "||"
				}
				r = append(r, n)
			}
			slices.Sort(r)
			return r
		}
		if !slices.Equal(nets(&x), nets(&y)) {
			add("NetworkSettings.Networks")
		}
	}
	return out, nil
}
