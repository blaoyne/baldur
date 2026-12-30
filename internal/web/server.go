package web

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/blaoyne/baldur/ui/i18n"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const cookieName = "baldur_sesja"

// Backend – to, czego serwer potrzebuje od reszty programu.
type Backend struct {
	Dispatch  func(method string, body []byte) (any, error)
	State     func() []byte
	Subscribe func(f func()) (cancel func())
	ReadLog   func(name string) (string, error)
	Page      func() string
	LoginPage func(lang, msg string, hasAccount, totp, totpOptional, keys bool) string
	// konto tylko do podglądu: osobny, okrojony stan i osobna, krótka lista poleceń (nil = podgląd nic nie dostaje)
	ViewState    func() []byte
	ViewDispatch func(method string, body []byte) (any, error)
	// Upload – paczka z nową wersją (może być nil: wtedy brak samoaktualizacji)
	Upload func(r io.Reader, name string) (any, error)
	// Put – kawałek pliku wgrywanego na maszynę
	Put func(id string, from int64, b []byte) error
	// Asset – pliki strony jako aplikacji na telefonie (ikony, manifest, service worker)
	Asset func(name string) (data []byte, ctype string, ok bool)
	// OnTerm – otwarto terminal (dziennik, powiadomienie)
	OnTerm func(title, ip string)
}

const maxUpload = 150 << 20

type Server struct {
	termMu  sync.Mutex
	terms   map[string]string // numer terminala → skrót tokenu sesji, która go otworzyła
	auth    *Auth
	be      Backend
	proxy   string // IP Nginx Proxy Managera – tylko od niego wierzymy nagłówkom X-Real-IP / X-Forwarded-*
	NoAuth  bool   // tryb -dev (podgląd lokalny)
	DevRole string // rola w trybie -dev ("" = administrator)
	lan     speedLAN
}

func New(auth *Auth, be Backend, proxyIP string) *Server {
	return &Server{auth: auth, be: be, proxy: strings.TrimSpace(proxyIP), terms: map[string]string{}, lan: speedLAN{tok: map[string]time.Time{}}}
}

// SetUpload – włącza przyjmowanie paczek z nową wersją.
func (s *Server) SetUpload(f func(r io.Reader, name string) (any, error)) { s.be.Upload = f }

func (s *Server) fromProxy(r *http.Request) bool {
	h, _, _ := net.SplitHostPort(r.RemoteAddr)
	return s.proxy != "" && h == s.proxy
}

func (s *Server) clientIP(r *http.Request) string {
	h, _, _ := net.SplitHostPort(r.RemoteAddr)
	if s.fromProxy(r) {
		if x := strings.TrimSpace(r.Header.Get("X-Real-IP")); x != "" {
			return x
		}
		if x := r.Header.Get("X-Forwarded-For"); x != "" {
			parts := strings.Split(x, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}
	return h
}

func (s *Server) https(r *http.Request) bool {
	return r.TLS != nil || (s.fromProxy(r) && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"))
}

func (s *Server) token(r *http.Request) string {
	if c, err := r.Cookie(cookieName); err == nil {
		return c.Value
	}
	return ""
}

func (s *Server) authed(r *http.Request) bool {
	return s.NoAuth || s.auth.Check(s.token(r), s.clientIP(r))
}

// role – RoleAdmin, RoleViewer albo "" (niezalogowany)
func (s *Server) role(r *http.Request) string {
	if s.NoAuth {
		if s.DevRole != "" {
			return s.DevRole
		}
		return RoleAdmin
	}
	return s.auth.Role(s.token(r))
}

func (s *Server) admin(r *http.Request) bool { return s.authed(r) && s.role(r) == RoleAdmin }

var errView = errors.New("to konto ma tylko podgląd")

func secHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self' https://api.open-meteo.com; frame-ancestors 'none'; form-action 'self'")
	h.Set("Cache-Control", "no-store")
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if lanCORS(w, r) {
			return
		}
		io.WriteString(w, "ok\n")
	})
	mux.HandleFunc("/login", s.login)
	mux.HandleFunc("/login/klucz", s.keyLogin)
	mux.HandleFunc("/logout", s.logout)
	mux.HandleFunc("/events", s.events)
	mux.HandleFunc("/api/", s.api)
	mux.HandleFunc("/log/", s.logFile)
	mux.HandleFunc("/upload", s.upload)
	mux.HandleFunc("/put", s.put)
	for _, n := range []string{"/manifest.webmanifest", "/icon-192.png", "/icon-512.png", "/apple-touch-icon.png", "/favicon.png", "/sw.js"} {
		mux.HandleFunc(n, s.asset)
	}
	mux.HandleFunc("/fonts/", s.asset)
	mux.HandleFunc("/speed/down", s.speedDown)
	mux.HandleFunc("/speed/up", s.speedUp)

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		secHeaders(w)
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		if !s.authed(r) {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		if lb := s.lan.base(); lb != "" && s.role(r) == RoleAdmin {
			// pomiar „Ten komputer ↔ Baldur” pyta prosto adres kontenera w sieci domowej
			w.Header().Set("Content-Security-Policy", strings.Replace(w.Header().Get("Content-Security-Policy"), "connect-src 'self'", "connect-src 'self' "+lb, 1))
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, s.be.Page())
	})
	return mux
}

// loginLang – wybór zapamiętany przez stronę (ciasteczko), a bez niego język przeglądarki
func loginLang(r *http.Request) string {
	if c, err := r.Cookie("baldur-jezyk"); err == nil && i18n.Valid(c.Value) {
		return c.Value
	}
	return i18n.FromHeader(r.Header.Get("Accept-Language"))
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	secHeaders(w)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Method != http.MethodPost {
		msg := map[string]string{"zle": "Zły login albo hasło.", "kod": "Zły kod z aplikacji (albo już użyty – poczekaj na następny).", "blokada": "Za dużo prób – spróbuj za kilkanaście minut."}[r.URL.Query().Get("b")]
		io.WriteString(w, s.be.LoginPage(loginLang(r), msg, s.auth.HasAccount(), s.auth.TOTPOn(), s.auth.TOTPOptional(), s.hasKeys(r)))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "zły formularz", http.StatusBadRequest)
		return
	}
	tok, err := s.auth.Login(r.PostForm.Get("user"), r.PostForm.Get("pass"), r.PostForm.Get("code"), s.clientIP(r), r.UserAgent())
	if err != nil {
		time.Sleep(700 * time.Millisecond) // spowalnia zgadywanie
		b := "zle"
		if err == ErrLocked {
			b = "blokada"
		} else if err == ErrCode {
			b = "kod"
		}
		http.Redirect(w, r, "/login?b="+b, http.StatusSeeOther)
		return
	}
	s.setCookie(w, r, tok)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) setCookie(w http.ResponseWriter, r *http.Request, tok string) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: tok, Path: "/", HttpOnly: true, Secure: s.https(r),
		SameSite: http.SameSiteStrictMode, MaxAge: sessionDays * 86400})
}

func (s *Server) hasKeys(r *http.Request) bool {
	st, err := s.site(r)
	return err == nil && s.auth.KeysOn(st.rp)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.Header.Get("X-Baldur") != "1" {
		http.Error(w, "zabronione", http.StatusForbidden)
		return
	}
	s.auth.Logout(s.token(r))
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.https(r), SameSite: http.SameSiteStrictMode})
	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) api(w http.ResponseWriter, r *http.Request) {
	secHeaders(w)
	if !s.authed(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "zaloguj się ponownie", "login": "1"})
		return
	}
	// nagłówek, którego obca strona nie dośle bez zgody CORS – ochrona przed CSRF
	if r.Method != http.MethodPost || r.Header.Get("X-Baldur") != "1" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "zabronione"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	b, _ := io.ReadAll(r.Body)
	method := strings.TrimPrefix(r.URL.Path, "/api/")
	// dalej tylko administrator; podgląd ma własną listę i nic poza nią
	if role := s.role(r); role != RoleAdmin {
		s.viewAPI(w, r, role, method, b)
		return
	}
	s.adminAPI(w, r, method, b)
}

// viewAPI – wszystko, co wolno kontu tylko do podglądu. Lista jest zamknięta: czego tu nie ma (ani w ViewDispatch), to odmowa.
func (s *Server) viewAPI(w http.ResponseWriter, r *http.Request, role, method string, b []byte) {
	var res any
	var err error
	switch {
	case role != RoleViewer:
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "zaloguj się ponownie", "login": "1"})
		return
	case method == "sessions" || method == "revoke" || method == "changePassword" ||
		method == "keyList" || method == "keyBegin" || method == "keyAdd" || method == "keyDelete" ||
		method == "totpInfo" || method == "totpBegin" || method == "totpEnable" || method == "totpDisable":
		res, err = s.ownAccount(r, method, b)
	case method == "speedLAN":
		res = s.lan.list()
	case s.be.ViewDispatch != nil:
		res, err = s.be.ViewDispatch(method, b)
	default:
		err = ErrNotAllowed
	}
	if errors.Is(err, ErrNotAllowed) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": errView.Error()})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": res})
}

// ErrNotAllowed – polecenie spoza listy konta tylko do podglądu
var ErrNotAllowed = errors.New("not allowed")

// ownAccount – sprawy własnego konta, takie same dla obu ról
func (s *Server) ownAccount(r *http.Request, method string, b []byte) (res any, err error) {
	switch method {
	case "keyList", "keyBegin", "keyAdd", "keyDelete":
		return s.keyAPI(r, method, b)
	case "sessions":
		list := s.auth.Sessions(s.token(r))
		ips := make([]string, 0, len(list))
		for _, x := range list {
			ips = append(ips, x["ip"].(string))
		}
		names := hostNames(ips)
		for _, x := range list {
			x["host"] = names[x["ip"].(string)]
		}
		res = list
	case "revoke":
		var a struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(b, &a)
		s.auth.Revoke(a.ID, s.token(r))
	case "changePassword":
		var a struct {
			Old string `json:"old"`
			New string `json:"new"`
		}
		_ = json.Unmarshal(b, &a)
		err = s.auth.ChangePassword(a.Old, a.New, s.token(r))
	case "totpInfo":
		res = s.auth.TOTPInfo(s.token(r))
	case "totpBegin":
		res, err = s.auth.TOTPBegin(s.token(r), r.Host)
	case "totpEnable", "totpDisable":
		var a struct {
			Password string `json:"password"`
			Code     string `json:"code"`
		}
		_ = json.Unmarshal(b, &a)
		if l := s.auth.Locked(s.clientIP(r)); l > 0 {
			return nil, ErrLocked
		}
		if method == "totpEnable" {
			res, err = s.auth.TOTPEnable(s.token(r), a.Password, a.Code)
		} else {
			err = s.auth.TOTPDisable(s.token(r), a.Password, a.Code)
		}
	}
	return res, err
}

func (s *Server) adminAPI(w http.ResponseWriter, r *http.Request, method string, b []byte) {
	var res any
	var err error
	switch method {
	case "sessions", "revoke", "changePassword", "totpInfo", "totpBegin", "totpEnable", "totpDisable", "keyList", "keyBegin", "keyAdd", "keyDelete":
		res, err = s.ownAccount(r, method, b)
	case "viewers":
		res = s.auth.Viewers()
	case "viewerAdd", "viewerPassword", "viewerDelete", "viewerTotpOff":
		var a struct {
			User     string `json:"user"`
			Password string `json:"password"`
		}
		_ = json.Unmarshal(b, &a)
		switch method {
		case "viewerAdd":
			err = s.auth.AddViewer(a.User, a.Password)
		case "viewerPassword":
			err = s.auth.SetViewerPassword(a.User, a.Password)
		case "viewerDelete":
			err = s.auth.DeleteViewer(a.User)
		case "viewerTotpOff":
			err = s.auth.ViewerTOTPOff(a.User)
		}
		if err == nil {
			res = s.auth.Viewers()
		}
	case "elevate":
		var a struct {
			Password string `json:"password"`
			Code     string `json:"code"`
		}
		_ = json.Unmarshal(b, &a)
		if s.NoAuth {
			break
		}
		err = s.auth.Elevate(s.token(r), a.Password, a.Code, s.clientIP(r))
	case "keyElevate":
		if !s.NoAuth {
			res, err = s.keyElevate(r, b)
		}
	case "speedToken":
		var t, u string
		t, u, err = s.lan.newToken()
		if err == nil {
			res = map[string]string{"token": t, "base": u}
		}
	case "speedLAN":
		res = s.lan.list()
	case "speedLANSave":
		err = s.lan.save(b)
	case "termOpen":
		// terminal = root na wszystkim: świeże hasło (15 min) i sesja przypięta do tego urządzenia
		if !s.NoAuth && !s.auth.Elevated(s.token(r)) {
			writeJSON(w, http.StatusOK, map[string]string{"error": "potwierdź hasło", "elevate": "1"})
			return
		}
		res, err = s.be.Dispatch(method, b)
		if m, ok := res.(map[string]any); ok && err == nil {
			id, _ := m["id"].(string)
			s.termMu.Lock()
			s.terms[id] = Owner(s.token(r))
			s.termMu.Unlock()
			if s.be.OnTerm != nil {
				t, _ := m["title"].(string)
				go s.be.OnTerm(t, s.clientIP(r))
			}
		}
	case "dlogOpen":
		// logi kontenera: bez świeżego hasła, ale też przypięte do urządzenia, które je otworzyło
		res, err = s.be.Dispatch(method, b)
		if m, ok := res.(map[string]any); ok && err == nil {
			id, _ := m["id"].(string)
			s.termMu.Lock()
			s.terms[id] = Owner(s.token(r))
			s.termMu.Unlock()
		}
	case "putStart", "stackRead", "stackCheck", "stackApply", "stackRestore", "stackRename": // hasła z .env i pliki z prawami roota
		if !s.NoAuth && !s.auth.Elevated(s.token(r)) {
			writeJSON(w, http.StatusOK, map[string]string{"error": "potwierdź hasło", "elevate": "1"})
			return
		}
		res, err = s.be.Dispatch(method, b)
	case "termRead", "termWrite", "termResize", "termClose", "dlogRead", "dlogClose":
		var a struct {
			TID string `json:"tid"`
		}
		_ = json.Unmarshal(b, &a)
		s.termMu.Lock()
		own, known := s.terms[a.TID]
		if method == "termClose" || method == "dlogClose" {
			delete(s.terms, a.TID)
		}
		s.termMu.Unlock()
		if !s.NoAuth && (!known || own != Owner(s.token(r))) {
			if method == "dlogRead" || method == "dlogClose" {
				res = map[string]any{"gone": true, "end": true, "next": 0, "lines": []any{}}
				break
			}
			if method == "termRead" {
				res = map[string]any{"end": true, "why": "ten terminal otwarto na innym urządzeniu", "next": 0}
				break
			}
			err = errors.New("ten terminal otwarto na innym urządzeniu")
			break
		}
		res, err = s.be.Dispatch(method, b)
	default:
		res, err = s.be.Dispatch(method, b)
	}
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": res})
}

// events – stan na żywo (SSE). Pierwszy stan od razu, potem po każdej zmianie; ping co 25 s, żeby proxy nie zamknęło.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	if !s.authed(r) {
		http.Error(w, "zaloguj się", http.StatusUnauthorized)
		return
	}
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "brak strumienia", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no") // nginx (NPM) – bez buforowania
	ch := make(chan struct{}, 1)
	cancel := s.be.Subscribe(func() {
		select {
		case ch <- struct{}{}:
		default:
		}
	})
	defer cancel()
	role := s.role(r)
	state := s.be.State
	if role != RoleAdmin {
		if state = s.be.ViewState; role != RoleViewer || state == nil {
			http.Error(w, errView.Error(), http.StatusForbidden)
			return
		}
	}
	send := func() bool {
		if s.role(r) != role { // wylogowane albo usunięte konto nie ogląda dalej w otwartej karcie
			return false
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", state()); err != nil {
			return false
		}
		fl.Flush()
		return true
	}
	if !send() {
		return
	}
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ch:
			if !send() {
				return
			}
		case <-ping.C:
			if s.role(r) != role {
				return
			}
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
				return
			}
			fl.Flush()
		}
	}
}

// asset – publiczne (ikony i manifest pobierane są bez ciasteczka), nic poufnego
func (s *Server) asset(w http.ResponseWriter, r *http.Request) {
	if s.be.Asset == nil {
		http.NotFound(w, r)
		return
	}
	b, ct, ok := s.be.Asset(strings.TrimPrefix(r.URL.Path, "/"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", ct)
	if strings.HasSuffix(r.URL.Path, ".js") {
		w.Header().Set("Cache-Control", "no-cache")
	} else if strings.HasSuffix(r.URL.Path, ".woff2") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=86400")
	}
	w.Write(b)
}

// upload – paczka baldur-server-*.tar.gz (samoaktualizacja). Ciało to sam plik.
func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	secHeaders(w)
	if !s.authed(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "zaloguj się ponownie", "login": "1"})
		return
	}
	if !s.admin(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": errView.Error()})
		return
	}
	if r.Method != http.MethodPost || r.Header.Get("X-Baldur") != "1" {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "zabronione"})
		return
	}
	if s.be.Upload == nil {
		writeJSON(w, http.StatusOK, map[string]string{"error": "ta wersja Baldura nie aktualizuje się sama"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	name := r.Header.Get("X-Name")
	if len(name) > 120 {
		name = name[:120]
	}
	res, err := s.be.Upload(r.Body, name)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": res})
}

// put – kawałek pliku na wybraną maszynę. Zapis jako root to tyle samo co terminal, więc też wymaga świeżo podanego hasła.
func (s *Server) put(w http.ResponseWriter, r *http.Request) {
	secHeaders(w)
	if !s.authed(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "zaloguj się ponownie", "login": "1"})
		return
	}
	if !s.admin(r) || r.Method != http.MethodPost || r.Header.Get("X-Baldur") != "1" || s.be.Put == nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "zabronione"})
		return
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<20))
	from, err2 := strconv.ParseInt(r.Header.Get("X-From"), 10, 64)
	if err != nil || err2 != nil {
		writeJSON(w, http.StatusOK, map[string]string{"error": "nie udało się odebrać kawałka pliku"})
		return
	}
	if err := s.be.Put(r.Header.Get("X-Id"), from, b); err != nil {
		writeJSON(w, http.StatusOK, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"result": true})
}

func (s *Server) logFile(w http.ResponseWriter, r *http.Request) {
	secHeaders(w)
	if !s.authed(r) {
		http.Error(w, "zaloguj się", http.StatusUnauthorized)
		return
	}
	if !s.admin(r) {
		http.Error(w, errView.Error(), http.StatusForbidden)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/log/")
	t, err := s.be.ReadLog(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+strings.ReplaceAll(name, `"`, "")+`"`)
	io.WriteString(w, t)
}

// ---------------------------------------------------------------- test przepustowości przeglądarka ↔ Baldur

var speedSem = make(chan struct{}, 8)

var speedBuf = func() []byte {
	b := make([]byte, 1<<20)
	_, _ = rand.Read(b) // losowe – kompresja po drodze (NPM) nie zawyży wyniku
	return b
}()

// speedDown – strumień losowych bajtów, aż przeglądarka przerwie (najwyżej 15 s)
func (s *Server) speedDown(w http.ResponseWriter, r *http.Request) {
	secHeaders(w)
	if lanCORS(w, r) {
		return
	}
	if !s.admin(r) && !s.speedTicket(r) {
		http.Error(w, "zaloguj się", http.StatusUnauthorized)
		return
	}
	// najwyżej 8 strumieni naraz – pomiar używa 4; więcej to pomyłka albo ktoś zapycha łącze
	select {
	case speedSem <- struct{}{}:
		defer func() { <-speedSem }()
	default:
		http.Error(w, "za dużo pomiarów naraz", http.StatusTooManyRequests)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	end := time.Now().Add(15 * time.Second)
	for time.Now().Before(end) {
		if _, err := w.Write(speedBuf); err != nil {
			return
		}
	}
}

// speedUp – przyjmuje i wyrzuca ciało (najwyżej 1 GB), oddaje liczbę bajtów
func (s *Server) speedUp(w http.ResponseWriter, r *http.Request) {
	secHeaders(w)
	if lanCORS(w, r) {
		return
	}
	if !(s.admin(r) && r.Header.Get("X-Baldur") == "1" || s.speedTicket(r)) || r.Method != http.MethodPost {
		http.Error(w, "zabronione", http.StatusForbidden)
		return
	}
	select {
	case speedSem <- struct{}{}:
		defer func() { <-speedSem }()
	default:
		http.Error(w, "za dużo pomiarów naraz", http.StatusTooManyRequests)
		return
	}
	n, _ := io.Copy(io.Discard, io.LimitReader(r.Body, 1<<30))
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprintf(w, "%d", n)
}
