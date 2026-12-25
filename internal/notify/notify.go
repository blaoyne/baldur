// Package notify – powiadomienia Baldura: webhook Home Assistant i ntfy.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Msg – jedno powiadomienie. Prio jak w ntfy: 3 zwykłe, 4 ważne (bezpieczeństwo, błąd).
type Msg struct {
	Open  string // podpis odnośnika Click (Pushover)
	Title string
	Body  string
	Prio  int
	Tags  []string
	Click string // adres Baldura (otwiera się po kliknięciu)
}

// Targets – dokąd wysyłać (z ustawień)
type Targets struct {
	HA        string // http://ha:8123/api/webhook/<id>
	Ntfy      string // https://ntfy.sh/temat albo https://ntfy.mojserwer/temat
	NtfyToken string
	PushToken string // Pushover: token aplikacji (pushover.net → Create an Application)
	PushUser  string // Pushover: klucz użytkownika (strona główna pushover.net po zalogowaniu)
}

func (t Targets) Any() bool {
	return t.HA != "" || t.Ntfy != "" || t.PushToken != "" || t.PushUser != ""
}

// pushoverURL – podmieniany w testach
var pushoverURL = "https://api.pushover.net/1/messages.json"

var client = &http.Client{Timeout: 15 * time.Second}

// Send – wysyła wszędzie, gdzie skonfigurowano; zwraca błędy po kolei (pusty wynik = wszystko doszło)
func Send(t Targets, m Msg) []error {
	if m.Prio == 0 {
		m.Prio = 3
	}
	var errs []error
	if t.HA != "" {
		if err := sendHA(t.HA, m); err != nil {
			errs = append(errs, fmt.Errorf("Home Assistant: %w", err))
		}
	}
	if t.Ntfy != "" {
		if err := sendNtfy(t.Ntfy, t.NtfyToken, m); err != nil {
			errs = append(errs, fmt.Errorf("ntfy: %w", err))
		}
	}
	if t.PushToken != "" || t.PushUser != "" {
		if err := sendPushover(t.PushToken, t.PushUser, m); err != nil {
			errs = append(errs, fmt.Errorf("Pushover: %w", err))
		}
	}
	return errs
}

// sendPushover – priorytet: zwykłe 0, ważne (bezpieczeństwo, błąd) 1 – pomija ciszę nocną
func sendPushover(token, user string, m Msg) error {
	if token == "" || user == "" {
		return errors.New("potrzebny i token aplikacji, i klucz użytkownika")
	}
	f := url.Values{"token": {token}, "user": {user}, "title": {m.Title}, "message": {m.Body}}
	p := 0
	if m.Prio >= 4 {
		p = 1
	}
	f.Set("priority", strconv.Itoa(p))
	if m.Click != "" {
		f.Set("url", m.Click)
		f.Set("url_title", m.Open)
	}
	if m.Body == "" {
		f.Set("message", m.Title) // Pushover nie przyjmie pustej treści
	}
	return post(pushoverURL, "application/x-www-form-urlencoded", []byte(f.Encode()), nil)
}

// sendHA – webhook HA; w automatyzacji: trigger webhook, akcja notify.mobile_app_… z {{ trigger.json.title }} / {{ trigger.json.message }}
func sendHA(u string, m Msg) error {
	if err := checkURL(u); err != nil {
		return err
	}
	body, _ := json.Marshal(map[string]any{"title": m.Title, "message": m.Body, "priority": m.Prio, "tags": m.Tags, "url": m.Click})
	return post(u, "application/json", body, nil)
}

// sendNtfy – publikacja JSON-em (polskie znaki w tytule; nagłówki HTTP ich nie lubią)
func sendNtfy(u, token string, m Msg) error {
	if err := checkURL(u); err != nil {
		return err
	}
	p, _ := url.Parse(u)
	topic := strings.Trim(p.Path, "/")
	if topic == "" || strings.Contains(topic, "/") {
		return errors.New("adres ntfy ma wyglądać tak: https://ntfy.sh/nazwa-tematu")
	}
	p.Path = "/"
	msg := map[string]any{"topic": topic, "title": m.Title, "message": m.Body, "priority": m.Prio}
	if len(m.Tags) > 0 {
		msg["tags"] = m.Tags
	}
	if m.Click != "" {
		msg["click"] = m.Click
	}
	body, _ := json.Marshal(msg)
	h := map[string]string{}
	if token != "" {
		h["Authorization"] = "Bearer " + token
	}
	return post(p.String(), "application/json", body, h)
}

func checkURL(u string) error {
	p, err := url.Parse(u)
	if err != nil || (p.Scheme != "http" && p.Scheme != "https") || p.Host == "" {
		return errors.New("zły adres (ma zaczynać się od http:// albo https://)")
	}
	return nil
}

func post(u, ct string, body []byte, h map[string]string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", ct)
	for k, v := range h {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("odpowiedź %s %s", resp.Status, strings.TrimSpace(string(b)))
	}
	return nil
}
