package panel

import (
	"os"
	"regexp"
)

// The tests run as the release that version.go in the root folder names.
func init() {
	data, _ := os.ReadFile("../../version.go")
	if m := regexp.MustCompile(`panelVersion = "(v[0-9.]+)"`).FindSubmatch(data); m != nil {
		panelVersion = string(m[1])
	}
}
