package panel

import (
	"bytes"
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/remote"
)

func TestOldRcloneIsOfferedAnUpdate(t *testing.T) {
	a := updateTestApp(t)
	for version, want := range map[string]bool{"rclone v1.53.3-DEV": true, "rclone v1.60.1-DEV": false} {
		var page bytes.Buffer
		if err := a.tpl.ExecuteTemplate(&page, "backupstorage", map[string]any{"Rclone": true, "RcloneVersion": version, "TooOld": remote.RcloneTooOld(version)}); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(page.String(), `value="rclone-update"`) != want || want && !strings.Contains(page.String(), "version "+remote.RcloneRelease) {
			t.Errorf("%s: the button is shown: %v", version, !want)
		}
	}
}
