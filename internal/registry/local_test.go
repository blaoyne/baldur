package registry

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type rt int

func (c rt) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: int(c), Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
}

// obraz bez nazwy konta, którego Docker Hub nie zna, zbudowano na miejscu; przy innych odmowa zostaje błędem
func TestLocalImage(t *testing.T) {
	c := &Client{HTTP: &http.Client{Transport: rt(404)}, Scheme: "https"}
	for in, local := range map[string]bool{"solo-api:latest": true, "konto/solo-api": false, "ghcr.io/x/y:1": false} {
		r, err := Parse(in)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = c.Digest(context.Background(), r); err == nil || errors.Is(err, ErrLocal) != local {
			t.Fatal(in, err)
		}
	}
}
