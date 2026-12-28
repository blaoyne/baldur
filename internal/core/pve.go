package core

// API Proxmoxa: historia z RRD, działania na maszynach (zasilanie, backup, migawki), zadania (UPID).
// Odczyty i działania idą tokenem; aktualizacje apt dalej przez SSH.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/blaoyne/baldur/internal/pveapi"
)

var (
	reSnap = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{1,39}$`)
	reUPID = regexp.MustCompile(`^UPID:[A-Za-z0-9:._@!-]{10,300}$`)
	ranges = map[string]bool{"hour": true, "day": true, "week": true, "month": true, "year": true}
)

// FakeAPI – tryb pokazowy: odpowiedzi API bez Proxmoxa
var FakeAPI func(method, path string, form url.Values) (json.RawMessage, error)

// api – klient z bieżących ustawień (nil, gdy nie ustawiono)
func (a *App) api() *pveapi.Client {
	a.mu.Lock()
	defer a.mu.Unlock()
	c := a.cfg
	if FakeAPI != nil {
		return &pveapi.Client{Node: "pve1", Fake: FakeAPI}
	}
	if c.PveToken == "" {
		return nil
	}
	apiURL := c.PveAPI
	if apiURL == "" {
		apiURL = DefaultAPIURL(c.Pve)
	}
	node := c.PveNode
	if node == "" {
		if st := a.status[c.Pve]; st != nil && st.Kv["hostname"] != "" {
			node = st.Kv["hostname"]
		} else {
			h := c.Pve
			if i := strings.Index(h, "@"); i >= 0 {
				h = h[i+1:]
			}
			node, _, _ = strings.Cut(h, ".")
		}
	}
	key := apiURL + "|" + c.PveToken + "|" + node + "|" + c.PvePin
	if a.apiC == nil || a.apiKey != key {
		a.apiC = &pveapi.Client{URL: apiURL, Token: c.PveToken, Node: node, Pin: c.PvePin}
		a.apiKey = key
	}
	return a.apiC
}

// DefaultAPIURL – adres API z hosta SSH: root@pve1.example.com → https://pve1.example.com:8006
func DefaultAPIURL(sshTarget string) string {
	h := sshTarget
	if i := strings.Index(h, "@"); i >= 0 {
		h = h[i+1:]
	}
	if i := strings.LastIndex(h, ":"); i >= 0 {
		h = h[:i]
	}
	if h == "" {
		return ""
	}
	return "https://" + h + ":8006"
}

// HasAPI – czy jest token (karta maszyny, historia, działania)
func (a *App) HasAPI() bool { return a.api() != nil }

// TestAPI – „Sprawdź połączenie” w Ustawieniach (z formularza, przed zapisaniem)
func (a *App) TestAPI(c pveapiCfg) (map[string]any, error) {
	if c.URL == "" {
		c.URL = DefaultAPIURL(a.Config().Pve)
	}
	cl := &pveapi.Client{URL: strings.TrimRight(c.URL, "/"), Token: c.Token, Node: c.Node, Pin: c.Pin}
	if FakeAPI != nil {
		cl = &pveapi.Client{Node: "pve1", Fake: FakeAPI}
	} else if err := cl.Valid(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	v, perms, err := cl.Probe(ctx)
	var ce *pveapi.CertError
	if errors.As(err, &ce) {
		return map[string]any{"cert": ce.Fingerprint, "why": ce.Reason}, nil
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"version": v, "perms": perms}, nil
}

type pveapiCfg struct {
	URL, Token, Node, Pin string
}

// APICfg – z formularza ustawień
func APICfg(url, token, node, pin string) pveapiCfg { return pveapiCfg{url, token, node, pin} }

// gather – kilka zasobów naraz; brak opcjonalnego trafia do "errors"
func gather(ctx context.Context, c *pveapi.Client, parts [][3]string) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	data := make([]json.RawMessage, len(parts))
	errs := make([]error, len(parts))
	var wg sync.WaitGroup
	for i, p := range parts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			data[i], errs[i] = c.Get(ctx, p[1])
		}()
	}
	wg.Wait()
	out, soft := map[string]any{}, map[string]string{}
	for i, p := range parts {
		switch {
		case errs[i] == nil:
			out[p[0]] = data[i]
		case p[2] == "opt":
			soft[p[0]] = errs[i].Error()
		default:
			return nil, errs[i]
		}
	}
	out["errors"] = soft
	return out, nil
}

// Guest – karta maszyny w częściach, żeby wykresy nie czekały na wolną listę backupów z PBS:
// rrd – historia (średnia i szczyty), info – stan, migawki i zadania, backups – kopie, a dla hosta magazyny i harmonogram.
// kind: lxc | qemu | node
func (a *App) Guest(kind string, id int, rng, part string) (map[string]any, error) {
	c := a.api()
	if c == nil {
		return nil, errors.New("brak API Proxmoxa – wpisz adres i token w Ustawieniach")
	}
	if !ranges[rng] {
		rng = "hour"
	}
	n := c.NodePath()
	g := n
	if kind != "node" {
		if (kind != "lxc" && kind != "qemu") || id < 100 {
			return nil, errors.New("nieprawidłowa maszyna")
		}
		g = fmt.Sprintf("%s/%s/%d", n, kind, id)
	}
	switch part {
	case "rrd":
		return gather(a.ctx, c, [][3]string{
			{"rrd", g + "/rrddata?cf=AVERAGE&timeframe=" + rng, ""},
			{"peak", g + "/rrddata?cf=MAX&timeframe=" + rng, "opt"},
		})
	case "info":
		if kind == "node" {
			m, err := gather(a.ctx, c, [][3]string{
				{"tasks", n + "/tasks?limit=20&source=all", "opt"},
				{"node", n + "/status", "opt"},
				{"network", n + "/network", "opt"},
			})
			if err == nil {
				if raw := a.nodeNetFull(m["network"]); raw != nil {
					m["network"] = raw
				}
			}
			return m, err
		}
		return gather(a.ctx, c, [][3]string{
			{"status", g + "/status/current", "opt"},
			{"snapshots", g + "/snapshot", "opt"},
			{"snapFeature", g + "/feature?feature=snapshot", "opt"}, // czy Proxmox w ogóle pozwala zrobić tej maszynie migawkę
			{"tasks", fmt.Sprintf("%s/tasks?limit=12&source=all&vmid=%d", n, id), "opt"},
		})
	case "net":
		if kind == "node" {
			return map[string]any{}, nil
		}
		l, err := a.guestNets(c, g, kind, id)
		if err != nil {
			return nil, err
		}
		return map[string]any{"nets": l}, nil
	case "backups":
		if kind == "node" {
			return gather(a.ctx, c, [][3]string{
				{"storage", n + "/storage", "opt"},
				{"jobs", "/cluster/backup", "opt"},
				{"notbacked", "/cluster/backup-info/not-backed-up", "opt"},
			})
		}
		bs := a.Config().BackupSto
		if bs == "" {
			bs = "pbs"
		}
		return gather(a.ctx, c, [][3]string{
			{"backups", fmt.Sprintf("%s/storage/%s/content?content=backup&vmid=%d", n, url.PathEscape(bs), id), "opt"},
		})
	}
	return nil, errors.New("nieznana część karty maszyny")
}

// GuestAction – zasilanie, backup, migawki; zwraca numer zadania Proxmoxa (UPID)
func (a *App) GuestAction(kind string, id int, act, snap string, start bool) (string, error) {
	c := a.api()
	if c == nil {
		return "", errors.New("brak API Proxmoxa – wpisz adres i token w Ustawieniach")
	}
	if (kind != "lxc" && kind != "qemu") || id < 100 {
		return "", errors.New("nieprawidłowa maszyna")
	}
	n := c.NodePath()
	g := fmt.Sprintf("%s/%s/%d", n, kind, id)
	method, path, form := http.MethodPost, "", url.Values{}
	switch act {
	case "start", "shutdown", "reboot", "stop":
		path = g + "/status/" + act
	case "backup":
		bs := a.Config().BackupSto
		if bs == "" {
			bs = "pbs"
		}
		// remove=0: ręczny backup niczego starszego nie usuwa
		path = n + "/vzdump"
		form = url.Values{"vmid": {strconv.Itoa(id)}, "storage": {bs}, "mode": {"snapshot"}, "remove": {"0"}, "notes-template": {"{{guestname}}, z Baldura"}}
	case "snapshot", "rollback", "delsnapshot":
		if !reSnap.MatchString(snap) || snap == "current" {
			return "", errors.New("nazwa migawki: zaczyna się literą, 2–40 znaków – litery bez polskich znaków, cyfry, - i _")
		}
		path = g + "/snapshot"
		switch act {
		case "snapshot":
			form = url.Values{"snapname": {snap}, "description": {"Z Baldura"}}
		case "rollback":
			path += "/" + snap + "/rollback"
			if start {
				form.Set("start", "1")
			}
		case "delsnapshot":
			method, path = http.MethodDelete, path+"/"+snap
		}
	default:
		return "", errors.New("nieznane działanie")
	}
	// zamknięta karta przeglądarki nie może uciąć wysłanego już polecenia
	ctx, cancel := context.WithTimeout(context.WithoutCancel(a.ctx), 30*time.Second)
	defer cancel()
	raw, err := c.Call(ctx, method, path, form)
	var upid string
	if err == nil && json.Unmarshal(raw, &upid) != nil {
		err = errors.New("Proxmox nie podał numeru zadania – sprawdź listę zadań")
	}
	if err != nil {
		log.Printf("%s %s %d: %v", act, kind, id, err)
		return "", err
	}
	log.Printf("%s %s %d %s: started (%s)", act, kind, id, snap, upid)
	a.mu.Lock()
	if a.mon != nil {
		a.mon.last = time.Time{} // świeży stan przy następnym odczycie
	}
	a.mu.Unlock()
	return upid, nil
}

// Task – stan zadania Proxmoxa (i ostatnie linie jego logu)
func (a *App) Task(upid string) (map[string]any, error) {
	c := a.api()
	if c == nil {
		return nil, errors.New("brak API Proxmoxa")
	}
	if !reUPID.MatchString(upid) {
		return nil, errors.New("nieprawidłowy numer zadania")
	}
	t := c.NodePath() + "/tasks/" + url.PathEscape(upid)
	return gather(a.ctx, c, [][3]string{{"status", t + "/status", ""}, {"log", t + "/log?start=0&limit=2000", "opt"}})
}
