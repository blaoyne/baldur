package core

import (
	"encoding/base64"
	"testing"
)

func TestStackPlan(t *testing.T) {
	js := base64.StdEncoding.EncodeToString([]byte(`{"services":{"web":{"image":"bb:2","env_file":[{"path":"/x/.env"}]},"db":{"image":"bb:1"}}}`))
	base := []string{"@h web h1", "@h db h2", "@a web", "@a db", "@r web|st-web|h1|bb:2", "@r db|st-db|stary|bb:1", "@r dawny|st-dawny|h9|bb:1", "@j " + js, "@env /x/.env", "@end"}
	what := func(env bool) map[string]string {
		p, err := parseStackPlan(base, env)
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]string{}
		for _, c := range p.Cts {
			m[c.Name] = c.What
		}
		return m
	}
	a, b := what(false), what(true)
	if a["st-web"] != "same" || a["st-db"] == "same" || a["st-dawny"] != "gone" {
		t.Fatal(a)
	}
	if b["st-web"] == "same" { // zmienił się .env, z którego korzysta
		t.Fatal(b)
	}
	if p, err := parseStackPlan([]string{"@x yaml: line 4", "@bad"}, false); err != nil || p.Err != "yaml: line 4" {
		t.Fatal(p, err)
	}
	for _, l := range [][]string{nil, {"@h web h1"}, {"@e nie ma już takiego stacka"}} {
		if _, err := parseStackPlan(l, false); err == nil {
			t.Fatal("urwana odpowiedź przeszła", l)
		}
	}
}

func TestStackWhy(t *testing.T) {
	have := map[string]bool{"/opt/a/compose.yml": true}
	for _, c := range [][3]string{{"/opt/a/compose.yml", "", ""}, {"", "", "missing"}, {"/opt/a/compose.yml,/opt/a/b.yml", "", "many"}, {"/data/compose/3/docker-compose.yml", "", "portainer"}, {"/opt/z.yml", "", "missing"}} {
		if g := stackWhy(c[0], c[1], have); g != c[2] {
			t.Fatal(c, g)
		}
	}
}
