package core

import (
	"fmt"
	"regexp"
)

// Docker wypisuje postęp każdej warstwy kilka razy na sekundę. Do przebiegu idzie z tego jedna linia, odświeżana w miejscu.

var (
	reLayer     = regexp.MustCompile(`^\s*(?:\S+ )?([0-9a-f]{12}):? (Pulling fs layer|Waiting|Downloading|Verifying Checksum|Download complete|Extracting|Pull complete|Already exists)\b`)
	rePullState = regexp.MustCompile(`^warstwy obrazu: \d+ z \d+$`)
)

type pullLog struct {
	seen, done map[string]bool
	last       string
}

// line – co wpisać zamiast linii Dockera; "" = nic nowego
func (p *pullLog) line(s string) string {
	m := reLayer.FindStringSubmatch(s)
	if m == nil {
		return s
	}
	if p.seen == nil {
		p.seen, p.done = map[string]bool{}, map[string]bool{}
	}
	p.seen[m[1]] = true
	if m[2] == "Pull complete" || m[2] == "Already exists" {
		p.done[m[1]] = true
	}
	r := fmt.Sprintf("warstwy obrazu: %d z %d", len(p.done), len(p.seen))
	if r == p.last {
		return ""
	}
	p.last = r
	return r
}
