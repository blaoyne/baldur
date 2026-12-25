// Package web – Baldur jako strona (LXC za Nginx Proxy Managerem): logowanie, sesje, API, zdarzenia.
package web

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	sessionDays = 30
	maxFails    = 5
	lockFor     = 15 * time.Minute
)

// bcryptCost – koszt hasła (testy obniżają)
var bcryptCost = 12

type account struct {
	User     string   `json:"user"`
	Hash     string   `json:"hash"`               // bcrypt
	TOTP     string   `json:"totp,omitempty"`     // sekret (base32) – drugi składnik logowania
	TOTPLast uint64   `json:"totpLast,omitempty"` // ostatnio użyte okno 30 s (kod nie przejdzie drugi raz)
	Recovery []string `json:"recovery,omitempty"` // skróty jednorazowych kodów zapasowych
}

// Session – zalogowane urządzenie (w pliku trzymamy tylko skrót tokenu).
type Session struct {
	ID       string `json:"id"` // pierwsze 8 znaków skrótu – do wylogowania z listy
	Created  int64  `json:"created"`
	LastSeen int64  `json:"lastSeen"`
	IP       string `json:"ip"`
	Agent    string `json:"agent"`
}

type Auth struct {
	dir         string
	mu          sync.Mutex
	acc         *account
	sessions    map[string]*Session // skrót tokenu → sesja
	fails       map[string][]time.Time
	elev        map[string]time.Time // skrót tokenu → do kiedy wolno otwierać terminal bez ponownego hasła
	pendingTOTP string               // sekret zeskanowany, czeka na pierwszy kod
	accMod      time.Time            // kiedy konto.json zmieniono – „baldur haslo” / „baldur 2fa-wylacz” działają bez restartu
	dirty       bool
}

func NewAuth(dir string) *Auth {
	a := &Auth{dir: dir, sessions: map[string]*Session{}, fails: map[string][]time.Time{}, elev: map[string]time.Time{}}
	if b, err := os.ReadFile(a.accFile()); err == nil {
		var acc account
		if json.Unmarshal(b, &acc) == nil && acc.User != "" {
			a.acc = &acc
		}
		if st, err := os.Stat(a.accFile()); err == nil {
			a.accMod = st.ModTime()
		}
	}
	if b, err := os.ReadFile(a.sessFile()); err == nil {
		_ = json.Unmarshal(b, &a.sessions)
	}
	go a.flushLoop()
	return a
}

func (a *Auth) accFile() string  { return filepath.Join(a.dir, "konto.json") }
func (a *Auth) sessFile() string { return filepath.Join(a.dir, "sesje.json") }

func (a *Auth) HasAccount() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.reloadLocked()
	return a.acc != nil
}

// SetPassword – konto (jedno) z loginem i hasłem; wylogowuje wszystkie urządzenia.
func (a *Auth) SetPassword(user, pass string) error {
	if user == "" || len(pass) < 8 {
		return errors.New("login nie może być pusty, hasło – co najmniej 8 znaków")
	}
	h, err := bcrypt.GenerateFromPassword([]byte(pass), bcryptCost)
	if err != nil {
		return err
	}
	acc := &account{User: user, Hash: string(h)}
	a.mu.Lock()
	if a.acc != nil { // zmiana hasła nie wyłącza kodu z aplikacji
		acc.TOTP, acc.TOTPLast, acc.Recovery = a.acc.TOTP, a.acc.TOTPLast, a.acc.Recovery
	}
	a.mu.Unlock()
	b, _ := json.MarshalIndent(acc, "", "  ")
	if err := os.MkdirAll(a.dir, 0o700); err != nil {
		return err
	}
	if err := writeFile(a.accFile(), b); err != nil {
		return err
	}
	a.mu.Lock()
	a.acc = acc
	a.sessions = map[string]*Session{}
	a.dirty = true
	a.mu.Unlock()
	a.flush()
	return nil
}

func writeFile(p string, b []byte) error {
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func hashTok(t string) string { s := sha256.Sum256([]byte(t)); return hex.EncodeToString(s[:]) }

// Locked – ile jeszcze trwa blokada po 5 złych hasłach z tego adresu.
func (a *Auth) Locked(ip string) time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lockedLocked(ip, time.Now())
}

func (a *Auth) lockedLocked(ip string, now time.Time) time.Duration {
	var keep []time.Time
	for _, t := range a.fails[ip] {
		if now.Sub(t) < lockFor {
			keep = append(keep, t)
		}
	}
	a.fails[ip] = keep
	if len(keep) >= maxFails {
		return lockFor - now.Sub(keep[len(keep)-maxFails])
	}
	return 0
}

var (
	ErrLocked = errors.New("za dużo prób – spróbuj za kilkanaście minut")
	ErrBad    = errors.New("zły login albo hasło")
	ErrCode   = errors.New("zły kod z aplikacji")
)

// Login – nowy token sesji albo błąd.
func (a *Auth) Login(user, pass, code, ip, agent string) (string, error) {
	a.mu.Lock()
	a.reloadLocked()
	if a.lockedLocked(ip, time.Now()) > 0 {
		a.mu.Unlock()
		return "", ErrLocked
	}
	acc := a.acc
	a.mu.Unlock()
	ok := acc != nil && user == acc.User && bcrypt.CompareHashAndPassword([]byte(acc.Hash), []byte(pass)) == nil
	if !ok {
		a.mu.Lock()
		a.fails[ip] = append(a.fails[ip], time.Now())
		a.mu.Unlock()
		return "", ErrBad
	}
	a.mu.Lock()
	second := a.checkSecondLocked(code, time.Now())
	if !second {
		a.fails[ip] = append(a.fails[ip], time.Now())
	}
	a.mu.Unlock()
	if !second {
		return "", ErrCode
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(b)
	h := hashTok(tok)
	now := time.Now().Unix()
	if len(agent) > 160 {
		agent = agent[:160]
	}
	a.mu.Lock()
	delete(a.fails, ip)
	a.sessions[h] = &Session{ID: h[:8], Created: now, LastSeen: now, IP: ip, Agent: agent}
	a.dirty = true
	a.mu.Unlock()
	a.flush()
	return tok, nil
}

// Check – czy token jest ważny (i odświeża „ostatnio widziany”).
func (a *Auth) Check(tok, ip string) bool {
	if tok == "" {
		return false
	}
	h := hashTok(tok)
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.sessions[h]
	if s == nil {
		return false
	}
	now := time.Now().Unix()
	if now-s.LastSeen > sessionDays*86400 {
		delete(a.sessions, h)
		a.dirty = true
		return false
	}
	if now-s.LastSeen > 60 {
		s.LastSeen, s.IP = now, ip
		a.dirty = true
	}
	return true
}

func (a *Auth) Logout(tok string) {
	a.mu.Lock()
	delete(a.sessions, hashTok(tok))
	a.dirty = true
	a.mu.Unlock()
	a.flush()
}

// Sessions – lista urządzeń (bieżące oznaczone).
func (a *Auth) Sessions(cur string) []map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	ch := hashTok(cur)
	var out []map[string]any
	for h, s := range a.sessions {
		out = append(out, map[string]any{"id": s.ID, "created": s.Created, "lastSeen": s.LastSeen, "ip": s.IP, "agent": s.Agent, "current": h == ch})
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["lastSeen"].(int64) > out[j]["lastSeen"].(int64) })
	return out
}

// Revoke – wyloguj urządzenie po id (albo wszystkie poza bieżącym, gdy id == "*").
func (a *Auth) Revoke(id, cur string) {
	ch := hashTok(cur)
	a.mu.Lock()
	for h, s := range a.sessions {
		if (id == "*" && h != ch) || s.ID == id {
			delete(a.sessions, h)
		}
	}
	a.dirty = true
	a.mu.Unlock()
	a.flush()
}

// ChangePassword – po sprawdzeniu starego; zostaje zalogowane tylko bieżące urządzenie.
func (a *Auth) ChangePassword(old, nw, cur string) error {
	a.mu.Lock()
	acc := a.acc
	a.mu.Unlock()
	if acc == nil || bcrypt.CompareHashAndPassword([]byte(acc.Hash), []byte(old)) != nil {
		return errors.New("stare hasło się nie zgadza")
	}
	a.mu.Lock()
	keep := a.sessions[hashTok(cur)]
	a.mu.Unlock()
	if err := a.SetPassword(acc.User, nw); err != nil {
		return err
	}
	if keep != nil {
		a.mu.Lock()
		a.sessions[hashTok(cur)] = keep
		a.dirty = true
		a.mu.Unlock()
		a.flush()
	}
	return nil
}

func (a *Auth) flush() {
	a.mu.Lock()
	if !a.dirty {
		a.mu.Unlock()
		return
	}
	b, _ := json.Marshal(a.sessions)
	a.dirty = false
	a.mu.Unlock()
	_ = os.MkdirAll(a.dir, 0o700)
	_ = writeFile(a.sessFile(), b)
}

func (a *Auth) flushLoop() {
	for range time.Tick(time.Minute) {
		a.flush()
	}
}

// ElevateFor – jak długo po ponownym wpisaniu hasła wolno otwierać terminale (jak sudo)
const ElevateFor = 15 * time.Minute

// Elevate – ponowne hasło przed czymś groźnym (terminal); złe hasła liczą się do blokady adresu jak przy logowaniu.
func (a *Auth) Elevate(tok, pass, code, ip string) error {
	a.mu.Lock()
	a.reloadLocked()
	if a.lockedLocked(ip, time.Now()) > 0 {
		a.mu.Unlock()
		return ErrLocked
	}
	acc := a.acc
	_, live := a.sessions[hashTok(tok)]
	a.mu.Unlock()
	if !live || acc == nil || bcrypt.CompareHashAndPassword([]byte(acc.Hash), []byte(pass)) != nil {
		time.Sleep(700 * time.Millisecond)
		a.mu.Lock()
		a.fails[ip] = append(a.fails[ip], time.Now())
		a.mu.Unlock()
		return errors.New("złe hasło")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.secondLocked(code, time.Now(), false) {
		a.fails[ip] = append(a.fails[ip], time.Now())
		return ErrCode
	}
	a.elev[hashTok(tok)] = time.Now().Add(ElevateFor)
	return nil
}

// Elevated – czy ta sesja niedawno potwierdziła hasło.
func (a *Auth) Elevated(tok string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	h := hashTok(tok)
	if _, live := a.sessions[h]; !live {
		return false
	}
	return time.Now().Before(a.elev[h])
}

// Owner – skrót tokenu (do przypięcia terminala do urządzenia, które go otworzyło)
func Owner(tok string) string { return hashTok(tok) }

// reloadLocked – konto zmienione z wiersza poleceń (inny proces) – wczytaj na nowo
func (a *Auth) reloadLocked() {
	st, err := os.Stat(a.accFile())
	if err != nil || !st.ModTime().After(a.accMod) {
		return
	}
	a.accMod = st.ModTime()
	if b, err := os.ReadFile(a.accFile()); err == nil {
		var acc account
		if json.Unmarshal(b, &acc) == nil && acc.User != "" {
			a.acc = &acc
		}
	}
}
