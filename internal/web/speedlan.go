package web

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"sync"
	"time"
)

// Pomiar „komputer ↔ Baldur bez NPM”: strona (HTTPS przez NPM) pyta prosto http://IP-kontenera:port.
// Przeglądarki z dostępem do sieci lokalnej (Chrome/Brave – zapytają o zgodę) na to pozwalają; zapytania
// idą bez ciasteczka, z jednorazowym biletem (3 min), który pozwala tylko pobierać losowe dane i wysyłać
// do kosza. Wynik zapisuje strona zwykłym wywołaniem API.

type speedLAN struct {
	mu   sync.Mutex
	tok  map[string]time.Time
	res  []json.RawMessage
	load bool
	File string // gdzie trzymać wyniki (puste = tylko w pamięci)
	Port string // port, na którym słucha Baldur
	IP   string // adres w sieci domowej (puste = pierwszy prywatny IPv4)
}

func lanIP() string {
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok {
			if ip := n.IP.To4(); ip != nil && !ip.IsLoopback() && ip.IsPrivate() {
				return ip.String()
			}
		}
	}
	return ""
}

// base – http://IP:port Baldura w sieci domowej ("" gdy nieznany)
func (l *speedLAN) base() string {
	ip := l.IP
	if ip == "" {
		ip = lanIP()
	}
	if ip == "" || l.Port == "" {
		return ""
	}
	return "http://" + ip + ":" + l.Port
}

func (l *speedLAN) newToken() (string, string, error) {
	b0 := l.base()
	if b0 == "" {
		return "", "", errors.New("nie znam adresu Baldura w sieci domowej")
	}
	b := make([]byte, 16)
	rand.Read(b)
	t := hex.EncodeToString(b)
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	for k, v := range l.tok {
		if now.After(v) {
			delete(l.tok, k)
		}
	}
	l.tok[t] = now.Add(3 * time.Minute)
	return t, b0, nil
}

func (l *speedLAN) valid(t string) bool {
	if t == "" {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	e, ok := l.tok[t]
	return ok && time.Now().Before(e)
}

func (l *speedLAN) loadLocked() {
	if l.load {
		return
	}
	l.load = true
	if l.File != "" {
		if b, err := os.ReadFile(l.File); err == nil {
			_ = json.Unmarshal(b, &l.res)
		}
	}
}

func (l *speedLAN) list() []json.RawMessage {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	if l.res == nil {
		return []json.RawMessage{}
	}
	return l.res
}

// save – wynik z okna pomiaru; bilet się zużywa
func (l *speedLAN) save(body []byte) error {
	var r struct {
		L   float64   `json:"l"`
		RR  float64   `json:"rr"`
		RTT float64   `json:"rtt"`
		LS  []float64 `json:"ls"`
		RS  []float64 `json:"rs"`
		At  float64   `json:"at"`
		N   int       `json:"n"`
	}
	if err := json.Unmarshal(body, &r); err != nil || len(r.LS) > 60 || len(r.RS) > 60 {
		return errors.New("zły wynik")
	}
	r.At = float64(time.Now().Unix())
	b, _ := json.Marshal(r)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	l.res = append([]json.RawMessage{b}, l.res...)
	if len(l.res) > 13 {
		l.res = l.res[:13]
	}
	if l.File != "" {
		out, _ := json.Marshal(l.res)
		tmp := l.File + ".tmp"
		if os.WriteFile(tmp, out, 0o600) == nil {
			_ = os.Rename(tmp, l.File)
		}
	}
	return nil
}

// SetSpeedLAN – plik na wyniki i port (z -serve), opcjonalnie adres IP do linku.
func (s *Server) SetSpeedLAN(file, listen, ip string) {
	_, port, _ := net.SplitHostPort(listen)
	s.lan.File, s.lan.Port, s.lan.IP = file, port, ip
}

func (s *Server) speedTicket(r *http.Request) bool {
	return s.lan.valid(r.Header.Get("X-Speed-Token"))
}

// lanCORS – zapytania z „bez NPM” przychodzą z innego źródła (strona na HTTPS przez NPM)
func lanCORS(w http.ResponseWriter, r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return false
	}
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", o)
	h.Add("Vary", "Origin")
	h.Set("Access-Control-Allow-Headers", "X-Speed-Token, Content-Type")
	h.Set("Access-Control-Allow-Methods", "GET, POST")
	h.Set("Access-Control-Max-Age", "600")
	if r.Header.Get("Access-Control-Request-Private-Network") == "true" {
		h.Set("Access-Control-Allow-Private-Network", "true")
	}
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return true
	}
	return false
}
