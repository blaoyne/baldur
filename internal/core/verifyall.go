package core

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// Zbiorcza weryfikacja: niesprawdzone kopie wybranych maszyn, maszyna po maszynie (PBS nie przyjmuje listy).
// Kolejkę prowadzi Baldur, więc zamknięcie przeglądarki jej nie przerywa.

// VerItem – jedna maszyna w kolejce
type VerItem struct {
	ID    int    `json:"id"`
	Volid string `json:"volid"` // dowolna kopia tej maszyny: wskazuje magazyn i przestrzeń nazw
	N     int    `json:"n"`     // ile kopii czeka
	UPID  string `json:"upid,omitempty"`
	State string `json:"state"` // wait run ok err skip
	Err   string `json:"err,omitempty"`
}

// VerAll – cała kolejka
type VerAll struct {
	Items    []*VerItem `json:"items"`
	Started  int64      `json:"started"`
	Finished int64      `json:"finished,omitempty"`
	Running  bool       `json:"running"`
	Stop     bool       `json:"stop,omitempty"`
}

var verPoll = 5 * time.Second

// VerifyAll – uruchamia kolejkę
func (a *App) VerifyAll(items []VerItem) error {
	if a.Config().Pbs == "" {
		return errors.New("brak serwera kopii – wpisz adres PBS w Ustawieniach")
	}
	v := &VerAll{Started: time.Now().Unix(), Running: true, Items: []*VerItem{}}
	seen := map[int]bool{}
	for _, x := range items {
		if m := reBkSnap.FindStringSubmatch(x.Volid); m == nil || seen[x.ID] || x.ID < 100 {
			return errors.New("nieprawidłowa kopia")
		}
		seen[x.ID] = true
		v.Items = append(v.Items, &VerItem{ID: x.ID, Volid: x.Volid, N: x.N, State: "wait"})
	}
	if len(v.Items) == 0 {
		return errors.New("nic nie zaznaczono")
	}
	a.mu.Lock()
	if a.verAll != nil && a.verAll.Running {
		a.mu.Unlock()
		return errors.New("weryfikacja już trwa")
	}
	a.verAll = v
	a.mu.Unlock()
	go a.verifyLoop(v)
	return nil
}

func (a *App) verifyLoop(v *VerAll) {
	set := func(f func()) { a.mu.Lock(); f(); a.mu.Unlock() }
	stopped := func() bool { a.mu.Lock(); defer a.mu.Unlock(); return v.Stop || a.ctx.Err() != nil }
	for _, it := range v.Items {
		if stopped() {
			set(func() { it.State = "skip" })
			continue
		}
		u, err := a.BackupVerify(it.ID, it.Volid, true)
		if err != nil {
			set(func() { it.State, it.Err = "err", err.Error() })
			continue
		}
		set(func() { it.State, it.UPID = "run", u })
		if stopped() { // „Zatrzymaj” wciśnięte, zanim znany był numer zadania
			_ = a.PbsStop(u)
		}
		for bad := 0; ; {
			select {
			case <-a.ctx.Done():
				return // zadanie na serwerze kopii skończy się samo
			case <-time.After(verPoll):
			}
			ok, done, err := a.verDone(u)
			if err != nil {
				if bad++; bad < 60 { // chwilowy brak połączenia nie kończy kolejki
					continue
				}
				set(func() { it.State, it.Err = "err", err.Error() })
				break
			}
			bad = 0
			if done {
				set(func() {
					it.State = "ok"
					if !ok {
						it.State = "err"
						if v.Stop {
							it.State = "skip"
						}
					}
				})
				break
			}
		}
	}
	set(func() { v.Running, v.Finished = false, time.Now().Unix() })
}

func (a *App) verDone(upid string) (ok, done bool, err error) {
	m, err := a.PbsTask(upid)
	if err != nil {
		return false, false, err
	}
	b, _ := json.Marshal(m["status"])
	var st struct{ Status, Exitstatus string }
	if json.Unmarshal(b, &st) != nil || st.Status == "" {
		return false, false, errors.New("serwer kopii nie odpowiedział")
	}
	return strings.HasPrefix(st.Exitstatus, "OK") || strings.HasPrefix(st.Exitstatus, "WARNINGS"), st.Status == "stopped", nil
}

// VerifyAllGet – stan kolejki albo nil
func (a *App) VerifyAllGet() *VerAll {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.verAll == nil {
		return nil
	}
	c := *a.verAll
	c.Items = nil
	for _, x := range a.verAll.Items {
		y := *x
		c.Items = append(c.Items, &y)
	}
	return &c
}

// VerifyAllStop – przerywa bieżące zadanie i resztę kolejki
func (a *App) VerifyAllStop() error {
	a.mu.Lock()
	u := ""
	if a.verAll == nil || !a.verAll.Running {
		a.mu.Unlock()
		return errors.New("weryfikacja nie trwa")
	}
	a.verAll.Stop = true
	for _, x := range a.verAll.Items {
		if x.State == "run" {
			u = x.UPID
		}
	}
	a.mu.Unlock()
	if u == "" {
		return nil
	}
	return a.PbsStop(u)
}
