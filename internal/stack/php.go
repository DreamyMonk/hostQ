package stack

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/scripts"
)

var PHPMinSafe = map[string]string{
	"8.2": "8.2.37",
	"8.3": "8.3.38",
	"8.4": "8.4.29",
	"8.5": "8.5.14",
	"8.6": "8.6.1",
}

// PHPSecurityEnds is when php.net stops shipping security fixes for a branch.
var PHPSecurityEnds = map[string]string{
	"8.2": "2026-12-31",
	"8.3": "2027-12-31",
	"8.4": "2028-12-31",
	"8.5": "2029-12-31",
	"8.6": "2030-12-31",
}

// PHPBranchesKnown is every PHP branch we look for on disk; anything not in
// PHPMinSafe is past end of life.
var PHPBranchesKnown = []string{"7.4", "8.0", "8.1", "8.2", "8.3", "8.4", "8.5", "8.6"}

func PHPRunningVersion(branch string) string {
	bin := distro.Here.PHPCommand(branch)
	if _, err := exec.LookPath(bin); err != nil {
		bin = distro.Here.PHPDaemon(branch)
		if _, err := exec.LookPath(bin); err != nil {
			return ""
		}
		out, err := exec.Command(bin, "-v").Output()
		if err != nil {
			return ""
		}
		m := regexp.MustCompile(`PHP ([0-9.]+)`).FindStringSubmatch(string(out))
		if len(m) < 2 {
			return ""
		}
		return m[1]
	}
	out, err := exec.Command(bin, "-r", "echo PHP_VERSION;").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func InstalledFPMBranches() []string {
	out := []string{}
	for _, br := range PHPBranchesKnown {
		if _, err := os.Stat(distro.Here.PHPSettings(br)); err == nil {
			out = append(out, br)
		}
	}
	return out
}

var reOldPHPSource = regexp.MustCompile(`(?m)^\s*(?:deb|URIs:)\s.*ondrej/php/ubuntu`)

// OldPHPSource is true while the server gets PHP from the Launchpad PPA that was
// frozen on 20 Nov 2026. `apt-get update` even fails with it on servers that
// used it before, because its label changed.
func OldPHPSource(dir string) bool {
	for _, g := range []string{"*.list", "*.sources"} {
		files, _ := filepath.Glob(filepath.Join(dir, g))
		for _, f := range files {
			if data, err := os.ReadFile(f); err == nil && reOldPHPSource.Match(data) {
				return true
			}
		}
	}
	return false
}

// phpSourceScript is shared with install.sh.
var phpSourceScript = scripts.PHPSource

// SwitchPHPSource replaces the frozen PPA by the maintainer's new source. A
// failure leaves the old one, and the update goes on with what there is.
func SwitchPHPSource(w io.Writer) {
	if !OldPHPSource(AptLists) {
		return
	}
	fmt.Fprintln(w, "\n== PHP source ==")
	cmd := exec.Command("bash", "-c", strings.ReplaceAll(phpSourceScript, "\r\n", "\n"), "hostq-php-source", "switch")
	cmd.Stdout, cmd.Stderr = w, w
	if err := cmd.Run(); err != nil {
		fmt.Fprintln(w, "The PHP source was not changed: "+err.Error())
	}
}

var rePHPBranch = regexp.MustCompile(`(?m)^php(\d+\.\d+)(?:-|$)`)

// NewPHPPins are apt preferences that keep out every PHP version of which nothing
// is installed. `available` has one package name on each line.
func NewPHPPins(installed []string, available string) string {
	seen := map[string]bool{}
	for _, m := range rePHPBranch.FindAllStringSubmatch(strings.Join(installed, "\n"), -1) {
		seen[m[1]] = true
	}
	pins := []string{}
	for _, m := range rePHPBranch.FindAllStringSubmatch(available, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			pins = append(pins, "Package: php"+m[1]+"*\nPin: release *\nPin-Priority: -1\n")
		}
	}
	sort.Strings(pins)
	return strings.Join(pins, "\n")
}

// UpgradeWithoutNewPHP runs apt-get so that it does not bring a new PHP version.
// Packages like php-mysql, which phpMyAdmin needs, always want the newest one.
// The preferences are for this one command; the server keeps its own.
func UpgradeWithoutNewPHP(w io.Writer, pkgs, args []string) error {
	names, err := exec.Command("apt-cache", "pkgnames", "php").Output()
	if err != nil {
		return err
	}
	f, err := os.CreateTemp("", "hostq-apt-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	own, _ := os.ReadFile("/etc/apt/preferences")
	_, err = f.WriteString(string(own) + "\n\n" + NewPHPPins(pkgs, string(names)))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return RunLogged(w, "apt-get", append([]string{"-o", "Dir::Etc::Preferences=" + f.Name()}, args...)...)
}
