package panel

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/distro"
)

func TestFTPSettingsOnRocky(t *testing.T) {
	here, dir := distro.Here, ftpDir
	t.Cleanup(func() { distro.Here, ftpDir = here, dir })
	distro.Here, ftpDir = distro.RHEL, t.TempDir()
	if ftpInstalled() {
		t.Error("it is not installed")
	}
	put(t, filepath.Join(ftpDir, "pure-ftpd.conf"), "PAMAuthentication yes\n")
	if !ftpInstalled() {
		t.Error("it is installed")
	}
	for i := 0; i < 2; i++ {
		if err := writeFTPFile(); err != nil {
			t.Fatal(err)
		}
	}
	now, _ := os.ReadFile(ftpPath("pure-ftpd.conf"))
	old, _ := os.ReadFile(ftpPath("pure-ftpd.conf.hostq-orig"))
	if string(old) != "PAMAuthentication yes\n" {
		t.Errorf("the first version is lost: %q", old)
	}
	for _, want := range []string{"\nTLS 2\n", "\nNoAnonymous yes\n", "\nChrootEveryone yes\n", "\nPAMAuthentication no\n", "\nUnixAuthentication no\n", "\nPassivePortRange 30000 30049\n", "hostq.pdb\n"} {
		if !strings.Contains(string(now), want) {
			t.Errorf("%q is missing", want)
		}
	}
}
