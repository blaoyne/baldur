package core

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"testing"
)

func TestStorageHist(t *testing.T) {
	a, _ := newTestApp(t)
	old := FakeAPI
	defer func() { FakeAPI = old }()
	FakeAPI = func(_, path string, _ url.Values) (json.RawMessage, error) {
		switch {
		case strings.Contains(path, "/storage/dane/rrddata") && strings.Contains(path, "timeframe=month"):
			return json.RawMessage(`[{"time":1,"used":10,"total":100},{"time":2},{"time":3,"used":30.5,"total":100}]`), nil
		case strings.HasSuffix(path, "/lxc"):
			return json.RawMessage(`[{"vmid":"101","name":"a"},{"vmid":102,"name":"b"},{"vmid":103,"name":"c"},{"vmid":104,"name":"d"}]`), nil
		case strings.HasSuffix(path, "/101/config"), strings.HasSuffix(path, "/102/config"):
			return json.RawMessage(`{"rootfs":"dane:vm-1-disk-0,size=8G"}`), nil
		case strings.HasSuffix(path, "/103/config"):
			return json.RawMessage(`{"rootfs":"inny:vm-1-disk-0,size=8G"}`), nil
		case strings.Contains(path, "/101/rrddata"):
			return json.RawMessage(`[{"disk":0},{"disk":5},{"disk":4}]`), nil
		case strings.Contains(path, "/102/rrddata"):
			return json.RawMessage(`[{"disk":5},{},{"disk":25}]`), nil
		}
		return nil, errors.New("brak " + path)
	}
	h, err := a.StorageHist("dane", "month", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Points) != 3 || h.Points[1].Used != nil || *h.Points[2].Used != 30.5 {
		t.Fatalf("%+v", h.Points)
	}
	if len(h.Guests) != 2 || h.Guests[0].ID != 102 || h.Guests[0].Delta != 20 || h.Guests[1].Delta != -1 {
		t.Fatalf("%+v", h.Guests)
	}
	if m, err := a.StorageHist("dane", "month", false); err != nil || len(m.Guests) != 0 || len(m.Points) != 3 {
		t.Fatalf("sam wykres: %+v %v", m, err)
	}
	for _, s := range []string{"", "../x", "a/b", "a?b"} {
		if _, err := a.StorageHist(s, "month", true); err == nil {
			t.Fatalf("przeszła nazwa %q", s)
		}
	}
}
