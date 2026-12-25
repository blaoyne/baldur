package core

import (
	"errors"
	"github.com/blaoyne/baldur/ui/i18n"
	"os"
	"regexp"
	"time"
)

// Strefa czasowa Baldura (logi, zadania, harmonogram). Kolejność: BALDUR_TZ → ustawienia → strefa systemu.
// Świeży kontener zwykle chodzi w UTC, więc przy pierwszym wejściu przeglądarka podaje swoją (SetTimeZone).

func localTZ() *time.Location   { return time.Local }
func setLocal(l *time.Location) { time.Local = l }

func ApplyTimeZone(tz string) {
	if e := os.Getenv("BALDUR_TZ"); e != "" {
		tz = e
	}
	if tz == "" || tz == "system" {
		return
	}
	if l, err := time.LoadLocation(tz); err == nil {
		setLocal(l)
	}
}

func checkTZ(tz string) error {
	if _, err := time.LoadLocation(tz); tz == "" || err != nil {
		return errors.New("nie znam takiej strefy czasowej – wybierz z listy, np. Europe/Berlin")
	}
	return nil
}

func (a *App) SetTimeZone(tz string) error {
	if err := checkTZ(tz); err != nil {
		return err
	}
	a.mu.Lock()
	a.cfg.TimeZone = tz
	c, first := a.cfg, a.firstRun
	a.mu.Unlock()
	ApplyTimeZone(tz)
	a.changed()
	if first { // zapisze się razem z adresem hosta; sam plik ze strefą udawałby gotowe ustawienia
		return nil
	}
	return c.Save()
}

// SetLang – język powiadomień (w oknie Windows także programu)
func (a *App) SetLang(l string) error {
	if !i18n.Valid(l) {
		return errors.New("nieznany język")
	}
	a.mu.Lock()
	a.cfg.Lang = l
	c, first := a.cfg, a.firstRun
	a.mu.Unlock()
	a.changed()
	if first {
		return nil
	}
	return c.Save()
}

var reBirthday = regexp.MustCompile(`^(0[1-9]|[12]\d|3[01])\.(0[1-9]|1[0-2])$`)

// SetBirthday – „DD.MM” albo puste; ozdoby na Nabrzeżu w tym dniu
func (a *App) SetBirthday(d string) error {
	if d != "" && !reBirthday.MatchString(d) {
		return errors.New("data urodzin: dzień i miesiąc, np. 05.09")
	}
	a.mu.Lock()
	a.cfg.Birthday = d
	c, first := a.cfg, a.firstRun
	a.mu.Unlock()
	a.changed()
	if first {
		return nil
	}
	return c.Save()
}
