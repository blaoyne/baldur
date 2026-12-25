package web

import (
	"context"
	"net"
	"strings"
	"sync"
	"time"
)

// Nazwy urządzeń z odwrotnego DNS (router zna nazwy z DHCP) – do listy zalogowanych urządzeń.
// Pamiętane 10 min (brak nazwy też), wszystkie adresy pytane naraz, razem najwyżej 800 ms.
type rdnsEntry struct {
	name string
	at   time.Time
}

var (
	rdnsMu    sync.Mutex
	rdnsCache = map[string]rdnsEntry{}
)

func hostNames(ips []string) map[string]string {
	out := map[string]string{}
	var need []string
	rdnsMu.Lock()
	for _, ip := range ips {
		if e, ok := rdnsCache[ip]; ok && time.Since(e.at) < 10*time.Minute {
			if e.name != "" {
				out[ip] = e.name
			}
		} else if net.ParseIP(ip) != nil {
			need = append(need, ip)
		}
	}
	rdnsMu.Unlock()
	if len(need) == 0 {
		return out
	}
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()
	var wg sync.WaitGroup
	for _, ip := range need {
		wg.Add(1)
		go func(ip string) {
			defer wg.Done()
			name := ""
			if n, err := net.DefaultResolver.LookupAddr(ctx, ip); err == nil && len(n) > 0 {
				name = strings.TrimSuffix(n[0], ".")
			} else if ctx.Err() != nil {
				return // nie zdążył – nie zapamiętuj braku
			}
			rdnsMu.Lock()
			rdnsCache[ip] = rdnsEntry{name, time.Now()}
			if name != "" {
				out[ip] = name
			}
			rdnsMu.Unlock()
		}(ip)
	}
	wg.Wait()
	rdnsMu.Lock()
	defer rdnsMu.Unlock()
	res := make(map[string]string, len(out))
	for k, v := range out {
		res[k] = v
	}
	return res
}
