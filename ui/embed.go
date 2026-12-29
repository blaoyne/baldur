// Package ui – okno Baldura (HTML/CSS/JS w jednym pliku, wbudowane w exe).
package ui

import (
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"github.com/blaoyne/baldur"
	"github.com/blaoyne/baldur/ui/i18n"
	"html"
	"regexp"
	"strings"
	"sync"
)

//go:embed index.html
var index string

//go:embed app.css
var css string

//go:embed app.js
var js string

//go:embed login.html
var login string

//go:embed fonts/fonts.css
var fontsCSS string

func jsString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

var (
	pageOnce sync.Once
	page     string
	webPage  string
	loginTpl string
)

func build() {
	j := strings.NewReplacer(
		"__WORD_L__", dataURI("word-light.png", "image/png"),
		"__WORD_D__", dataURI("word-dark.png", "image/png"),
		"__PENG_S__", dataURI("peng96.png", "image/png"),
		"__B_L__", dataURI("b-light.png", "image/png"),
		"__B_D__", dataURI("b-dark.png", "image/png"),
		"__LOGO__", dataURI("login.jpg", "image/jpeg"),
		"__ZMIANY__", jsString(baldur.ChangelogPL), "__CHANGELOG__", jsString(baldur.Changelog),
	).Replace(js)
	fav := dataURI("pfav48.png", "image/png")
	p := strings.Replace(index, "__FAV__", fav, 1)
	p = strings.Replace(p, "/*JS*/", strings.ReplaceAll(j, "</script", "<\\/script"), 1)
	// czcionki: w przeglądarce osobne pliki /fonts/… (pobierane tylko wybrana, z pamięci podręcznej); okno nie ma serwera – wbudowane
	webPage = strings.Replace(p, "/*CSS*/", fontsCSS+css, 1)
	page = strings.Replace(p, "/*CSS*/", fontsInline()+css, 1)
	loginTpl = strings.NewReplacer("__FAV__", fav, "__LOGIN__", dataURI("login.jpg", "image/jpeg")).Replace(login)
}

// Page – cała strona w jednym kawałku (WebView2 dostaje ją bez serwera), obrazki i czcionki wbudowane.
func Page() string {
	pageOnce.Do(build)
	return page
}

// WebPage – strona dla przeglądarki; czcionki jako osobne pliki /fonts/*.woff2.
func WebPage() string {
	pageOnce.Do(build)
	return webPage
}

var reLoginText = regexp.MustCompile(`>[^<>]*\pL[^<>]*<|(?:aria-label|placeholder)="[^"]*"`)

// LoginPage – strona logowania (wersja na serwer) w podanym języku.
func LoginPage(lang, msg string, hasAccount, totp, totpOptional, keys bool) string {
	m := ""
	if msg != "" {
		m = `<div class="msg" role="alert">` + html.EscapeString(msg) + `</div>`
	}
	if !hasAccount {
		m += `<div class="msg">Konto nie jest jeszcze ustawione. Na serwerze: <code>baldur password</code></div>`
	}
	pageOnce.Do(build)
	code := ""
	if totp {
		code = `<label>Kod z aplikacji<input name="code" inputmode="numeric" autocomplete="one-time-code" pattern="[0-9 a-fA-F-]{6,20}" placeholder="6 cyfr (albo kod zapasowy)" required></label>`
	}
	if totpOptional { // nie każde konto ma kod z aplikacji
		code = strings.Replace(strings.Replace(code, " required>", ">", 1), "Kod z aplikacji<", "Kod z aplikacji (jeśli włączony)<", 1)
	}
	key := ""
	if keys { // przycisk pokazuje skrypt, gdy przeglądarka to umie
		key = `<button type="button" id="klucz" class="alt" hidden>Zaloguj odciskiem lub twarzą</button><div class="msg" id="kluczmsg" role="alert" hidden></div>`
	}
	p := strings.Replace(strings.Replace(strings.Replace(loginTpl, "<!--MSG-->", m, 1), "<!--CODE-->", code, 1), "<!--KEY-->", key, 1)
	head, body, _ := strings.Cut(p, "<body>")
	head = strings.Replace(strings.Replace(head, `lang="pl"`, `lang="`+lang+`"`, 1), "Baldur – logowanie", "Baldur – "+i18n.T(lang, "logowanie"), 1)
	body = reLoginText.ReplaceAllStringFunc(body, func(s string) string {
		i, j := 1, len(s)-1
		if s[0] != '>' {
			i = strings.IndexByte(s, '"') + 1
		}
		return s[:i] + html.EscapeString(i18n.T(lang, html.UnescapeString(s[i:j]))) + s[j:]
	})
	return head + "<body>" + body
}

//go:embed xterm/xterm.js
var xtermJS string

//go:embed xterm/addon-fit.js
var xtermFit string

//go:embed xterm/xterm.css
var xtermCSS string

// Xterm – biblioteka terminala, pobierana dopiero przy otwarciu pierwszego terminala.
// Do tego czcionka z samymi symbolami Nerd Fonts (ikony i strzałki promptów typu powerlevel10k / agnoster):
// na stronie spod /fonts/ (przeglądarka ją zapamięta), w oknie wbudowana w CSS.
func Xterm(inline bool) map[string]string {
	src := "url(/fonts/symbols-nerd-font-mono.woff2)"
	if inline {
		b, _ := fonts.ReadFile("fonts/symbols-nerd-font-mono.woff2")
		src = "url(data:font/woff2;base64," + base64.StdEncoding.EncodeToString(b) + ")"
	}
	face := "@font-face{font-family:'Symbols Nerd Font Mono';src:" + src + " format('woff2');font-display:block}\n"
	return map[string]string{"js": xtermJS + "\n" + xtermFit, "css": face + xtermCSS}
}
