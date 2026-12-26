//go:build !linux

package panel

import (
	"errors"
	"net/http"
)

func (a *App) serveSplit(h http.Handler) error { return a.servePanel(h) }
func frontMain() error                         { return errors.New("this part runs on Linux only") }
