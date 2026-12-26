package core

// Historia zajętości magazynu. Proxmox sam ją zapisuje (do roku wstecz), Baldur niczego nie zbiera.
// Do tego kontenery z dyskiem na tym magazynie: ile urosły w tym samym czasie. Tylko odczyt.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

type StorPoint struct {
	T     int64    `json:"t"`
	Used  *float64 `json:"used"` // null = przerwa w danych
	Total float64  `json:"total"`
}

type StorGuest struct {
	ID    int     `json:"id"`
	Name  string  `json:"name"`
	Used  float64 `json:"used"`
	Delta float64 `json:"delta"`
}

type StorHist struct {
	Points []StorPoint `json:"points"`
	Guests []StorGuest `json:"guests"`
}

// StorageHist – zajętość magazynu w wybranym okresie; guests: także kontenery, które się w nim zmieniły
func (a *App) StorageHist(storage, rng string, guests bool) (*StorHist, error) {
	c := a.api()
	if c == nil {
		return nil, errors.New("brak API Proxmoxa – wpisz adres i token w Ustawieniach")
	}
	if !reStorage.MatchString(storage) {
		return nil, errors.New("nieprawidłowa nazwa magazynu")
	}
	if !ranges[rng] {
		rng = "week"
	}
	ctx, cancel := context.WithTimeout(a.ctx, 40*time.Second)
	defer cancel()
	n, q := c.NodePath(), "/rrddata?cf=AVERAGE&timeframe="+rng
	raw, err := c.Get(ctx, n+"/storage/"+url.PathEscape(storage)+q)
	if err != nil {
		return nil, err
	}
	var pts []struct {
		Time  int64    `json:"time"`
		Used  *float64 `json:"used"`
		Total *float64 `json:"total"`
	}
	if err := json.Unmarshal(raw, &pts); err != nil {
		return nil, errors.New("Proxmox podał nieczytelną historię magazynu")
	}
	h := &StorHist{Points: []StorPoint{}, Guests: []StorGuest{}}
	for _, p := range pts {
		x := StorPoint{T: p.Time, Used: p.Used}
		if p.Total != nil {
			x.Total = *p.Total
		}
		h.Points = append(h.Points, x)
	}

	if !guests {
		return h, nil
	}
	// lista kontenerów jest dodatkiem: gdy się nie uda, zostaje sam wykres
	var cts []struct {
		VMID json.Number `json:"vmid"`
		Name string      `json:"name"`
	}
	if raw, err = c.Get(ctx, n+"/lxc"); err != nil || json.Unmarshal(raw, &cts) != nil {
		return h, nil
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for _, x := range cts {
		id, _ := x.VMID.Int64()
		if id < 100 {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			g := fmt.Sprintf("%s/lxc/%d", n, id)
			raw, err := c.Get(ctx, g+"/config")
			var cfg struct {
				Rootfs string `json:"rootfs"`
			}
			if err != nil || json.Unmarshal(raw, &cfg) != nil || !strings.HasPrefix(cfg.Rootfs, storage+":") {
				return
			}
			if raw, err = c.Get(ctx, g+q); err != nil {
				return
			}
			if first, last, ok := firstLast(raw); ok {
				mu.Lock()
				h.Guests = append(h.Guests, StorGuest{ID: int(id), Name: x.Name, Used: last, Delta: last - first})
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	sort.Slice(h.Guests, func(i, j int) bool {
		x, y := h.Guests[i], h.Guests[j]
		return x.Delta > y.Delta || x.Delta == y.Delta && x.ID < y.ID
	})
	return h, nil
}

// firstLast – zajętość dysku kontenera na początku i na końcu okresu (zatrzymany kontener podaje zero albo nic)
func firstLast(raw json.RawMessage) (first, last float64, ok bool) {
	var pts []struct {
		Disk *float64 `json:"disk"`
	}
	if json.Unmarshal(raw, &pts) != nil {
		return 0, 0, false
	}
	for _, p := range pts {
		if p.Disk == nil || *p.Disk <= 0 {
			continue
		}
		if !ok {
			first, ok = *p.Disk, true
		}
		last = *p.Disk
	}
	return first, last, ok
}
