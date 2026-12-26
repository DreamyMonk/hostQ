package panel

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// TestSwapScript runs the real script with its system commands replaced.
func TestSwapScript(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil || exec.Command(bash, "-c", "awk 1 </dev/null && df -Pm / && du --version").Run() != nil {
		t.Skip("needs bash")
	}
	const header = "Filename Type Size Used Priority\n"
	for _, c := range []struct {
		name, size, swaps, free, swapon string
		container, ok, made             bool
	}{
		{"new server", "", header, "20000", "0", false, true, true},
		{"has swap", "", header + "/dev/sda2 partition 1 0 -2\n", "20000", "0", false, true, false},
		{"container", "", header, "20000", "0", true, true, false},
		{"turned off", "0", header, "20000", "0", false, true, false},
		{"disk nearly full", "", header, "2000", "0", false, false, false},
		{"swapon refused", "", header, "20000", "1", false, false, false},
		{"bad size", "2G; id", header, "20000", "0", false, false, false},
	} {
		c := c
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			posix := filepath.ToSlash(dir)
			if len(posix) > 1 && posix[1] == ':' {
				posix = "/" + strings.ToLower(posix[:1]) + posix[2:]
			}
			put := func(name, text string) {
				p := filepath.Join(dir, name)
				_ = os.MkdirAll(filepath.Dir(p), 0755)
				if err := os.WriteFile(p, []byte(text), 0755); err != nil {
					t.Fatal(err)
				}
			}
			container := "1"
			if c.container {
				container = "0"
			}
			const fstab = "UUID=1 / ext4 defaults 0 1" // no newline at the end
			put("fstab", fstab)
			put("swaps", c.swaps)
			put("stub/systemd-detect-virt", "#!/bin/sh\nexit "+container+"\n")
			put("stub/df", "#!/bin/sh\necho 'Filesystem 1M Used Available Use Mounted'\necho 'x 1 1 "+c.free+" 1% /'\n")
			put("stub/fallocate", "#!/bin/sh\necho \"$2\" > \"$3\"\n")
			put("stub/dd", "#!/bin/sh\nfor a; do case $a in of=*) echo dd > \"${a#of=}\";; esac; done\n")
			put("stub/mkswap", "#!/bin/sh\nexit 0\n")
			put("stub/swapon", "#!/bin/sh\nexit "+c.swapon+"\n")
			put("stub/swapoff", "#!/bin/sh\nexit 0\n")
			put("run.sh", strings.NewReplacer("$EUID -ne 0", "0 -ne 0", `"/hostq.swap"`, `"`+posix+`/hostq.swap"`, "/etc/fstab", posix+"/fstab", "/proc/swaps", posix+"/swaps").Replace(strings.ReplaceAll(swapScript, "\r\n", "\n")))
			run := func() (string, error) {
				out, err := exec.Command(bash, "-c", `export PATH="$1/stub:$PATH"; exec bash "$1/run.sh" ${2:+"$2"}`, "x", posix, c.size).CombinedOutput()
				return string(out), err
			}
			out, err := run()
			if (err == nil) != c.ok {
				t.Errorf("%v: %s", err, out)
			}
			table := readFile(t, filepath.Join(dir, "fstab"))
			if !c.made {
				if system.FileExists(filepath.Join(dir, "hostq.swap")) || table != fstab {
					t.Errorf("something was changed: %q\n%s", table, out)
				}
				return
			}
			want := fstab + "\n" + posix + "/hostq.swap none swap sw,nofail 0 0\n"
			if table != want || strings.TrimSpace(readFile(t, filepath.Join(dir, "hostq.swap"))) != "2048M" {
				t.Errorf("fstab %q\n%s", table, out)
			}
			// Running it again must not add a second line.
			if out, err := run(); err != nil || readFile(t, filepath.Join(dir, "fstab")) != want {
				t.Errorf("second run: %v %s", err, out)
			}
		})
	}
	if !strings.Contains(readFile(t, "../../install.sh"), `scripts/hostq-swap.sh" "${HOSTQ_SWAP_MB:-2048}"`) {
		t.Error("install.sh does not create swap")
	}
}
