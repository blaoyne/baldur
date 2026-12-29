package selfupd

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"
)

// Sprawdzanie wydań na GitHubie – tylko na kliknięcie; Baldur nigdy nie pyta sam.

// Release – najnowsze wydanie (bez szkiców i wydań próbnych – tak działa /releases/latest)
type Release struct {
	Version string   `json:"version"`
	Current string   `json:"current"`
	Newer   bool     `json:"newer"`
	Date    string   `json:"date"`
	Items   []string `json:"items"` // punkty z opisu wydania
	URL     string   `json:"url"`

	pkg, sums string // adresy plików
}

const maxPackage = 60 << 20

// apiBase – podmieniane w testach
var apiBase = "https://api.github.com"

func get(ctx context.Context, u string) (*http.Response, error) {
	rq, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	rq.Header.Set("User-Agent", "Baldur")
	rs, err := http.DefaultClient.Do(rq)
	if err != nil {
		return nil, fmt.Errorf("brak połączenia z GitHubem: %v", err)
	}
	switch rs.StatusCode {
	case http.StatusOK:
		return rs, nil
	case http.StatusForbidden, http.StatusTooManyRequests:
		err = errors.New("GitHub chwilowo odmawia (za dużo zapytań z tego adresu) – spróbuj za godzinę")
	case http.StatusNotFound:
		err = errors.New("na GitHubie nie ma jeszcze żadnego wydania")
	default:
		err = fmt.Errorf("GitHub odpowiedział: %d", rs.StatusCode)
	}
	rs.Body.Close()
	return nil, err
}

// Latest – pyta GitHuba o najnowsze wydanie; repo = https://github.com/właściciel/nazwa
func Latest(repo, current string) (*Release, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	rs, err := get(ctx, apiBase+"/repos/"+strings.TrimPrefix(repo, "https://github.com/")+"/releases/latest")
	if err != nil {
		return nil, err
	}
	defer rs.Body.Close()
	var g struct {
		Tag    string    `json:"tag_name"`
		Body   string    `json:"body"`
		At     time.Time `json:"published_at"`
		Assets []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(rs.Body, 4<<20)).Decode(&g); err != nil {
		return nil, errors.New("nieczytelna odpowiedź GitHuba")
	}
	r := &Release{Version: strings.TrimPrefix(g.Tag, "v"), Current: current, Date: g.At.Local().Format("2006-01-02"), Items: []string{}, URL: repo + "/releases/latest"}
	r.Newer = Compare(r.Version, current) > 0
	for _, l := range strings.Split(strings.ReplaceAll(g.Body, "\r", ""), "\n") {
		if strings.HasPrefix(l, "### ") {
			r.Items = append(r.Items, strings.TrimSpace(l))
		}
		if it, ok := strings.CutPrefix(strings.TrimSpace(l), "- "); ok {
			r.Items = append(r.Items, strings.TrimSpace(it))
		}
	}
	want := fmt.Sprintf("baldur-server-%s-linux-%s.tar.gz", r.Version, runtime.GOARCH)
	for _, x := range g.Assets {
		if !strings.HasPrefix(x.URL, repo+"/releases/download/") {
			continue
		}
		switch x.Name {
		case want:
			r.pkg = x.URL
		case "SHA256SUMS":
			r.sums = x.URL
		}
	}
	return r, nil
}

// Fetch – pobiera najnowszą paczkę, porównuje sumę SHA-256 i przygotowuje ją jak wgraną ręcznie (Stage). Niczego jeszcze nie podmienia.
func Fetch(repo, current string) (*Info, error) {
	if ok, why := Can(); !ok {
		return nil, errors.New(why)
	}
	r, err := Latest(repo, current)
	if err != nil {
		return nil, err
	}
	if !r.Newer {
		return nil, errors.New("masz już najnowszą wersję")
	}
	if r.pkg == "" || r.sums == "" {
		return nil, errors.New("w wydaniu nie ma paczki dla tego serwera albo pliku SHA256SUMS")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	rs, err := get(ctx, r.sums)
	if err != nil {
		return nil, err
	}
	sums, _ := io.ReadAll(io.LimitReader(rs.Body, 1<<20))
	rs.Body.Close()
	name := r.pkg[strings.LastIndex(r.pkg, "/")+1:]
	want := ""
	for _, l := range strings.Split(string(sums), "\n") {
		if f := strings.Fields(l); len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			want = strings.ToLower(f[0])
		}
	}
	if want == "" {
		return nil, errors.New("w SHA256SUMS nie ma sumy tej paczki")
	}
	f, err := os.CreateTemp("", "baldur-*.tar.gz")
	if err != nil {
		return nil, err
	}
	defer func() { f.Close(); os.Remove(f.Name()) }()
	if rs, err = get(ctx, r.pkg); err != nil {
		return nil, err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(rs.Body, maxPackage+1))
	rs.Body.Close()
	if err != nil {
		return nil, fmt.Errorf("pobieranie przerwane: %v", err)
	}
	if n > maxPackage {
		return nil, errors.New("paczka jest podejrzanie duża")
	}
	if hex.EncodeToString(h.Sum(nil)) != want {
		return nil, errors.New("suma SHA-256 pobranej paczki się nie zgadza – niczego nie podmieniono")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	i, err := Stage(f, name, current)
	if err != nil {
		return nil, err
	}
	if i.Version != r.Version {
		Discard()
		return nil, errors.New("wersja w paczce nie zgadza się z wydaniem – niczego nie podmieniono")
	}
	i.Checks = append(i.Checks, "suma SHA-256 zgodna z SHA256SUMS z wydania")
	return i, nil
}
