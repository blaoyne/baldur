package web

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestSpeedLANTicket(t *testing.T) {
	l := &speedLAN{tok: map[string]time.Time{}, IP: "192.168.50.165", Port: "8791"}
	tok, u, err := l.newToken()
	if err != nil || u != "http://192.168.50.165:8791" || !l.valid(tok) || l.valid("zly") || l.valid("") {
		t.Fatal(tok, u, err)
	}
	if err := l.save([]byte(`{"l":9e8,"rr":9.3e8,"rtt":0.5,"ls":[1,2],"rs":[3],"n":4}`)); err != nil {
		t.Fatal(err)
	}
	if err := l.save([]byte(`zle`)); err == nil {
		t.Fatal("zły wynik przyjęty")
	}
	var r map[string]any
	_ = json.Unmarshal(l.list()[0], &r)
	if r["n"].(float64) != 4 || r["at"].(float64) == 0 {
		t.Fatal(r)
	}
}

func TestSpeedEndpointsNeedSessionOrTicket(t *testing.T) {
	ts, _ := testServer(t, "")
	c := client()
	res, _ := c.Get(ts.URL + "/speed/down")
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatal(res.Status)
	}
	req, _ := http.NewRequest("POST", ts.URL+"/speed/up", strings.NewReader("x"))
	req.Header.Set("X-Speed-Token", "zmyslony")
	res, _ = c.Do(req)
	if res.StatusCode != http.StatusForbidden {
		t.Fatal(res.Status)
	}
	req, _ = http.NewRequest("OPTIONS", ts.URL+"/speed/up", nil)
	req.Header.Set("Origin", "https://baldur.example")
	req.Header.Set("Access-Control-Request-Private-Network", "true")
	res, _ = c.Do(req)
	if res.StatusCode != http.StatusNoContent || res.Header.Get("Access-Control-Allow-Origin") != "https://baldur.example" || res.Header.Get("Access-Control-Allow-Private-Network") != "true" {
		t.Fatal(res.Status, res.Header)
	}
}
