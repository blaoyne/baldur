package web

// Klucze dostępu (WebAuthn): logowanie odciskiem, twarzą albo PIN-em urządzenia zamiast hasła i kodu z aplikacji.
// Baldur trzyma tylko klucz publiczny. Zawsze wymagane jest potwierdzenie osoby (flaga UV), więc jeden gest
// to dwa składniki: urządzenie i człowiek. Klucz działa wyłącznie pod adresem, pod którym go dodano (HTTPS).

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/blaoyne/baldur/ui/i18n"
	"golang.org/x/crypto/bcrypt"
)

// PassKey – jedno urządzenie
type PassKey struct {
	ID      string `json:"id"`  // base64url
	Pub     string `json:"pub"` // SPKI, base64url
	RP      string `json:"rp"`  // domena, pod którą dodano
	Name    string `json:"name"`
	Created int64  `json:"created"`
	Used    int64  `json:"used,omitempty"`
	Count   uint32 `json:"count,omitempty"`
}

const maxKeys = 20

type challenge struct {
	kind string // reg, login, elev
	tok  string // skrót tokenu sesji (reg, elev)
	till time.Time
}

var (
	errKey    = errors.New("tym kluczem nie da się zalogować")
	errNoTLS  = errors.New("logowanie odciskiem działa tylko przez HTTPS i pod nazwą domeny, nie po adresie IP")
	errKeyBad = errors.New("przeglądarka przysłała nieprawidłową odpowiedź")
)

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }
func unb64(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
}

// newChallenge – jednorazowe wyzwanie, ważne 5 minut
func (a *Auth) newChallenge(kind, tok string) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := time.Now()
	for k, c := range a.chal {
		if now.After(c.till) {
			delete(a.chal, k)
		}
	}
	if len(a.chal) >= 1000 { // ktoś zalewa stronę logowania – stare wyzwania logowania przepadają, reszta zostaje
		for k, c := range a.chal {
			if c.kind == "login" {
				delete(a.chal, k)
			}
		}
	}
	s := b64(b)
	a.chal[s] = challenge{kind: kind, tok: tok, till: now.Add(5 * time.Minute)}
	return s, nil
}

func (a *Auth) takeChallenge(s, kind, tok string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, ok := a.chal[s]
	delete(a.chal, s)
	return ok && c.kind == kind && c.tok == tok && time.Now().Before(c.till)
}

// site – adres, pod którym widzi nas przeglądarka
type site struct{ scheme, rp string }

// same – ta sama domena i HTTPS; portu nie porównujemy, bo proxy zwykle go nie podaje
func (st site) same(origin string) bool {
	u, err := url.Parse(origin)
	return err == nil && u.Scheme == st.scheme && strings.EqualFold(u.Hostname(), st.rp)
}

func (s *Server) site(r *http.Request) (site, error) {
	host := r.Host
	h := host
	if x, _, err := net.SplitHostPort(host); err == nil {
		h = x
	}
	h = strings.ToLower(h)
	if net.ParseIP(strings.Trim(h, "[]")) != nil || h == "" {
		return site{}, errNoTLS
	}
	scheme := "https"
	if !s.https(r) {
		if h != "localhost" {
			return site{}, errNoTLS
		}
		scheme = "http"
	}
	return site{scheme: scheme, rp: h}, nil
}

type keyReply struct {
	ID     string `json:"id"`
	Client string `json:"client"`
	Auth   string `json:"auth"`
	Sig    string `json:"sig"`
	Pub    string `json:"pub"`
	Name   string `json:"name"`
}

// verifyClient – wspólna część: właściwe działanie, wyzwanie i strona; oddaje dane uwierzytelniacza
func (a *Auth) verifyClient(p keyReply, typ, kind, tok string, st site) (authData, client []byte, err error) {
	client, err = unb64(p.Client)
	if err != nil {
		return nil, nil, errKeyBad
	}
	var c struct {
		Type      string `json:"type"`
		Challenge string `json:"challenge"`
		Origin    string `json:"origin"`
		Cross     bool   `json:"crossOrigin"`
	}
	if json.Unmarshal(client, &c) != nil || c.Type != typ || c.Cross || !st.same(c.Origin) {
		return nil, nil, errKeyBad
	}
	if !a.takeChallenge(strings.TrimRight(c.Challenge, "="), kind, tok) {
		return nil, nil, errors.New("minął czas na potwierdzenie – spróbuj jeszcze raz")
	}
	authData, err = unb64(p.Auth)
	rp := sha256.Sum256([]byte(st.rp))
	if err != nil || len(authData) < 37 || subtle.ConstantTimeCompare(authData[:32], rp[:]) != 1 {
		return nil, nil, errKeyBad
	}
	if f := authData[32]; f&1 == 0 || f&4 == 0 { // UP – dotknięcie, UV – sprawdzona osoba
		return nil, nil, errors.New("urządzenie nie potwierdziło, kim jesteś (odcisk, twarz albo PIN)")
	}
	return authData, client, nil
}

func parsePub(s string) (any, error) {
	b, err := unb64(s)
	if err != nil {
		return nil, errKeyBad
	}
	k, err := x509.ParsePKIXPublicKey(b)
	if err != nil {
		return nil, errKeyBad
	}
	switch x := k.(type) {
	case *ecdsa.PublicKey:
		if x.Curve.Params().BitSize == 256 {
			return k, nil
		}
	case *rsa.PublicKey:
		if x.N.BitLen() >= 2048 && x.N.BitLen() <= 8192 {
			return k, nil
		}
	case ed25519.PublicKey:
		return k, nil
	}
	return nil, errors.New("ten rodzaj klucza nie jest obsługiwany")
}

func checkSig(pub any, msg, sig []byte) bool {
	h := sha256.Sum256(msg)
	switch k := pub.(type) {
	case *ecdsa.PublicKey:
		return ecdsa.VerifyASN1(k, h[:], sig)
	case *rsa.PublicKey:
		return rsa.VerifyPKCS1v15(k, crypto.SHA256, h[:], sig) == nil
	case ed25519.PublicKey:
		return ed25519.Verify(k, msg, sig)
	}
	return false
}

// KeysOn – czy pod tą domeną ktoś loguje się kluczem (strona logowania pokazuje wtedy przycisk)
func (a *Auth) KeysOn(rp string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.reloadLocked()
	has := func(acc *account) bool {
		if acc != nil {
			for _, k := range acc.Keys {
				if k.RP == rp {
					return true
				}
			}
		}
		return false
	}
	if has(a.acc) {
		return true
	}
	for _, v := range a.viewers {
		if has(v) {
			return true
		}
	}
	return false
}

// Keys – lista do Ustawień
func (a *Auth) Keys(tok, rp string) []map[string]any {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := []map[string]any{}
	if _, acc := a.byTokLocked(tok); acc != nil {
		for _, k := range acc.Keys {
			out = append(out, map[string]any{"id": k.ID, "name": k.Name, "created": k.Created, "used": k.Used, "rp": k.RP, "here": k.RP == rp})
		}
	}
	return out
}

// KeyBegin – dodanie urządzenia: hasło (i kod z aplikacji, gdy włączony), potem wyzwanie dla przeglądarki
func (a *Auth) KeyBegin(tok, pass, code, ip string, st site) (map[string]any, error) {
	a.mu.Lock()
	a.reloadLocked()
	if a.lockedLocked(ip, time.Now()) > 0 {
		a.mu.Unlock()
		return nil, ErrLocked
	}
	_, acc := a.byTokLocked(tok)
	a.mu.Unlock()
	if acc == nil {
		return nil, errors.New("zaloguj się ponownie")
	}
	if bcrypt.CompareHashAndPassword([]byte(acc.Hash), []byte(pass)) != nil {
		time.Sleep(700 * time.Millisecond)
		a.mu.Lock()
		a.fails[ip] = append(a.fails[ip], time.Now())
		a.mu.Unlock()
		return nil, errors.New("złe hasło")
	}
	a.mu.Lock()
	if _, now := a.byTokLocked(tok); now != acc { // hasło zmieniono w tej chwili
		a.mu.Unlock()
		return nil, errors.New("zaloguj się ponownie")
	}
	if !a.secondLocked(acc, code, time.Now(), false) {
		a.fails[ip] = append(a.fails[ip], time.Now())
		a.mu.Unlock()
		return nil, ErrCode
	}
	if len(acc.Keys) >= maxKeys {
		a.mu.Unlock()
		return nil, errors.New("za dużo urządzeń – usuń któreś z listy")
	}
	if acc.Handle == "" {
		b := make([]byte, 16)
		_, _ = rand.Read(b)
		acc.Handle = hex.EncodeToString(b)
		if err := a.saveLocked(acc); err != nil {
			a.mu.Unlock()
			return nil, err
		}
	}
	skip := []string{}
	for _, k := range acc.Keys {
		if k.RP == st.rp {
			skip = append(skip, k.ID)
		}
	}
	user, handle := acc.User, acc.Handle
	a.mu.Unlock()
	c, err := a.newChallenge("reg", hashTok(tok))
	if err != nil {
		return nil, err
	}
	return map[string]any{"challenge": c, "rp": st.rp, "user": user, "handle": b64([]byte(handle)), "skip": skip}, nil
}

// KeyAdd – odpowiedź przeglądarki po utworzeniu klucza. Bez atestacji: nie obchodzi nas marka czytnika.
func (a *Auth) KeyAdd(tok string, p keyReply, st site) error {
	ad, _, err := a.verifyClient(p, "webauthn.create", "reg", hashTok(tok), st)
	if err != nil {
		return err
	}
	id, err := unb64(p.ID)
	// dane klucza: 16 bajtów AAGUID, 2 bajty długości, numer klucza
	if err != nil || len(id) < 16 || len(id) > 1023 || ad[32]&0x40 == 0 || len(ad) < 55+len(id) ||
		int(binary.BigEndian.Uint16(ad[53:55])) != len(id) || !bytes.Equal(ad[55:55+len(id)], id) {
		return errKeyBad
	}
	if _, err := parsePub(p.Pub); err != nil {
		return err
	}
	name := strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 32 {
			return -1
		}
		return r
	}, p.Name))
	if r := []rune(name); len(r) > 60 {
		name = string(r[:60])
	}
	if name == "" {
		name = "urządzenie"
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	_, acc := a.byTokLocked(tok)
	if acc == nil {
		return errors.New("zaloguj się ponownie")
	}
	key := b64(id)
	if x, _, _ := a.findKeyLocked(key); x != nil {
		return errors.New("to urządzenie jest już na liście")
	}
	old := acc.Keys
	acc.Keys = append(append([]*PassKey{}, old...), &PassKey{ID: key, Pub: strings.TrimRight(p.Pub, "="), RP: st.rp, Name: name, Created: time.Now().Unix(), Count: binary.BigEndian.Uint32(ad[33:37])})
	if err := a.saveLocked(acc); err != nil {
		acc.Keys = old
		return err
	}
	log.Print("accounts: passkey added")
	return nil
}

func (a *Auth) KeyDelete(tok, id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, acc := a.byTokLocked(tok)
	if acc == nil {
		return errors.New("zaloguj się ponownie")
	}
	left := []*PassKey{}
	for _, k := range acc.Keys {
		if k.ID != id {
			left = append(left, k)
		}
	}
	if len(left) == len(acc.Keys) {
		return errors.New("nie ma takiego urządzenia")
	}
	acc.Keys = left
	log.Print("accounts: passkey removed")
	return a.saveLocked(acc)
}

func (a *Auth) findKeyLocked(id string) (*PassKey, *account, string) {
	if a.acc != nil {
		for _, k := range a.acc.Keys {
			if k.ID == id {
				return k, a.acc, ""
			}
		}
	}
	for u, v := range a.viewers {
		for _, k := range v.Keys {
			if k.ID == id {
				return k, v, u
			}
		}
	}
	return nil, nil, ""
}

// useKey – sprawdza podpis; zwraca konto ("" = administrator)
func (a *Auth) useKey(p keyReply, kind, tok string, st site) (string, error) {
	ad, client, err := a.verifyClient(p, "webauthn.get", kind, tok, st)
	if err != nil {
		return "", err
	}
	sig, err := unb64(p.Sig)
	if err != nil {
		return "", errKeyBad
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.reloadLocked()
	k, acc, user := a.findKeyLocked(strings.TrimRight(p.ID, "="))
	if k == nil || k.RP != st.rp {
		return "", errKey
	}
	pub, err := parsePub(k.Pub)
	if err != nil {
		return "", errKey
	}
	ch := sha256.Sum256(client)
	if !checkSig(pub, append(append([]byte{}, ad...), ch[:]...), sig) {
		return "", errKey
	}
	n := binary.BigEndian.Uint32(ad[33:37])
	if k.Count > 0 && n <= k.Count { // licznik się cofnął: ktoś mógł skopiować klucz
		log.Print("accounts: passkey counter went back, refused")
		return "", errKey
	}
	k.Count, k.Used = n, time.Now().Unix()
	if err := a.saveLocked(acc); err != nil {
		return "", err
	}
	return user, nil
}

// LoginKey – nowa sesja po odcisku; bez hasła i bez kodu z aplikacji
func (a *Auth) LoginKey(p keyReply, st site, ip, agent string) (string, error) {
	user, err := a.useKey(p, "login", "", st)
	if err != nil {
		return "", err
	}
	a.mu.Lock()
	if user != "" && a.viewers[user] == nil {
		a.mu.Unlock()
		return "", errKey
	}
	tok, err := a.newSessionLocked(user, ip, agent)
	a.mu.Unlock()
	if err == nil {
		a.flush()
	}
	return tok, err
}

// ElevateKey – odcisk zamiast hasła przed terminalem i wgrywaniem plików
func (a *Auth) ElevateKey(tok string, p keyReply, st site) error {
	user, err := a.useKey(p, "elev", hashTok(tok), st)
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	h := hashTok(tok)
	if s := a.sessions[h]; s == nil || s.User != "" || user != "" {
		return errKey
	}
	a.elev[h] = time.Now().Add(ElevateFor)
	return nil
}

// keyLogin – POST /login/klucz: puste = wyzwanie, z odpowiedzią = logowanie
func (s *Server) keyLogin(w http.ResponseWriter, r *http.Request) {
	secHeaders(w)
	if r.Method != http.MethodPost || r.Header.Get("X-Baldur") != "1" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "zabronione"})
		return
	}
	st, err := s.site(r)
	var p keyReply
	if err == nil {
		r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
		if e := json.NewDecoder(r.Body).Decode(&p); e != nil {
			err = errKeyBad
		}
	}
	if err == nil && p.ID == "" {
		var c string
		if c, err = s.auth.newChallenge("login", ""); err == nil {
			writeJSON(w, http.StatusOK, map[string]any{"result": map[string]string{"challenge": c, "rp": st.rp}})
			return
		}
	}
	var tok string
	if err == nil {
		tok, err = s.auth.LoginKey(p, st, s.clientIP(r), r.UserAgent())
	}
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]string{"error": i18n.T(loginLang(r), err.Error())})
		return
	}
	s.setCookie(w, r, tok)
	writeJSON(w, http.StatusOK, map[string]any{"result": true})
}

// keyAPI – sprawy kluczy zalogowanego konta (obie role)
func (s *Server) keyAPI(r *http.Request, method string, b []byte) (any, error) {
	tok := s.token(r)
	st, err := s.site(r)
	switch method {
	case "keyList":
		why := ""
		if err != nil {
			why = err.Error()
		}
		return map[string]any{"keys": s.auth.Keys(tok, st.rp), "why": why}, nil
	case "keyDelete":
		var p keyReply
		_ = json.Unmarshal(b, &p)
		return nil, s.auth.KeyDelete(tok, p.ID)
	}
	if err != nil {
		return nil, err
	}
	switch method {
	case "keyBegin":
		var p struct {
			Password string `json:"password"`
			Code     string `json:"code"`
		}
		_ = json.Unmarshal(b, &p)
		return s.auth.KeyBegin(tok, p.Password, p.Code, s.clientIP(r), st)
	case "keyAdd":
		var p keyReply
		if json.Unmarshal(b, &p) != nil {
			return nil, errKeyBad
		}
		return nil, s.auth.KeyAdd(tok, p, st)
	}
	return nil, errors.New("nieznane działanie")
}

// keyElevate – administrator: wyzwanie (bez id) albo potwierdzenie
func (s *Server) keyElevate(r *http.Request, b []byte) (any, error) {
	st, err := s.site(r)
	if err != nil {
		return nil, err
	}
	var p keyReply
	_ = json.Unmarshal(b, &p)
	tok := s.token(r)
	if p.ID != "" {
		return nil, s.auth.ElevateKey(tok, p, st)
	}
	ids := []string{}
	for _, k := range s.auth.Keys(tok, st.rp) {
		if k["here"] == true {
			ids = append(ids, k["id"].(string))
		}
	}
	if len(ids) == 0 {
		return nil, errors.New("to konto nie ma jeszcze żadnego urządzenia na tej stronie")
	}
	c, err := s.auth.newChallenge("elev", hashTok(tok))
	return map[string]any{"challenge": c, "rp": st.rp, "ids": ids}, err
}
