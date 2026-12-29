package panel

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/certs"
)

// MoveRow is one line of the page.
type MoveRow struct {
	MoveSite
	Blocked string // why it cannot be copied
	PHPHere bool
	OldPHP  bool // hostQ does not have that version at all
}

// moving is the page Move websites here.
func (a *App) moving(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		msg, err := a.moveAction(r)
		if err != nil {
			w.Header().Set(resultHeader, "failed")
			msg = "Failed: " + strings.TrimSuffix(err.Error(), ".") + "."
		}
		http.Redirect(w, r, "/move?output="+queryEscape(msg), http.StatusSeeOther)
		return
	}
	m := a.moveNow()
	rows, waiting, running := []MoveRow{}, 0, false
	for _, s := range m.Sites {
		if m.Closed && !s.Ours { // of a move that has ended
			continue
		}
		row := MoveRow{MoveSite: s, PHPHere: phpInstalled(s.PHP), OldPHP: oldPHPRe.MatchString(s.PHP)}
		if !s.Ours && !m.Closed {
			row.Blocked = a.copyBlocked(s)
		}
		if s.State == moveCopied {
			waiting++
		}
		running = running || s.Working()
		rows = append(rows, row)
	}
	address := ""
	for _, ip := range certs.PublicIPs() {
		if address == "" || strings.Contains(address, ":") && !strings.Contains(ip, ":") {
			address = ip // IPv4 if there is one: every visitor can reach it
		}
	}
	open := m.Address != "" && !m.Closed
	a.render(w, "moving", map[string]any{
		"Title": "Move websites here", "Output": r.URL.Query().Get("output"),
		"Move": m, "Rows": rows, "Open": open, "Waiting": waiting, "Running": running || m.Busy, "Here": address,
	})
}

func (a *App) moveAction(r *http.Request) (string, error) {
	domain := r.FormValue("domain")
	switch action := r.FormValue("action"); action {
	case "start":
		port, err := strconv.Atoi(strings.TrimSpace(r.FormValue("port")))
		if err != nil {
			return "", errors.New("the port is a number, usually 22")
		}
		if err := a.startMove(r.FormValue("address"), port); err != nil {
			return "", err
		}
		a.audit("move.start", "success", a.moveNow().Address)
		return "Now run the line on the old server.", nil
	case "look":
		ctx, stop := context.WithTimeout(context.Background(), 10*time.Minute)
		defer stop()
		if err := a.lookAtOld(ctx); err != nil {
			return "", err
		}
		return "Connected to the old server.", nil
	case "copy":
		_ = r.ParseForm()
		if err := a.copyWebsites(r.Form["domains"]); err != nil {
			return "", err
		}
		return "The copy has started. You can leave this page.", nil
	case "stop":
		a.stopCopy()
		return "The copy stops.", nil
	case "live", "live-anyway":
		return a.goLive(domain, action == "live-anyway")
	case "end":
		ctx, stop := context.WithTimeout(context.Background(), time.Minute)
		defer stop()
		msg, err := a.endMove(ctx)
		if err == nil {
			a.audit("move.end", "success", "")
		}
		return msg, err
	}
	return "", errUnknownAction
}
