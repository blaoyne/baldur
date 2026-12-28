package core

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"
)

// Odczyt kilku ścieżek API Proxmoxa naraz. Z tokenem prosto z API (ułamek sekundy); bez niego – albo gdy token
// czegoś nie widzi – przez pvesh na hoście. pvesh startuje 1–2 s, więc zapytania idą równolegle.

type pvePart struct {
	name  string
	path  string // za /nodes/<węzeł>
	extra bool   // tylko z API – brak nie jest powodem, żeby pytać przez SSH
}

// pveshCmd – skrypt dla zwykłego sh, bash i zsh. Wynik nie może iść przez echo: w dash i zsh zamienia ono „\n”
// z notatki albo opisu karty sieciowej na prawdziwy koniec wiersza i psuje JSON-a.
func pveshCmd(parts []pvePart) string {
	var b, names strings.Builder
	b.WriteString("n=$(hostname); d=$(mktemp -d) || exit 1\n")
	for _, p := range parts {
		b.WriteString("pvesh get /nodes/$n" + p.path + " --output-format json >\"$d/" + p.name + "\" 2>&1 &\n")
		names.WriteString(" " + p.name)
	}
	b.WriteString("wait\nprintf '@name %s\\n' \"$n\"\nprintf '@cpus %s\\n' \"$(nproc)\"\n")
	b.WriteString("for k in" + names.String() + "; do printf '@j %s ' \"$k\"; tr -d '\\n' <\"$d/$k\"; printf '\\n'; done\nrm -rf \"$d\"")
	return b.String()
}

// pveRead – wiersze „@j <nazwa> <json>”, do tego „@name <węzeł>” i (przez SSH) „@cpus <n>”
func (a *App) pveRead(parts []pvePart) ([]string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 25*time.Second)
	defer cancel()
	var lines []string
	left := parts
	if c := a.api(); c != nil {
		left = nil
		got := make([]json.RawMessage, len(parts))
		var wg sync.WaitGroup
		cc, stop := context.WithTimeout(ctx, 8*time.Second)
		for i, p := range parts {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if r, err := c.Get(cc, c.NodePath()+p.path); err == nil {
					got[i] = r
				}
			}()
		}
		wg.Wait()
		stop()
		lines = append(lines, "@name "+c.Node)
		for i, p := range parts {
			if s := strings.TrimSpace(string(got[i])); s != "" && s != "null" && s != "[]" {
				lines = append(lines, "@j "+p.name+" "+s)
			} else if !p.extra {
				left = append(left, p)
			}
		}
	}
	var ssh []pvePart
	for _, p := range left {
		if !p.extra {
			ssh = append(ssh, p)
		}
	}
	if len(ssh) == 0 {
		return lines, nil
	}
	_, err := a.run.Run(ctx, a.cfg.Pve, pveshCmd(ssh), nil, func(l string) { lines = append(lines, l) })
	return lines, err
}

// nodeNetFull – Proxmox nie pokazuje mostów tokenowi bez uprawnienia SDN.Audit. Host bez żadnego mostu prawie się nie
// zdarza, więc wtedy pytamy jeszcze raz przez SSH; wynik starcza na 10 minut.
func (a *App) nodeNetFull(got any) json.RawMessage {
	b, _ := json.Marshal(got)
	var l []struct{ Type string }
	if json.Unmarshal(b, &l) == nil {
		for _, x := range l {
			if strings.HasSuffix(strings.ToLower(x.Type), "bridge") {
				return nil
			}
		}
	}
	a.mu.Lock()
	raw, at := a.netC, a.netAt
	a.mu.Unlock()
	if raw != nil && time.Since(at) < 10*time.Minute {
		return raw
	}
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	raw = nil
	_, _ = a.run.Run(ctx, a.Config().Pve, pveshCmd([]pvePart{{name: "network", path: "/network"}}), nil, func(s string) {
		if j, ok := strings.CutPrefix(s, "@j network "); ok && json.Valid([]byte(j)) && strings.HasPrefix(j, "[") {
			raw = json.RawMessage(j)
		}
	})
	a.mu.Lock()
	if raw != nil {
		a.netC, a.netAt = raw, time.Now()
	}
	a.mu.Unlock()
	return raw
}
