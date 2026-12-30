package core

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestAdoptText(t *testing.T) {
	env := "services:\n  a:\n    env_file: stack.env\n    x:\n      - ./stack.env\n      - path: stack.env\n    y: my-stack.env\n"
	if g := reStackEnv.ReplaceAllString(env, "${1}.env$2"); strings.Count(g, "stack.env") != 1 || !strings.Contains(g, "my-stack.env") {
		t.Fatal(g)
	}
	for s, want := range map[string]bool{"      - ./a:/b": true, "      - \"./a:/b:ro\"": true, "      - .:/b": true, "      - ../a:/b": false, "      - dane:/b": false, "      - .env": false, "      - 1.5:/x": false} {
		if reRelShort.MatchString(s) != want {
			t.Error(s)
		}
	}
	for in, want := range map[string]string{"Pelny.1": "pelny-1", "lucid_robinson": "lucid_robinson", "_x_": "x", "...": "stack"} {
		if g := projName(in); g != want {
			t.Error(in, g)
		}
	}
	for in, want := range map[string]string{"yes": `"yes"`, "a$b": `"a$$b"`, "abc": "abc", "0123": `"0123"`, "x: y": `"x: y"`, "a:": `"a:"`, "": `""`, "ghcr.io/a/b:1.2": "ghcr.io/a/b:1.2", "<&>": `"<&>"`} {
		if g := yq(in); g != want {
			t.Error(in, g)
		}
	}
	for in, want := range map[string]string{"a b$": "'a b$'", "x'$y": `"x'\$y"`, "zwykla": "zwykla"} {
		if g := envQuote(in); g != want {
			t.Error(in, g)
		}
	}
}

func TestAdoptVars(t *testing.T) {
	d := &dkInspect{Mounts: []dkMount{{Type: "bind", Source: "/mnt/x/foto", Destination: "/f"}}}
	d.Config.Image, d.Config.Labels = "app:v2", map[string]string{"com.docker.compose.service": "s"}
	d.Config.Env = []string{"A=1$2", "B=def", "C=l.r", "D=jest"}
	cfg := `{"services":{"s":{"image":"app:${VER}","environment":["A=${A1}","B=${B1:-def}","C=${L}.${R}","D=${D1}"],"volumes":[{"type":"bind","source":"${KAT}/foto","target":"/f"}]}}}`
	got, miss := adoptVars([]byte(cfg), []*dkInspect{d}, "# x\nexport D1=jest\n")
	b, _ := json.Marshal(got)
	if string(b) != `{"A1":"1$2","KAT":"/mnt/x","VER":"v2"}` || !slices.Equal(miss, []string{"L", "R"}) {
		t.Fatal(string(b), miss)
	}
}

func TestAdoptRefuses(t *testing.T) {
	mk := func(f func(*dkInspect)) error {
		d := &dkInspect{Name: "/x"}
		d.Config.Image = "bb:1"
		f(d)
		_, _, err := composeFrom(d, nil, "x")
		return err
	}
	if err := mk(func(d *dkInspect) {}); err != nil {
		t.Fatal(err)
	}
	for i, f := range []func(*dkInspect){
		func(d *dkInspect) { d.HostConfig.AutoRemove = true }, func(d *dkInspect) { d.HostConfig.NetworkMode = "container:abc" },
		func(d *dkInspect) { d.HostConfig.DeviceRequests = []any{1} }, func(d *dkInspect) { d.Config.Image = "sha256:abc" },
		func(d *dkInspect) { d.Mounts = []dkMount{{Type: "npipe"}} },
	} {
		if mk(f) == nil {
			t.Error("przeszło", i)
		}
	}
	a := `{"Id":"aaa","Image":"i","Config":{"Env":["A=1","B=2"],"Hostname":"aaa","Labels":{"x":"1"}},"HostConfig":{"NetworkMode":"default","CapAdd":null,"Privileged":false,"Dns":[]}}`
	same := `{"Id":"bbb","Image":"i","Config":{"Env":["B=2","A=1"],"Hostname":"bbb","Labels":{"x":"1","com.docker.compose.project":"p"}},"HostConfig":{"NetworkMode":"bridge","CapAdd":[],"Dns":null}}`
	if l, err := inspectDiff([]byte(a), []byte(same)); err != nil || len(l) != 0 {
		t.Fatal(l, err)
	}
	other := strings.NewReplacer(`"Image":"i"`, `"Image":"j"`, `"A=1"`, `"A=2"`, `"CapAdd":[]`, `"CapAdd":["X"],"PidMode":"host"`).Replace(same)
	if l, _ := inspectDiff([]byte(a), []byte(other)); !slices.Equal(l, []string{"Image", "Config.Env", "HostConfig.CapAdd", "HostConfig.PidMode"}) {
		t.Fatal(l)
	}
}

// ten sam zestaw uprawnień zapisany dwojako (Docker 20.10) to nie różnica; inny zestaw – tak
func TestInspectDiffCaps(t *testing.T) {
	j := func(c string) []byte { return []byte(`{"HostConfig":{"CapAdd":[` + c + `]},"Config":{}}`) }
	if d, err := inspectDiff(j(`"CAP_NET_ADMIN","CAP_SYS_TIME"`), j(`"SYS_TIME","NET_ADMIN"`)); err != nil || len(d) != 0 {
		t.Fatalf("różnica: %v %v", d, err)
	}
	if d, _ := inspectDiff(j(`"CAP_NET_ADMIN"`), j(`"SYS_TIME"`)); len(d) != 1 {
		t.Fatalf("brak różnicy: %v", d)
	}
}

func TestSameImage(t *testing.T) {
	for _, x := range [][2]string{{"jlesage/filezilla", "jlesage/filezilla:latest"}, {"docker.io/library/redis:7", "redis:7"}, {"host:5000/a", "host:5000/a:latest"}} {
		if !sameImage(x[0], x[1]) {
			t.Errorf("to ten sam obraz: %v", x)
		}
	}
	for _, x := range [][2]string{{"redis:7", "redis:8"}, {"a/redis", "redis"}, {"redis", "redis@sha256:1"}} {
		if sameImage(x[0], x[1]) {
			t.Errorf("to inne obrazy: %v", x)
		}
	}
}
