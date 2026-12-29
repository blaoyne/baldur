package core

import "testing"

func TestKeepImages(t *testing.T) {
	for img, want := range map[string]bool{"ghcr.io/valhalla/valhalla-scripted:latest": true, "postgres:17": true, "ghcr.io/immich-app/immich-server:release": true, "cloudflare/cloudflared:latest": false, "jellyfin/jellyfin": false} {
		if l, _ := parseImages([]string{"C|/x|" + img + "|i|"}); len(l) != 1 || l[0].Keep != want {
			t.Fatal(img, l)
		}
	}
}

func TestHostOf(t *testing.T) {
	for in, want := range map[string]string{"root@nas.example.com": "nas", "root@10.0.0.7": "10.0.0.7", "a@10.0.0.7:2222": "10.0.0.7", "root@nas:22": "nas:22", "root@[2001:db8::1]:22": "2001:db8::1", "nas": "nas"} {
		if got := hostOf(in); got != want {
			t.Errorf("%s: %s, ma być %s", in, got, want)
		}
	}
}
