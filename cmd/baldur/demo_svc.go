package main

import (
	"strings"
	"time"

	"github.com/blaoyne/baldur/internal/core"
)

const demoServices = `films.example.com media
photos.example.com media
git.example.com git
www.example.com web
stats.example.com docker
home.example.com homeassistant
proxy.example.com proxy`

// demoProbe – udawane odpowiedzi: „stats” nie działa, wspólny certyfikat kończy się za 19 dni
func demoProbe(u string) core.Svc {
	time.Sleep(time.Duration(120+len(u)*7) * time.Millisecond)
	s := core.Svc{URL: u, At: time.Now().Unix(), OK: true, Code: 200, Ms: int64(8 + len(u)%17), CertCN: "*.example.com", CertFP: "demo", CertEnd: time.Now().Add(19*24*time.Hour + 5*time.Hour).Unix()}
	if strings.Contains(u, "stats") {
		s.OK, s.Code, s.Err = false, 502, "odpowiedź 502"
	}
	return s
}

func demoDigest(c string) string { return "sha256:" + strings.Repeat(c, 64) }
