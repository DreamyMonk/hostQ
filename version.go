package main

import (
	"regexp"
	"strconv"
)

// panelVersion is the release this source belongs to. Raise it together with
// the tag. hostq-update also sets it at build time from the tag it installs.
var panelVersion = "v0.15.3"

var releaseTagRe = regexp.MustCompile(`^v(\d{1,6})\.(\d{1,6})\.(\d{1,6})$`)

// newerVersion reports whether release a is newer than b. Anything that is not
// a plain vX.Y.Z release never counts as newer.
func newerVersion(a, b string) bool {
	x, y := releaseTagRe.FindStringSubmatch(a), releaseTagRe.FindStringSubmatch(b)
	if x == nil || y == nil {
		return false
	}
	for i := 1; i <= 3; i++ {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		if m != n {
			return m > n
		}
	}
	return false
}
