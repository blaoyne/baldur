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
	User     string     `json:"user"`
	Hash     string     `json:"hash"`               // bcrypt
	TOTP     string     `json:"totp,omitempty"`     // sekret (base32) – drugi składnik logowania
	TOTPLast uint64     `json:"totpLast,omitempty"` // ostatnio użyte okno 30 s (kod nie przejdzie drugi raz)
	Recovery []string   `json:"recovery,omitempty"` // skróty jednorazowych kodów zapasowych
	Handle   string     `json:"handle,omitempty"`   // losowy numer konta dla kluczy dostępu
	Keys     []*PassKey `json:"keys,omitempty"`     // logowanie odciskiem albo twarzą
}

// Session – zalogowane urządzenie (w pliku trzymamy tylko skrót tokenu).
type Session struct {
	ID       string `json:"id"` // pierwsze 8 znaków skrótu – do wylogowania z listy
	Created  int64  `json:"created"`
	LastSeen int64  `json:"lastSeen"`
	IP       string `json:"ip"`
	Agent    string `json:"agent"`
	User     string `json:"user,omitempty"` // "" = administrator, inaczej konto podglądu (małymi literami)
}

type Auth struct {
	dir      string
	mu       sync.Mutex
	acc      *account
	viewers  map[string]*account // konta tylko do podglądu
	sessions map[string]*Session // skrót tokenu → sesja
	fails    map[string][]time.Time
	elev     map[string]time.Time // skrót tokenu → do kiedy wolno otwierać terminal bez ponownego hasła
	pending  map[string]string    // konto → sekret zeskanowany, czeka na pierwszy kod
	accMod   time.Time            // kiedy konto.json zmieniono – „baldur haslo” / „baldur 2fa-wylacz” działają bez restartu
	dirty    bool
	chal     map[string]challenge // wyzwania dla kluczy dostępu
}

func NewAuth(dir string) *Auth {
	a := &Auth{dir: dir, sessions: map[string]*Session{}, fails: map[string][]time.Time{}, elev: map[string]time.Time{}, viewers: map[string]*account{}, pending: map[string]string{}, chal: map[string]challenge{}}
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
		for h, s := range a.sessions {
			if s == nil || s.User != "" {
				delete(a.sessions, h)
			}
		}
	}
	a.loadViewers()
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

// SetPassword – konto administratora (jedno) z loginem i hasłem; wylogowuje wszystkie jego urządzenia.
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
		acc.Handle, acc.Keys = a.acc.Handle, a.acc.Keys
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
	a.dropLocked("", "")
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
	acc, key := a.acc, ""
	if acc == nil || user != acc.User {
		key = loginKey(user)
		acc = a.viewers[key]
	}
	a.mu.Unlock()
	hash := dummyHash()
	if acc != nil {
		hash = []byte(acc.Hash)
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(pass)) != nil || acc == nil {
		a.mu.Lock()
		a.fails[ip] = append(a.fails[ip], time.Now())
		a.mu.Unlock()
		return "", ErrBad
	}
	a.mu.Lock()
	if key == "" { // konto mogło się w tej chwili wczytać na nowo (hasło z wiersza poleceń)
		if a.acc == nil || a.acc.Hash != acc.Hash {
			a.mu.Unlock()
			return "", ErrBad
		}
		acc = a.acc
	}
	second := a.secondLocked(acc, code, time.Now(), true)
	if !second {
		a.fails[ip] = append(a.fails[ip], time.Now())
	}
	a.mu.Unlock()
	if !second {
		return "", ErrCode
	}
	a.mu.Lock()
	if key == "" {
		// tylko administrator zeruje licznik złych haseł – inaczej ktoś z podglądem mógłby zgadywać jego hasło bez końca,
		// logując się co cztery próby na swoje konto
		delete(a.fails, ip)
	} else if a.viewers[key] != acc { // w tej chwili konto usunięto albo dostało nowe hasło
		a.mu.Unlock()
		return "", ErrBad
	}
	tok, err := a.newSessionLocked(key, ip, agent)
	a.mu.Unlock()
	if err == nil {
		a.flush()
	}
	return tok, err
}

func (a *Auth) newSessionLocked(user, ip, agent string) (string, error) {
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
	a.sessions[h] = &Session{ID: h[:8], Created: now, LastSeen: now, IP: ip, Agent: agent, User: user}
	a.dirty = true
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
	if s == nil || a.accOfLocked(s) == nil {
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

// Sessions – lista urządzeń (bieżące oznaczone). Podgląd widzi tylko swoje, administrator wszystkie.
func (a *Auth) Sessions(cur string) []map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	ch := hashTok(cur)
	me := a.sessions[ch]
	var out []map[string]any
	for h, s := range a.sessions {
		if me != nil && me.User != "" && s.User != me.User {
			continue
		}
		name := ""
		if v := a.viewers[s.User]; v != nil && s.User != "" {
			name = v.User
		}
		out = append(out, map[string]any{"id": s.ID, "created": s.Created, "lastSeen": s.LastSeen, "ip": s.IP, "agent": s.Agent, "current": h == ch, "user": name})
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["lastSeen"].(int64) > out[j]["lastSeen"].(int64) })
	return out
}

// Revoke – wyloguj urządzenie po id (albo wszystkie poza bieżącym, gdy id == "*"); podgląd tylko wśród swoich
func (a *Auth) Revoke(id, cur string) {
	ch := hashTok(cur)
	a.mu.Lock()
	me := a.sessions[ch]
	for h, s := range a.sessions {
		if me != nil && me.User != "" && s.User != me.User {
			continue
		}
		if (id == "*" && h != ch) || s.ID == id {
			delete(a.sessions, h)
			delete(a.elev, h)
		}
	}
	a.dirty = true
	a.mu.Unlock()
	a.flush()
}

// ChangePassword – po sprawdzeniu starego; zostaje zalogowane tylko bieżące urządzenie.
func (a *Auth) ChangePassword(old, nw, cur string) error {
	a.mu.Lock()
	s, acc := a.byTokLocked(cur)
	a.mu.Unlock()
	if acc == nil || bcrypt.CompareHashAndPassword([]byte(acc.Hash), []byte(old)) != nil {
		return errors.New("stare hasło się nie zgadza")
	}
	if s.User != "" {
		return a.viewerPassword(acc.User, nw, hashTok(cur))
	}
	keep := s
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
	adm, view := map[string]*Session{}, map[string]*Session{}
	for h, s := range a.sessions {
		if s.User == "" {
			adm[h] = s
		} else {
			view[h] = s
		}
	}
	b, _ := json.Marshal(adm)
	bv, _ := json.Marshal(view)
	a.dirty = false
	a.mu.Unlock()
	_ = os.MkdirAll(a.dir, 0o700)
	_ = writeFile(a.sessFile(), b)
	if _, err := os.Stat(a.viewSessFile()); len(view) > 0 || err == nil {
		_ = writeFile(a.viewSessFile(), bv)
	}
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
	s := a.sessions[hashTok(tok)]
	live := s != nil && s.User == "" // terminal tylko dla administratora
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
	if !a.secondLocked(acc, code, time.Now(), false) {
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
	if s := a.sessions[h]; s == nil || s.User != "" {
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
