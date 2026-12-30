package core

import (
	"slices"
	"testing"
)

func TestPullLog(t *testing.T) {
	var p pullLog
	var buf []string
	in := []string{" Image jc21/nginx-proxy-manager:2.17.1 Pulling", " 23044ebffeaa Pulling fs layer 0B", " 2079e6235c79 Pulling fs layer 0B", " 2079e6235c79 Downloading 1.2MB"}
	for range 500 {
		in = append(in, " 2079e6235c79 Extracting 5B")
	}
	in = append(in, "23044ebffeaa Pull complete 0B", " 2079e6235c79 Pull complete 0B", " Image jc21/nginx-proxy-manager:2.17.1 Pulled", " Container nginx-proxy-manager-app-1 Recreate")
	for _, l := range in {
		if s := p.line(l); s != "" {
			buf = appendLine(buf, "13:19:36  "+s, isProgress(s), 100)
		}
	}
	want := []string{"13:19:36   Image jc21/nginx-proxy-manager:2.17.1 Pulling", "13:19:36  warstwy obrazu: 2 z 2", "13:19:36   Image jc21/nginx-proxy-manager:2.17.1 Pulled", "13:19:36   Container nginx-proxy-manager-app-1 Recreate"}
	if !slices.Equal(buf, want) {
		t.Fatalf("%q", buf)
	}
}
