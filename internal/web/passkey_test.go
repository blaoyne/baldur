package web

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// udawane urządzenie: robi to, co przeglądarka z Windows Hello
type fakeDev struct {
	id    []byte
	ec    *ecdsa.PrivateKey
	rs    *rsa.PrivateKey
	count uint32
	flags byte
}

func (d *fakeDev) authData(rp string, reg bool) []byte {
	h := sha256.Sum256([]byte(rp))
	f := d.flags
	if reg {
		f |= 0x40
	}
	b := append(append([]byte{}, h[:]...), f)
	b = binary.BigEndian.AppendUint32(b, d.count)
	if reg {
		b = append(b, make([]byte, 16)...)
		b = binary.BigEndian.AppendUint16(b, uint16(len(d.id)))
		b = append(append(b, d.id...), 0xa0)
	}
	return b
}

func (d *fakeDev) reply(typ, chal, origin, rp string) map[string]any {
	c, _ := json.Marshal(map[string]any{"type": typ, "challenge": chal, "origin": origin, "crossOrigin": false})
	ad := d.authData(rp, typ == "webauthn.create")
	h := sha256.Sum256(c)
	m := sha256.Sum256(append(append([]byte{}, ad...), h[:]...))
	var sig, pub []byte
	if d.rs != nil {
		sig, _ = rsa.SignPKCS1v15(rand.Reader, d.rs, crypto.SHA256, m[:])
		pub, _ = x509.MarshalPKIXPublicKey(&d.rs.PublicKey)
	} else {
		sig, _ = ecdsa.SignASN1(rand.Reader, d.ec, m[:])
		pub, _ = x509.MarshalPKIXPublicKey(&d.ec.PublicKey)
	}
	return map[string]any{"id": b64(d.id), "client": b64(c), "auth": b64(ad), "sig": b64(sig), "pub": b64(pub), "name": "Laptop"}
}

const tHost, tOrig = "baldur.example.com", "https://baldur.example.com"

func newDev(t *testing.T, useRSA bool) *fakeDev {
	d := &fakeDev{id: make([]byte, 32), flags: 5, count: 1}
	_, _ = rand.Read(d.id)
	var err error
	if useRSA {
		d.rs, err = rsa.GenerateKey(rand.Reader, 2048)
	} else {
		d.ec, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	}
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// post – jak przeglądarka za proxy z HTTPS; ciasteczka ręcznie, bo są tylko dla HTTPS
func kpost(t *testing.T, base, path, host, tok string, body any) (map[string]any, string) {
	t.Helper()
	b, _ := json.Marshal(body)
	q, _ := http.NewRequest("POST", base+path, bytes.NewReader(b))
	q.Host = host
	q.Header.Set("X-Baldur", "1")
	q.Header.Set("X-Forwarded-Proto", "https")
	if tok != "" {
		q.AddCookie(&http.Cookie{Name: cookieName, Value: tok})
	}
	r, err := http.DefaultClient.Do(q)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	raw, _ := io.ReadAll(r.Body)
	m := map[string]any{}
	_ = json.Unmarshal(raw, &m)
	for _, c := range r.Cookies() {
		if c.Name == cookieName {
			if !c.Secure || !c.HttpOnly {
				t.Fatal("ciasteczko bez zabezpieczeń")
			}
			return m, c.Value
		}
	}
	return m, ""
}

func chalOf(m map[string]any) string {
	r, _ := m["result"].(map[string]any)
	s, _ := r["challenge"].(string)
	return s
}

func addDev(t *testing.T, ts, tok, pass string, d *fakeDev) {
	t.Helper()
	m, _ := kpost(t, ts, "/api/keyBegin", tHost, tok, map[string]string{"password": pass})
	if chalOf(m) == "" {
		t.Fatal(m)
	}
	if m, _ = kpost(t, ts, "/api/keyAdd", tHost, tok, d.reply("webauthn.create", chalOf(m), tOrig, tHost)); m["error"] != nil {
		t.Fatal(m)
	}
}

func TestPasskey(t *testing.T) {
	ts, a := testServer(t, "127.0.0.1")
	tok, err := a.Login("tytus", "dobrehaslo", "", "1.1.1.1", "x")
	if err != nil {
		t.Fatal(err)
	}
	if m, _ := kpost(t, ts.URL, "/api/keyBegin", tHost, tok, map[string]string{"password": "zle"}); m["error"] == nil {
		t.Fatal("dodanie bez hasła")
	}
	if m, _ := kpost(t, ts.URL, "/api/keyBegin", "192.0.2.4", tok, map[string]string{"password": "dobrehaslo"}); m["error"] == nil {
		t.Fatal("adres IP")
	}
	for _, useRSA := range []bool{false, true} { // Windows Hello zwykle robi RSA, telefony EC
		d := newDev(t, useRSA)
		addDev(t, ts.URL, tok, "dobrehaslo", d)
		in := func(host, origin, rp string) (map[string]any, string) {
			m, _ := kpost(t, ts.URL, "/login/klucz", host, "", map[string]string{})
			d.count++
			return kpost(t, ts.URL, "/login/klucz", host, "", d.reply("webauthn.get", chalOf(m), origin, rp))
		}
		m, nt := in(tHost, tOrig, tHost)
		if nt == "" || m["error"] != nil || a.Role(nt) != RoleAdmin {
			t.Fatal(m)
		}
		for _, x := range [][3]string{{tHost, "https://zly.example.net", tHost}, {tHost, "http://" + tHost, tHost}, {tHost, tOrig, "zly.example.net"}, {"zly.example.net", "https://zly.example.net", "zly.example.net"}} {
			if m, nt := in(x[0], x[1], x[2]); nt != "" || m["error"] == nil {
				t.Fatal("podrobiona strona", x)
			}
		}
		d.flags = 1 // dotknięcie bez sprawdzenia osoby
		if _, nt := in(tHost, tOrig, tHost); nt != "" {
			t.Fatal("bez odcisku")
		}
		d.flags = 5
		// powtórka tej samej odpowiedzi
		m, _ = kpost(t, ts.URL, "/login/klucz", tHost, "", map[string]string{})
		d.count++
		rep := d.reply("webauthn.get", chalOf(m), tOrig, tHost)
		if _, nt := kpost(t, ts.URL, "/login/klucz", tHost, "", rep); nt == "" {
			t.Fatal("pierwszy raz")
		}
		if _, nt := kpost(t, ts.URL, "/login/klucz", tHost, "", rep); nt != "" {
			t.Fatal("powtórka")
		}
		// cofnięty licznik i cudzy podpis
		d.count -= 2
		if _, nt := in(tHost, tOrig, tHost); nt != "" {
			t.Fatal("licznik")
		}
		d.count += 5
		x := newDev(t, useRSA)
		x.id, x.count = d.id, 99
		m, _ = kpost(t, ts.URL, "/login/klucz", tHost, "", map[string]string{})
		if _, nt := kpost(t, ts.URL, "/login/klucz", tHost, "", x.reply("webauthn.get", chalOf(m), tOrig, tHost)); nt != "" {
			t.Fatal("cudzy podpis")
		}
		// wyzwanie logowania nie otwiera terminala i na odwrót
		m, _ = kpost(t, ts.URL, "/login/klucz", tHost, "", map[string]string{})
		d.count++
		if m, _ := kpost(t, ts.URL, "/api/keyElevate", tHost, nt, d.reply("webauthn.get", chalOf(m), tOrig, tHost)); m["error"] == nil || a.Elevated(nt) {
			t.Fatal("wyzwanie logowania przeszło jako potwierdzenie")
		}
		m, _ = kpost(t, ts.URL, "/api/keyElevate", tHost, nt, map[string]string{})
		d.count++
		if m, _ := kpost(t, ts.URL, "/api/keyElevate", tHost, nt, d.reply("webauthn.get", chalOf(m), tOrig, tHost)); m["error"] != nil || !a.Elevated(nt) {
			t.Fatal(m)
		}
	}
	// po restarcie i zmianie hasła urządzenia zostają; usunięte już nie wpuści
	if err := a.ChangePassword("dobrehaslo", "innehaslo1", tok); err != nil {
		t.Fatal(err)
	}
	b := NewAuth(a.dir)
	l := b.Keys(tok, tHost)
	if len(l) != 2 || !b.KeysOn(tHost) || b.KeysOn("inna.example.com") || b.KeyDelete(tok, l[0]["id"].(string)) != nil || len(b.Keys(tok, tHost)) != 1 {
		t.Fatal(l)
	}
}

func TestPasskeyViewer(t *testing.T) {
	ts, a := testServer(t, "127.0.0.1")
	if err := a.AddViewer("gosc", "podglad123"); err != nil {
		t.Fatal(err)
	}
	tok, err := a.Login("gosc", "podglad123", "", "1.1.1.1", "x")
	if err != nil {
		t.Fatal(err)
	}
	d := newDev(t, false)
	addDev(t, ts.URL, tok, "podglad123", d)
	m, _ := kpost(t, ts.URL, "/login/klucz", tHost, "", map[string]string{})
	d.count++
	_, nt := kpost(t, ts.URL, "/login/klucz", tHost, "", d.reply("webauthn.get", chalOf(m), tOrig, tHost))
	if a.Role(nt) != RoleViewer {
		t.Fatal("rola:", a.Role(nt))
	}
	if m, _ := kpost(t, ts.URL, "/api/keyElevate", tHost, nt, map[string]string{}); m["error"] == nil {
		t.Fatal("podgląd potwierdza terminal")
	}
	if err := a.SetViewerPassword("gosc", "nowehaslo1"); err != nil { // hasło od administratora odbiera urządzenia
		t.Fatal(err)
	}
	m, _ = kpost(t, ts.URL, "/login/klucz", tHost, "", map[string]string{})
	d.count++
	if m, nt := kpost(t, ts.URL, "/login/klucz", tHost, "", d.reply("webauthn.get", chalOf(m), tOrig, tHost)); nt != "" || !strings.Contains(fmt.Sprint(m["error"]), "key cannot sign in") {
		t.Fatal("stare urządzenie dalej wpuszcza", m)
	}
}

func TestPasskeyNeedsCode(t *testing.T) {
	_, a := testServer(t, "")
	tok, _ := a.Login("tytus", "dobrehaslo", "", "1.1.1.1", "x")
	r, err := a.TOTPBegin(tok, "h")
	if err != nil {
		t.Fatal(err)
	}
	sec, _ := b32.DecodeString(r["secret"].(string))
	if _, err := a.TOTPEnable(tok, "dobrehaslo", totpCode(sec, uint64(time.Now().Unix()/30))); err != nil {
		t.Fatal(err)
	}
	st := site{"https", tHost}
	if _, err := a.KeyBegin(tok, "dobrehaslo", "", "1.1.1.1", st); err != ErrCode {
		t.Fatal(err)
	}
	if _, err := a.KeyBegin(tok, "dobrehaslo", totpCode(sec, uint64(time.Now().Unix()/30)), "1.1.1.1", st); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 1100; i++ { // zalew strony logowania nie zabiera miejsca bez końca
		_, _ = a.newChallenge("login", "")
	}
	a.mu.Lock()
	n := len(a.chal)
	a.mu.Unlock()
	if n > 1001 {
		t.Fatal(n)
	}
}
