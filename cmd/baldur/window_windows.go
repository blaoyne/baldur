//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"

	"github.com/blaoyne/baldur/internal/config"
	"github.com/blaoyne/baldur/internal/core"
	"github.com/blaoyne/baldur/ui"
)

var (
	user32                 = windows.NewLazySystemDLL("user32.dll")
	procGetWindowPlacement = user32.NewProc("GetWindowPlacement")
	procSetWindowPlacement = user32.NewProc("SetWindowPlacement")
	procMonitorFromRect    = user32.NewProc("MonitorFromRect")
	procMessageBoxW        = user32.NewProc("MessageBoxW")
	procSendMessageW       = user32.NewProc("SendMessageW")
	procLoadImageW         = user32.NewProc("LoadImageW")
	kernel32               = windows.NewLazySystemDLL("kernel32.dll")
	procGetModuleHandleW   = kernel32.NewProc("GetModuleHandleW")
)

type rect struct{ L, T, R, B int32 }
type point struct{ X, Y int32 }
type placement struct {
	Length, Flags, ShowCmd uint32
	Min, Max               point
	Normal                 rect
}

const (
	swShowNormal    = 1
	swShowMaximized = 3
)

func getPlacement(hwnd uintptr) (placement, bool) {
	var p placement
	p.Length = uint32(unsafe.Sizeof(p))
	r, _, _ := procGetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&p)))
	return p, r != 0
}

// restorePlacement – położenie z poprzedniego uruchomienia, o ile mieści się na którymś monitorze.
func restorePlacement(hwnd uintptr) {
	w, ok := config.LoadWindow()
	if !ok {
		return
	}
	r := rect{int32(w.X), int32(w.Y), int32(w.X + w.W), int32(w.Y + w.H)}
	if m, _, _ := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&r)), 0 /* MONITOR_DEFAULTTONULL */); m == 0 {
		return // monitor odłączony – zostaje domyślne miejsce
	}
	p, ok := getPlacement(hwnd)
	if !ok {
		return
	}
	p.Normal = r
	p.ShowCmd = swShowNormal
	if w.Max {
		p.ShowCmd = swShowMaximized
	}
	procSetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&p)))
}

// watchPlacement – co sekundę: gdy okno się przesunęło albo zmieniło rozmiar, zapisz.
func watchPlacement(hwnd uintptr, stop <-chan struct{}) {
	var last config.Window
	for {
		select {
		case <-stop:
			return
		case <-time.After(time.Second):
		}
		p, ok := getPlacement(hwnd)
		if !ok || p.ShowCmd == 2 /* SW_SHOWMINIMIZED */ {
			continue
		}
		w := config.Window{X: int(p.Normal.L), Y: int(p.Normal.T), W: int(p.Normal.R - p.Normal.L), H: int(p.Normal.B - p.Normal.T), Max: p.ShowCmd == swShowMaximized}
		if w != last && w.W >= 400 && w.H >= 300 {
			config.SaveWindow(w)
			last = w
		}
	}
}

// setIcon – ikona z zasobów exe (rsrc nadaje grupie ikon pierwszy wolny numer, po manifeście).
func setIcon(hwnd uintptr) {
	h, _, _ := procGetModuleHandleW.Call(0)
	for _, sz := range []struct{ wparam, px uintptr }{{0, 16}, {1, 32}} { // ICON_SMALL, ICON_BIG
		for id := uintptr(1); id <= 4; id++ {
			ic, _, _ := procLoadImageW.Call(h, id, 1 /* IMAGE_ICON */, sz.px, sz.px, 0)
			if ic != 0 {
				procSendMessageW.Call(hwnd, 0x0080 /* WM_SETICON */, sz.wparam, ic)
				break
			}
		}
	}
}

func fatal(msg string) {
	t, _ := windows.UTF16PtrFromString("Baldur")
	m, _ := windows.UTF16PtrFromString(msg)
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x10)
	os.Exit(1)
}

func runWindow(app *core.App, nt *notifier) {
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus: true,
		DataPath:  filepath.Join(config.Dir(), "webview"),
		WindowOptions: webview2.WindowOptions{
			Title:  "Baldur " + core.Version[:3],
			Width:  1440,
			Height: 920,
			Center: true,
		},
	})
	if w == nil {
		fatal("Could not open the window. Baldur needs the Microsoft Edge WebView2 Runtime (included in Windows 10/11; otherwise: https://go.microsoft.com/fwlink/p/?LinkId=2124703).")
	}
	defer w.Destroy()
	hwnd := uintptr(w.Window())
	setIcon(hwnd)
	restorePlacement(hwnd)
	stop := make(chan struct{})
	defer close(stop)
	go watchPlacement(hwnd, stop)
	w.SetSize(900, 600, webview2.HintMin)

	_ = w.Bind("baldurCall", func(method, args string) (any, error) {
		res, err := dispatch(app, method, []byte(args))
		if err != nil {
			return nil, errors.New(err.Error())
		}
		if raw, ok := res.(json.RawMessage); ok {
			var v any
			_ = json.Unmarshal(raw, &v)
			return v, nil
		}
		return res, nil
	})
	cancel := nt.sub(func() {
		st := app.State()
		w.Dispatch(func() { w.Eval("window.onBaldurState && window.onBaldurState(" + string(st) + ")") })
	})
	defer cancel()
	w.SetHtml(ui.Page())
	w.Run()
}
