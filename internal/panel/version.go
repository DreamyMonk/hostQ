package panel

import (
	"regexp"
	"strconv"
)

// panelVersion is the release that runs, see version.go in the root folder.
var panelVersion = "v0.0.0"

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
