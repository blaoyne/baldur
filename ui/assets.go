package ui

import (
	"embed"
	"encoding/base64"
	"regexp"
	"strings"
)

//go:embed img
var img embed.FS

//go:embed fonts/*.woff2
var fonts embed.FS

// fontsInline – fonts.css z plikami wbudowanymi jako data: (okno Windows)
func fontsInline() string {
	return reFont.ReplaceAllStringFunc(fontsCSS, func(m string) string {
		b, err := fonts.ReadFile("fonts/" + m[len("url(/fonts/"):len(m)-1])
		if err != nil {
			return m
		}
		return "url(data:font/woff2;base64," + base64.StdEncoding.EncodeToString(b) + ")"
	})
}

var reFont = regexp.MustCompile(`url\(/fonts/[a-z0-9-]+\.woff2\)`)

const manifest = `{
  "name": "Baldur",
  "short_name": "Baldur",
  "start_url": "/",
  "scope": "/",
  "display": "standalone",
  "background_color": "#0D1015",
  "theme_color": "#0D1015",
  "icons": [
    {"src": "/icon-192.png", "sizes": "192x192", "type": "image/png", "purpose": "any"},
    {"src": "/icon-512.png", "sizes": "512x512", "type": "image/png", "purpose": "any"}
  ]
}
`

// service worker – tylko po to, żeby telefon uznał stronę za aplikację; niczego nie zapisuje (stan zawsze z serwera)
const sw = `self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', e => e.waitUntil(self.clients.claim()));
self.addEventListener('fetch', e => {
  if (e.request.mode === 'navigate') {
    e.respondWith(fetch(e.request).catch(() => new Response(
      '<!doctype html><meta charset=utf-8><meta name=viewport content="width=device-width"><body style="background:#0D1015;color:#C9D1DC;font:16px system-ui;padding:40px">Baldur jest teraz niedostępny – brak połączenia z serwerem.',
      { headers: { 'Content-Type': 'text/html; charset=utf-8' } })));
  }
});
`

// Asset – pliki do „Dodaj do ekranu głównego”.
func Asset(name string) ([]byte, string, bool) {
	switch name {
	case "manifest.webmanifest":
		return []byte(manifest), "application/manifest+json", true
	case "sw.js":
		return []byte(sw), "text/javascript; charset=utf-8", true
	}
	if strings.HasPrefix(name, "fonts/") && strings.HasSuffix(name, ".woff2") && !strings.Contains(name[6:], "/") {
		b, err := fonts.ReadFile(name)
		return b, "font/woff2", err == nil
	}
	file := map[string]string{"icon-192.png": "picon192.png", "icon-512.png": "picon512.png",
		"apple-touch-icon.png": "papple180.png", "favicon.png": "pfav48.png"}[name]
	if file == "" {
		return nil, "", false
	}
	b, err := img.ReadFile("img/" + file)
	return b, "image/png", err == nil
}

func dataURI(file, ct string) string {
	b, _ := img.ReadFile("img/" + file)
	return "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(b)
}
