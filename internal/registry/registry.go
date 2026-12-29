// Package registry – jedno pytanie do rejestru obrazów: jaki skrót (digest) ma teraz dany znacznik.
// Tylko nagłówki (HEAD), bez pobierania obrazu.
package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Ref – rozłożona nazwa obrazu
type Ref struct{ Host, Repo, Tag string }

var (
	reRepo   = regexp.MustCompile(`^[a-z0-9]+(?:[._/-]+[a-z0-9]+)*$`)
	reTag    = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$`)
	reHost   = regexp.MustCompile(`^[A-Za-z0-9.-]+(?::\d{1,5})?$`)
	reDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	reParam  = regexp.MustCompile(`([a-z]+)="([^"]*)"`)
)

// ErrPinned – obraz podany przez skrót: z definicji się nie zmienia
var ErrPinned = errors.New("pinned")

// ErrLocal – Docker Hub nie zna takiego obrazu bez nazwy konta, czyli zbudowano go na tej maszynie
var ErrLocal = errors.New("local")

// Parse – „jellyfin/jellyfin”, „ghcr.io/x/y:tag”, „nginx”
func Parse(s string) (Ref, error) {
	if strings.Contains(s, "@") {
		return Ref{}, ErrPinned
	}
	r := Ref{Host: "registry-1.docker.io", Tag: "latest"}
	first, rest, ok := strings.Cut(s, "/")
	if ok && (strings.ContainsAny(first, ".:") || first == "localhost") {
		r.Host, s = first, rest
		if r.Host == "docker.io" || r.Host == "index.docker.io" {
			r.Host = "registry-1.docker.io"
		}
	}
	if i := strings.LastIndexByte(s, ':'); i >= 0 {
		s, r.Tag = s[:i], s[i+1:]
	}
	if r.Host == "registry-1.docker.io" && !strings.Contains(s, "/") {
		s = "library/" + s
	}
	r.Repo = s
	if strings.Contains(r.Repo, "..") || !reHost.MatchString(r.Host) || !reRepo.MatchString(r.Repo) || !reTag.MatchString(r.Tag) {
		return Ref{}, fmt.Errorf("image name %q", s)
	}
	return r, nil
}

// Client – można podmienić w testach
type Client struct {
	HTTP   *http.Client
	Scheme string // "https"
}

func New() *Client {
	return &Client{HTTP: &http.Client{Timeout: 20 * time.Second}, Scheme: "https"}
}

const accept = "application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json"

// Digest – skrót, który rejestr ma teraz pod tym znacznikiem
func (c *Client) Digest(ctx context.Context, r Ref) (string, error) {
	u := c.Scheme + "://" + r.Host + "/v2/" + r.Repo + "/manifests/" + r.Tag
	res, err := c.head(ctx, u, "")
	if err != nil {
		return "", err
	}
	if res.StatusCode == http.StatusUnauthorized {
		tok, err := c.token(ctx, res.Header.Get("WWW-Authenticate"), r)
		if err != nil {
			return "", err
		}
		if res, err = c.head(ctx, u, tok); err != nil {
			return "", err
		}
	}
	if r.Host == "registry-1.docker.io" && strings.HasPrefix(r.Repo, "library/") && (res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusNotFound) {
		return "", ErrLocal
	}
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: HTTP %d", r.Host, res.StatusCode)
	}
	d := res.Header.Get("Docker-Content-Digest")
	if !reDigest.MatchString(d) {
		return "", errors.New(r.Host + ": no digest")
	}
	return d, nil
}

func (c *Client) head(ctx context.Context, u, tok string) (*http.Response, error) {
	q, err := http.NewRequestWithContext(ctx, http.MethodHead, u, nil)
	if err != nil {
		return nil, err
	}
	q.Header.Set("Accept", accept)
	q.Header.Set("User-Agent", "baldur")
	if tok != "" {
		q.Header.Set("Authorization", "Bearer "+tok)
	}
	res, err := c.HTTP.Do(q)
	if err != nil {
		return nil, err
	}
	_ = res.Body.Close()
	return res, nil
}

// token – anonimowy token do odczytu, o który prosi rejestr
func (c *Client) token(ctx context.Context, challenge string, r Ref) (string, error) {
	if !strings.HasPrefix(strings.ToLower(challenge), "bearer ") {
		return "", errors.New(r.Host + ": login required")
	}
	p := map[string]string{}
	for _, m := range reParam.FindAllStringSubmatch(challenge, -1) {
		p[m[1]] = m[2]
	}
	u, err := url.Parse(p["realm"])
	if err != nil || u.Scheme != c.Scheme || u.Host == "" {
		return "", errors.New(r.Host + ": bad token address")
	}
	q := u.Query()
	if p["service"] != "" {
		q.Set("service", p["service"])
	}
	q.Set("scope", "repository:"+r.Repo+":pull")
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "baldur")
	res, err := c.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: token HTTP %d", r.Host, res.StatusCode)
	}
	var t struct {
		Token  string `json:"token"`
		Access string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&t); err != nil {
		return "", err
	}
	if t.Token == "" {
		t.Token = t.Access
	}
	if t.Token == "" {
		return "", errors.New(r.Host + ": empty token")
	}
	return t.Token, nil
}
