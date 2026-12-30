package core

import (
	"strings"
	"testing"
)

func TestVolNames(t *testing.T) {
	in := "services:\n  a:\n    volumes: [dane:/d]\nvolumes: # wolumeny\n  dane:\n  \"baza\": {}   # db\n\n  nfs:\n    driver: local\n    driver_opts:\n      type: nfs\n  obcy:\n    external: true\nnetworks:\n  dane:\n"
	want := "services:\n  a:\n    volumes: [dane:/d]\nvolumes: # wolumeny\n  dane:\n    name: x_dane\n    external: true\n  \"baza\":\n    name: x_baza\n    external: true\n\n  nfs:\n    name: x_nfs\n    driver: local\n    driver_opts:\n      type: nfs\n  obcy:\n    external: true\nnetworks:\n  dane:\n"
	n := map[string]string{"dane": "x_dane", "baza": "x_baza", "nfs": "x_nfs"}
	if got, ok := volNames(in, n); !ok || got != want {
		t.Fatalf("%v\n%s", ok, got)
	}
	if got, ok := volNames(strings.ReplaceAll(in, "\n", "\r\n"), n); !ok || got != strings.ReplaceAll(want, "\n", "\r\n") {
		t.Fatal("CRLF")
	}
	for _, x := range []string{"volumes: {dane: {}}\n", "volumes:\n  dane: *a\n", "services: {}\n"} {
		if _, ok := volNames(x, map[string]string{"dane": "x_dane"}); ok {
			t.Errorf("nie powinno się udać: %s", x)
		}
	}
}

func TestStackRenameRefuses(t *testing.T) {
	a := testApp(t, &localRun{})
	for _, n := range []string{"", "Duze", "a b", "a;b", "stary", "../x"} {
		if a.StackRename(StackEdit{Target: "host:root@pve", Proj: "stary", New: n}) == nil {
			t.Errorf("przyjęta nazwa %q", n)
		}
	}
}
