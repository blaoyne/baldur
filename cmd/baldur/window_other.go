//go:build !windows

package main

import (
	"fmt"
	"os"

	"github.com/blaoyne/baldur/internal/core"
)

func runWindow(app *core.App, nt *notifier) {
	fmt.Fprintln(os.Stderr, tr("Okno jest tylko na Windows – uruchom z -dev 127.0.0.1:8080"))
	os.Exit(2)
}
