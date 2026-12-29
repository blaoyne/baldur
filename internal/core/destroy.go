package core

import (
	"context"
	"errors"
	"log"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Usuwanie kontenera: tylko wyłączony, po przepisaniu jego nazwy. Kopie zapasowe zostają; Proxmox sam wykreśla
// kontener z zadań kopii, HA i uprawnień (--purge).

type DestroyInfo struct {
	Name  string   `json:"name"`
	Disks []string `json:"disks"` // co zniknie: „/ · 8G”, „/dane · 100G”
	Binds []string `json:"binds"` // katalogi z hosta – zostają
	Snaps int      `json:"snaps"`
	Jobs  int      `json:"jobs"`  // zadania kopii, z których zniknie
	Store string   `json:"store"` // magazyn na ostatnią kopię
	Deny  string   `json:"deny,omitempty"`
}

const destroyInfoSh = `id=$1; e=${BALDUR_PVE_ETC:-/etc/pve}; f=$e/lxc/$id.conf
[ -f "$f" ] || { echo "@none"; echo "@end"; exit 0; }
echo "@snaps $(grep -c '^\[' "$f")"
sed -n '/^\[/q; s/^/@c /p' "$f"
pct status "$id" 2>/dev/null | sed 's/^status: /@st /'
echo "@jobs $(sed -n 's/^[[:space:]]*vmid //p' "$e/jobs.cfg" 2>/dev/null | tr -d ' ' | grep -Ec "(^|,)$id(,|$)")"
echo "@end"
`

var reVolKey = regexp.MustCompile(`^(rootfs|mp\d+|unused\d+)$`)

func (a *App) destroyInfo(ctx context.Context, id int) (*DestroyInfo, error) {
	cfg := a.Config()
	if cfg.Pve == "" {
		return nil, errors.New("brak hosta Proxmox VE w ustawieniach")
	}
	if id < 100 || id > 999999999 {
		return nil, errors.New("zły numer kontenera")
	}
	r := &DestroyInfo{Disks: []string{}, Binds: []string{}, Store: cfg.BackupSto}
	if r.Store == "" {
		r.Store = "pbs"
	}
	c, st, end, none := map[string]string{}, "", false, false
	if _, err := a.runScript(ctx, cfg.Pve, destroyInfoSh, []string{strconv.Itoa(id)}, func(l string) {
		k, v, _ := strings.Cut(strings.TrimRight(l, "\r"), " ")
		switch k {
		case "@none":
			none = true
		case "@snaps":
			r.Snaps, _ = strconv.Atoi(v)
		case "@jobs":
			r.Jobs, _ = strconv.Atoi(v)
		case "@st":
			st = strings.TrimSpace(v)
		case "@c":
			if x, y, ok := strings.Cut(v, ": "); ok && !strings.HasPrefix(v, "#") {
				c[x] = strings.TrimSpace(y)
			}
		case "@end":
			end = true
		}
	}); err != nil {
		return nil, err
	}
	switch {
	case !end:
		return nil, errors.New("maszyna nie odpowiedziała")
	case none:
		return nil, errNoCt
	}
	r.Name = c["hostname"]
	keys := []string{}
	for k := range c {
		if reVolKey.MatchString(k) {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, k int) bool { // dysk systemowy pierwszy
		if keys[i] == "rootfs" || keys[k] == "rootfs" {
			return keys[i] == "rootfs"
		}
		return keys[i] < keys[k]
	})
	for _, k := range keys {
		vol, bind := mpVol(c[k])
		at := mpOpt(c[k], "mp")
		if bind {
			r.Binds = append(r.Binds, vol)
			continue
		}
		switch {
		case k == "rootfs":
			at = "/"
		case at == "":
			at = vol
		}
		if s := mpOpt(c[k], "size"); s != "" {
			at += " · " + s
		}
		r.Disks = append(r.Disks, at)
	}
	switch {
	case r.Name != "" && strings.EqualFold(r.Name, selfHost()):
		r.Deny = "w tym kontenerze działa Baldur"
	case c["protection"] == "1":
		r.Deny = "kontener jest chroniony przed usunięciem (Proxmox → Opcje → Ochrona)"
	case c["lock"] != "":
		r.Deny = "kontener jest zablokowany przez inne zadanie Proxmoxa"
	case st != "stopped":
		r.Deny = "najpierw wyłącz kontener"
	}
	return r, nil
}

var errNoCt = errors.New("tego kontenera już nie ma")

// DestroyInfo – dane do okna „Usuń kontener”; sam odczyt
func (a *App) DestroyInfo(id int) (*DestroyInfo, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 60*time.Second)
	defer cancel()
	return a.destroyInfo(ctx, id)
}

// Destroy – zadanie „Usuwanie”; stan i nazwa sprawdzane od nowa, bo okno mogło długo stać otwarte
func (a *App) Destroy(id int, confirm string, backup bool) error {
	info, err := a.DestroyInfo(id)
	if err != nil {
		return err
	}
	if info.Deny != "" {
		return errors.New(info.Deny)
	}
	name := info.Name
	if name == "" {
		name = strconv.Itoa(id)
	}
	if !strings.EqualFold(strings.TrimSpace(confirm), name) {
		return errors.New("wpisz nazwę kontenera, żeby potwierdzić")
	}
	j, err := a.startJob("destroy", "Usuwanie: "+name)
	if err != nil {
		return err
	}
	pve, sid := a.Config().Pve, strconv.Itoa(id)
	q := &QItem{Key: MachineKey("CT", pve, sid), Kind: "CT", ID: sid, Name: name, State: "run", Steps: []Step{}, Log: []string{}, Count: -1, Started: time.Now().Unix()}
	a.mu.Lock()
	j.Queue = append(j.Queue, q)
	a.mu.Unlock()
	a.changed()
	go func() {
		step, logl, finish := a.stepJob(j, q)
		ctx, cancel := context.WithTimeout(a.ctx, 24*time.Hour)
		defer cancel()
		if backup {
			step("Ostatnia kopia")
			code, err := a.run.Run(ctx, pve, "vzdump "+sid+" --storage "+shq(info.Store)+" --mode stop --remove 0 --notes-template "+quote(bkNote+", przed usunięciem")+" </dev/null 2>&1", nil, logl)
			if err != nil || code != 0 {
				if err != nil {
					logl("błąd: " + err.Error())
				}
				finish(false, "bez zmian", "kopia się nie udała – kontener nie został usunięty")
				return
			}
		}
		step("Usuwanie CT " + sid)
		code, err := a.run.Run(ctx, pve, "pct destroy "+sid+" --purge 1 </dev/null 2>&1", nil, logl)
		if err != nil {
			logl("błąd: " + err.Error())
		}
		// liczy się to, czy kontener naprawdę zniknął, także gdy połączenie padło w trakcie
		gone := false
		for i := 0; i < 5 && ctx.Err() == nil; i++ {
			_, e := a.destroyInfo(ctx, id)
			if gone = errors.Is(e, errNoCt); gone || e == nil && err == nil {
				break
			}
			select {
			case <-ctx.Done():
			case <-time.After(restoreRetry):
			}
		}
		if !gone {
			log.Printf("destroy CT %s: failed (exit %d, %v)", sid, code, err)
			finish(false, "nieudane", "kontener nie został usunięty – szczegóły w logu")
			return
		}
		log.Printf("destroy CT %s: ok", sid)
		a.mu.Lock()
		keep := a.last[:0:0]
		for _, m := range a.last {
			if m.Key != q.Key {
				keep = append(keep, m)
			}
		}
		a.last = keep
		a.saveSnapLocked()
		a.mu.Unlock()
		msg := "usunięty ✓"
		if backup {
			msg = "usunięty, ostatnia kopia jest na liście ✓"
		}
		finish(true, "usunięty", msg)
	}()
	return nil
}
