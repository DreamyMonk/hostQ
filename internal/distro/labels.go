package distro

import (
	"os"
	"os/exec"
)

// Relabel gives folders that were just made the SELinux label that the rules of
// scripts/hostq-rhel.sh say. New files in them get it by themselves. Without SELinux
// there is nothing to do.
func Relabel(folders ...string) {
	if !Here.UsesDNF() {
		return
	}
	if _, err := os.Stat("/sys/fs/selinux/enforce"); err != nil {
		return
	}
	_ = exec.Command("restorecon", folders...).Run()
}
