package web

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// Konta tylko do podglądu. Administrator jest jeden (konto.json); podgląd ma własne pliki – także na sesje.
// To ważne przy cofnięciu wersji: starszy Baldur zna tylko sesje.json i każdą sesję z niego uważa za administratora.

const (
	RoleAdmin  = "admin"
	RoleViewer = "podglad"
	maxViewers = 20
)

var reLogin = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N}._@-]{0,39}$`)

func (a *Auth) viewFile() string     { return filepath.Join(a.dir, "konta-podglad.json") }
func (a *Auth) viewSessFile() string { return filepath.Join(a.dir, "sesje-podglad.json") }

func loginKey(user string) string { return strings.ToLower(strings.TrimSpace(user)) }

func (a *Auth) loadViewers() {
	if b, err := os.ReadFile(a.viewFile()); err == nil {
		var l []*account
		if json.Unmarshal(b, &l) == nil {
			for _, v := range l {
				if v != nil && v.User != "" && v.Hash != "" {
					a.viewers[loginKey(v.User)] = v
				}
			}
		}
	}
	if b, err := os.ReadFile(a.viewSessFile()); err == nil {
		m := map[string]*Session{}
		if json.Unmarshal(b, &m) == nil {
			for h, s := range m {
				if s != nil && s.User != "" && a.viewers[s.User] != nil {
					a.sessions[h] = s
				}
			}
		}
	}
}

func (a *Auth) saveViewersLocked() error {
	l := []*account{}
	for _, v := range a.viewers {
		l = append(l, v)
	}
	sort.Slice(l, func(i, j int) bool { return loginKey(l[i].User) < loginKey(l[j].User) })
	b, _ := json.MarshalIndent(l, "", "  ")
	if err := os.MkdirAll(a.dir, 0o700); err != nil {
		return err
	}
	return writeFile(a.viewFile(), b)
}

// saveLocked – zapisuje plik, w którym mieszka to konto
func (a *Auth) saveLocked(acc *account) error {
	if acc == a.acc {
		return a.saveAccLocked()
	}
	return a.saveViewersLocked()
}

// accOfLocked – konto, do którego należy sesja (nil, gdy konta już nie ma)
func (a *Auth) accOfLocked(s *Session) *account {
	if s == nil {
		return nil
	}
	if s.User == "" {
		return a.acc
	}
	return a.viewers[s.User]
}

func (a *Auth) byTokLocked(tok string) (*Session, *account) {
	s := a.sessions[hashTok(tok)]
	return s, a.accOfLocked(s)
}

// Role – rola zalogowanego urządzenia albo "" (nie odświeża „ostatnio widziany”)
func (a *Auth) Role(tok string) string {
	if tok == "" {
		return ""
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s, acc := a.byTokLocked(tok)
	switch {
	case s == nil || acc == nil:
		return ""
	case s.User == "":
		return RoleAdmin
	}
	return RoleViewer
}

// dropLocked – wyloguj urządzenia konta (keep = skrót tokenu, który zostaje)
func (a *Auth) dropLocked(user, keep string) {
	for h, s := range a.sessions {
		if s.User == user && h != keep {
			delete(a.sessions, h)
			delete(a.elev, h)
		}
	}
	a.dirty = true
}

func hashPass(pass string) (string, error) {
	if len(pass) < 8 {
		return "", errors.New("hasło – co najmniej 8 znaków")
	}
	if len(pass) > 72 {
		return "", errors.New("hasło jest za długie")
	}
	h, err := bcrypt.GenerateFromPassword([]byte(pass), bcryptCost)
	return string(h), err
}

// Viewers – lista kont podglądu do Ustawień (bez skrótów haseł i sekretów)
func (a *Auth) Viewers() []map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := []map[string]any{}
	for k, v := range a.viewers {
		n, last := 0, int64(0)
		for _, s := range a.sessions {
			if s.User == k {
				n++
				last = max(last, s.LastSeen)
			}
		}
		out = append(out, map[string]any{"user": v.User, "totp": v.TOTP != "", "devices": n, "lastSeen": last})
	}
	sort.Slice(out, func(i, j int) bool { return loginKey(out[i]["user"].(string)) < loginKey(out[j]["user"].(string)) })
	return out
}

func (a *Auth) AddViewer(user, pass string) error {
	user = strings.TrimSpace(user)
	if !reLogin.MatchString(user) {
		return errors.New("login: litery, cyfry i znaki . _ @ - (do 40)")
	}
	h, err := hashPass(pass)
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.reloadLocked()
	k := loginKey(user)
	if a.acc != nil && loginKey(a.acc.User) == k || a.viewers[k] != nil {
		return errors.New("takie konto już jest")
	}
	if len(a.viewers) >= maxViewers {
		return errors.New("za dużo kont")
	}
	a.viewers[k] = &account{User: user, Hash: h}
	if err := a.saveViewersLocked(); err != nil {
		delete(a.viewers, k)
		return err
	}
	log.Print("accounts: added: read-only account")
	return nil
}

// SetViewerPassword – nowe hasło od administratora; urządzenia tego konta zostają wylogowane
func (a *Auth) SetViewerPassword(user, pass string) error { return a.viewerPassword(user, pass, "") }

func (a *Auth) viewerPassword(user, pass, keep string) error {
	h, err := hashPass(pass)
	if err != nil {
		return err
	}
	a.mu.Lock()
	k := loginKey(user)
	old := a.viewers[k]
	if old == nil {
		a.mu.Unlock()
		return errors.New("nie ma takiego konta")
	}
	n := *old // nowy obiekt: logowanie rozpoczęte ze starym hasłem już nie przejdzie
	n.Hash = h
	if keep == "" { // hasło nadał administrator: urządzenia dodane wcześniej tracą dostęp
		n.Keys = nil
	}
	a.viewers[k] = &n
	if err := a.saveViewersLocked(); err != nil {
		a.viewers[k] = old
		a.mu.Unlock()
		return err
	}
	a.dropLocked(k, keep)
	a.mu.Unlock()
	a.flush()
	log.Print("accounts: new password: read-only account")
	return nil
}

func (a *Auth) DeleteViewer(user string) error {
	a.mu.Lock()
	k := loginKey(user)
	old := a.viewers[k]
	if old == nil {
		a.mu.Unlock()
		return errors.New("nie ma takiego konta")
	}
	delete(a.viewers, k)
	if err := a.saveViewersLocked(); err != nil {
		a.viewers[k] = old
		a.mu.Unlock()
		return err
	}
	delete(a.pending, k)
	a.dropLocked(k, "")
	a.mu.Unlock()
	a.flush()
	log.Print("accounts: deleted: read-only account")
	return nil
}

// ViewerTOTPOff – ktoś z podglądem zgubił telefon; hasło zostaje
func (a *Auth) ViewerTOTPOff(user string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	v := a.viewers[loginKey(user)]
	if v == nil {
		return errors.New("nie ma takiego konta")
	}
	v.TOTP, v.TOTPLast, v.Recovery = "", 0, nil
	log.Print("accounts: app code switched off: read-only account")
	return a.saveViewersLocked()
}

// TOTPOptional – część kont loguje się bez kodu z aplikacji, więc pole na stronie logowania nie może być wymagane
func (a *Auth) TOTPOptional() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.acc == nil || a.acc.TOTP == "" {
		return true
	}
	for _, v := range a.viewers {
		if v.TOTP == "" {
			return true
		}
	}
	return false
}

// dummyHash – nieznany login liczy się tak samo długo jak znany
var dummyHash = sync.OnceValue(func() []byte {
	h, _ := bcrypt.GenerateFromPassword([]byte(time.Now().String()), bcryptCost)
	return h
})
