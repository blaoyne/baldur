package web

// Drugi składnik logowania: kod z aplikacji (Google Authenticator, Aegis, 1Password…) – TOTP wg RFC 6238
// (HMAC-SHA1, 30 s, 6 cyfr, tolerancja ±30 s), każdy kod tylko raz. Do tego 8 jednorazowych kodów zapasowych.

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"rsc.io/qr"
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

func totpCode(secret []byte, counter uint64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	m := hmac.New(sha1.New, secret)
	m.Write(msg[:])
	h := m.Sum(nil)
	o := h[len(h)-1] & 0x0f
	v := binary.BigEndian.Uint32(h[o:o+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", v%1000000)
}

// totpMatch – numer okna 30 s, w którym kod pasuje (−1, 0, +1 od teraz), albo 0 i false
func totpMatch(secret []byte, code string, now time.Time, last uint64) (uint64, bool) {
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(code) != 6 {
		return 0, false
	}
	c := uint64(now.Unix() / 30)
	for _, d := range []int64{0, -1, 1} {
		n := uint64(int64(c) + d)
		if n <= last { // ten kod (albo starszy) już raz użyto – nie wpuszczamy drugi raz
			continue
		}
		if subtle.ConstantTimeCompare([]byte(totpCode(secret, n)), []byte(code)) == 1 {
			return n, true
		}
	}
	return 0, false
}

func normRecovery(s string) string {
	return strings.ToLower(strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(s)))
}

func hashRecovery(s string) string {
	h := sha256.Sum256([]byte(normRecovery(s)))
	return hex.EncodeToString(h[:])
}

func (a *Auth) saveAccLocked() error {
	b, _ := json.MarshalIndent(a.acc, "", "  ")
	if err := os.MkdirAll(a.dir, 0o700); err != nil {
		return err
	}
	if err := writeFile(a.accFile(), b); err != nil {
		return err
	}
	if st, err := os.Stat(a.accFile()); err == nil {
		a.accMod = st.ModTime()
	}
	return nil
}

// TOTPOn – czy logowanie wymaga kodu z aplikacji
func (a *Auth) TOTPOn() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.reloadLocked()
	return a.acc != nil && a.acc.TOTP != ""
}

// checkSecond – kod z aplikacji albo kod zapasowy (zużywa go); wołane pod a.mu
func (a *Auth) checkSecondLocked(code string, now time.Time) bool {
	return a.secondLocked(code, now, true)
}

// secondLocked – once=false: kod może być ten sam co przy logowaniu (potwierdzenie w zalogowanej sesji, np. terminal)
func (a *Auth) secondLocked(code string, now time.Time, once bool) bool {
	acc := a.acc
	if acc == nil || acc.TOTP == "" {
		return true
	}
	sec, err := b32.DecodeString(acc.TOTP)
	if err != nil {
		return false
	}
	last := acc.TOTPLast
	if !once {
		last = 0
	}
	if n, ok := totpMatch(sec, code, now, last); ok {
		if n > acc.TOTPLast {
			acc.TOTPLast = n
			_ = a.saveAccLocked()
		}
		return true
	}
	if len(normRecovery(code)) >= 10 {
		h := hashRecovery(code)
		for i, r := range acc.Recovery {
			if subtle.ConstantTimeCompare([]byte(r), []byte(h)) == 1 {
				acc.Recovery = append(acc.Recovery[:i:i], acc.Recovery[i+1:]...)
				_ = a.saveAccLocked()
				return true
			}
		}
	}
	return false
}

// TOTPBegin – nowy sekret do zeskanowania (jeszcze nie włączony – dopiero po wpisaniu pierwszego kodu)
func (a *Auth) TOTPBegin(tok, host string) (map[string]any, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.acc == nil {
		return nil, errors.New("brak konta")
	}
	if _, live := a.sessions[hashTok(tok)]; !live {
		return nil, errors.New("zaloguj się ponownie")
	}
	sec := make([]byte, 20)
	if _, err := rand.Read(sec); err != nil {
		return nil, err
	}
	s := b32.EncodeToString(sec)
	a.pendingTOTP = s
	label := "Baldur (" + host + "):" + a.acc.User
	u := "otpauth://totp/" + url.PathEscape(label) + "?" + url.Values{"secret": {s}, "issuer": {"Baldur"}, "algorithm": {"SHA1"}, "digits": {"6"}, "period": {"30"}}.Encode()
	code, err := qr.Encode(u, qr.M)
	if err != nil {
		return nil, err
	}
	code.Scale = 6
	return map[string]any{"secret": s, "uri": u, "qr": "data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG())}, nil
}

// TOTPEnable – pierwszy kod z aplikacji potwierdza, że zeskanowano dobrze; zwraca kody zapasowe (pokazane raz).
// Inne urządzenia zostają wylogowane.
func (a *Auth) TOTPEnable(tok, pass, code string) ([]string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.acc == nil || a.pendingTOTP == "" {
		return nil, errors.New("najpierw zeskanuj kod QR")
	}
	if bcrypt.CompareHashAndPassword([]byte(a.acc.Hash), []byte(pass)) != nil {
		return nil, errors.New("złe hasło")
	}
	sec, _ := b32.DecodeString(a.pendingTOTP)
	n, ok := totpMatch(sec, code, time.Now(), 0)
	if !ok {
		return nil, errors.New("kod się nie zgadza – sprawdź, czy zegar w telefonie jest dokładny, i wpisz aktualny")
	}
	var plain, hashed []string
	for i := 0; i < 8; i++ {
		b := make([]byte, 6)
		_, _ = rand.Read(b)
		c := hex.EncodeToString(b)
		c = c[:4] + "-" + c[4:8] + "-" + c[8:]
		plain = append(plain, c)
		hashed = append(hashed, hashRecovery(c))
	}
	a.acc.TOTP, a.acc.TOTPLast, a.acc.Recovery, a.pendingTOTP = a.pendingTOTP, n, hashed, ""
	if err := a.saveAccLocked(); err != nil {
		return nil, err
	}
	keep := hashTok(tok)
	for h := range a.sessions {
		if h != keep {
			delete(a.sessions, h)
		}
	}
	a.dirty = true
	return plain, nil
}

// TOTPDisable – wyłączenie z przeglądarki: hasło i aktualny kod (albo zapasowy)
func (a *Auth) TOTPDisable(pass, code string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.acc == nil || a.acc.TOTP == "" {
		return nil
	}
	if bcrypt.CompareHashAndPassword([]byte(a.acc.Hash), []byte(pass)) != nil {
		return errors.New("złe hasło")
	}
	if !a.checkSecondLocked(code, time.Now()) {
		return errors.New("zły kod z aplikacji")
	}
	a.acc.TOTP, a.acc.TOTPLast, a.acc.Recovery = "", 0, nil
	return a.saveAccLocked()
}

// TOTPReset – z serwera (baldur 2fa-wylacz), gdy telefon zginął i kody zapasowe też
func (a *Auth) TOTPReset() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.acc == nil {
		return errors.New("brak konta")
	}
	a.acc.TOTP, a.acc.TOTPLast, a.acc.Recovery = "", 0, nil
	return a.saveAccLocked()
}

// TOTPInfo – stan do Ustawień
func (a *Auth) TOTPInfo() map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.acc == nil {
		return map[string]any{"on": false}
	}
	return map[string]any{"on": a.acc.TOTP != "", "recovery": len(a.acc.Recovery)}
}
