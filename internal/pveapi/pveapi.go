// Package pveapi – API Proxmoxa VE z tokenem (Uprawnienia → Tokeny API), do odczytów i działań
// na maszynach. Certyfikat: zaufany systemowo albo przypięty odciskiem SHA-256 (jak klucz SSH).
package pveapi

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client – jeden host PVE
type Client struct {
	URL   string // https://pve1.example.com:8006
	Token string // użytkownik@realm!nazwa=sekret
	Node  string // pve1
	Pin   string // odcisk certyfikatu (sha256, hex) – gdy certyfikat nie jest zaufany systemowo

	// Fake – zamiast sieci (tryb pokazowy, testy)
	Fake func(method, path string, form url.Values) (json.RawMessage, error)

	http *http.Client
}

// CertError – certyfikat nieznany systemowi i nieprzypięty: do zatwierdzenia w Ustawieniach
type CertError struct {
	Fingerprint string
	Reason      string
}

func (e *CertError) Error() string {
	return "certyfikat Proxmoxa nie jest zaufany (" + e.Reason + ") – sprawdź odcisk i zatwierdź go w Ustawieniach: " + e.Fingerprint
}

// Fingerprint – „AB:CD:…” z sha256 certyfikatu (tak samo pokazuje Proxmox: Węzeł → Certyfikaty)
func Fingerprint(der []byte) string {
	h := sha256.Sum256(der)
	s := strings.ToUpper(hex.EncodeToString(h[:]))
	var b strings.Builder
	for i := 0; i < len(s); i += 2 {
		if i > 0 {
			b.WriteByte(':')
		}
		b.WriteString(s[i : i+2])
	}
	return b.String()
}

func normPin(p string) string {
	return strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(p), " ", ""))
}

// Valid – czy ustawienia wyglądają sensownie (bez łączenia)
func (c *Client) Valid() error {
	if c == nil || c.URL == "" || c.Token == "" {
		return errors.New("brak adresu albo tokena API Proxmoxa (Ustawienia → Proxmox API)")
	}
	u, err := url.Parse(c.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return errors.New("adres API ma wyglądać tak: https://pve1.example.com:8006")
	}
	if !strings.Contains(c.Token, "!") || !strings.Contains(c.Token, "=") {
		return errors.New("token ma wyglądać tak: uzytkownik@pve!nazwa=sekret")
	}
	return nil
}

func (c *Client) client() *http.Client {
	if c.http != nil {
		return c.http
	}
	u, _ := url.Parse(c.URL)
	host := u.Hostname()
	pin := normPin(c.Pin)
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{
		InsecureSkipVerify: true, // sprawdzamy sami niżej: system albo przypięty odcisk
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return errors.New("serwer nie podał certyfikatu")
			}
			leaf := cs.PeerCertificates[0]
			fp := Fingerprint(leaf.Raw)
			if pin != "" {
				if fp == pin {
					return nil
				}
				return fmt.Errorf("certyfikat Proxmoxa się zmienił (teraz %s, przypięty %s) – jeśli to Ty go wymieniłeś, zatwierdź nowy w Ustawieniach", fp, pin)
			}
			inter := x509.NewCertPool()
			for _, ic := range cs.PeerCertificates[1:] {
				inter.AddCert(ic)
			}
			if _, err := leaf.Verify(x509.VerifyOptions{DNSName: host, Intermediates: inter}); err != nil {
				return &CertError{Fingerprint: fp, Reason: shortX509(err)}
			}
			return nil
		},
	}
	c.http = &http.Client{Transport: tr, Timeout: 30 * time.Second}
	return c.http
}

func shortX509(err error) string {
	var ua x509.UnknownAuthorityError
	var hn x509.HostnameError
	switch {
	case errors.As(err, &ua):
		return "wystawiony przez nieznany urząd, np. samopodpisany"
	case errors.As(err, &hn):
		return "na inną nazwę hosta"
	case strings.Contains(err.Error(), "expired"):
		return "wygasł"
	}
	return err.Error()
}

// Call – zapytanie; oddaje pole "data"
func (c *Client) Call(ctx context.Context, method, path string, form url.Values) (json.RawMessage, error) {
	if c.Fake != nil {
		return c.Fake(method, path, form)
	}
	if err := c.Valid(); err != nil {
		return nil, err
	}
	var body io.Reader
	if method != http.MethodGet && form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.URL, "/")+"/api2/json"+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "PVEAPIToken="+c.Token)
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	res, err := c.client().Do(req)
	if err != nil {
		var ce *CertError
		if errors.As(err, &ce) {
			return nil, ce
		}
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return nil, errors.New("Proxmox nie odpowiada (przekroczony czas)")
		}
		var ue *url.Error
		if errors.As(err, &ue) {
			return nil, fmt.Errorf("brak połączenia z API Proxmoxa: %v", ue.Err)
		}
		return nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	var out struct {
		Data   json.RawMessage   `json:"data"`
		Errors map[string]string `json:"errors"`
	}
	bad := json.Unmarshal(raw, &out)
	_, why, _ := strings.Cut(res.Status, " ") // Proxmox opisuje błąd w linii statusu, np. „500 CT 102 already running”
	switch {
	case res.StatusCode == 401:
		return nil, errors.New("Proxmox odrzucił token (401) – sprawdź token w Ustawieniach")
	case res.StatusCode == 403:
		return nil, errors.New("token nie ma uprawnień do tego (403): " + why)
	case res.StatusCode != 200:
		for k, v := range out.Errors {
			why += "; " + k + ": " + strings.TrimSpace(v)
		}
		return nil, errors.New("Proxmox odmówił: " + strings.TrimSpace(why))
	case bad != nil:
		return nil, fmt.Errorf("nieczytelna odpowiedź Proxmoxa: %w", bad)
	}
	return out.Data, nil
}

func (c *Client) Get(ctx context.Context, path string) (json.RawMessage, error) {
	return c.Call(ctx, http.MethodGet, path, nil)
}

// NodePath – /nodes/<węzeł>
func (c *Client) NodePath() string { return "/nodes/" + url.PathEscape(c.Node) }

// Probe – test połączenia: wersja Proxmoxa i uprawnienia tokena; przy nieznanym certyfikacie – jego odcisk
func (c *Client) Probe(ctx context.Context) (version string, perms []string, err error) {
	raw, err := c.Get(ctx, "/version")
	if err != nil {
		return "", nil, err
	}
	var v struct {
		Version string `json:"version"`
	}
	json.Unmarshal(raw, &v)
	raw, err = c.Get(ctx, "/access/permissions?path=/vms")
	if err == nil {
		var p map[string]map[string]int
		if json.Unmarshal(raw, &p) == nil {
			for _, m := range p {
				for k := range m {
					perms = append(perms, k)
				}
			}
		}
	}
	return v.Version, perms, nil
}

// PeerFingerprint – odcisk certyfikatu serwera (do pokazania przed zatwierdzeniem)
func PeerFingerprint(ctx context.Context, rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return "", errors.New("zły adres")
	}
	host := u.Host
	if u.Port() == "" {
		host += ":8006"
	}
	d := tls.Dialer{Config: &tls.Config{InsecureSkipVerify: true}, NetDialer: &net.Dialer{Timeout: 8 * time.Second}}
	conn, err := d.DialContext(ctx, "tcp", host)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	cs := conn.(*tls.Conn).ConnectionState()
	if len(cs.PeerCertificates) == 0 {
		return "", errors.New("brak certyfikatu")
	}
	return Fingerprint(cs.PeerCertificates[0].Raw), nil
}
