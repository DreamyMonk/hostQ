package panel

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestReleaseSignature signs a release with the real script and lets the real
// updater look at it.
func TestReleaseSignature(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil || exec.Command(bash, "-c", "command -v git ssh-keygen sha256sum diff").Run() != nil {
		t.Skip("needs bash, git and ssh-keygen")
	}
	dir := t.TempDir()
	posix := filepath.ToSlash(dir)
	if len(posix) > 1 && posix[1] == ':' {
		posix = "/" + strings.ToLower(posix[:1]) + posix[2:]
	}
	updater := strings.ReplaceAll(readRepoFile(t, "scripts", "hostq-update.sh"), "\r\n", "\n")
	signerRe := regexp.MustCompile(`(?m)^SIGNER=".*"$`)
	if len(signerRe.FindAllString(updater, -1)) != 1 {
		t.Fatal("the key of the makers has to be in one place")
	}
	put(t, filepath.Join(dir, "updater"), strings.TrimSuffix(strings.TrimSpace(updater), "main \"$@\"\nexit 0"))
	put(t, filepath.Join(dir, "sign.sh"), strings.ReplaceAll(readRepoFile(t, "scripts", "sign-release.sh"), "\r\n", "\n"))
	put(t, filepath.Join(dir, "test.sh"), `set -eu
D="$1"; cd "$D"; export HOSTQ_RELEASE_KEY="$D/key" GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 HOSTQ_KEYGEN=ssh-keygen # that of Windows wants a protected folder
ssh-keygen -q -t ed25519 -N "" -C x -f key; ssh-keygen -q -t ed25519 -N "" -C x -f other
mkdir -p r/scripts; cd r; git init -q .; git config user.name x; git config user.email x@example.com; git config core.autocrlf true
printf 'var panelVersion = "v1.1.0"\r\n' > version.go; echo hi > "a file.txt"; printf 'RELEASE* -text\nBINARIES -text\n' > .gitattributes
printf 'echo "$1 amd" > "$2/hostq-panel-linux-amd64"; echo "$1 arm" > "$2/hostq-panel-linux-arm64"\n' > scripts/build-release.sh
cp ../sign.sh scripts/sign-release.sh; echo "SIGNER=\"$(cut -d' ' -f1,2 ../key.pub)\"" > scripts/hostq-update.sh
git add -A 2>/dev/null; git commit -qm x
bash scripts/sign-release.sh v1.1.0 >/dev/null 2>&1; git add -A 2>/dev/null; git commit -qm signed
[ "$(cat BINARIES)" = "$(echo v1.1.0 amd | sha256sum | cut -c1-64)  hostq-panel-linux-amd64
$(echo v1.1.0 arm | sha256sum | cut -c1-64)  hostq-panel-linux-arm64" ] || { echo "BINARIES is wrong:"; cat BINARIES; }
bash scripts/sign-release.sh v1.1.0 >/dev/null 2>&1; [ -z "$(git status --porcelain -- . ':!RELEASE.sig')" ] || echo "signing again gives something else"
git checkout -q -- .
bash scripts/sign-release.sh v1.2.0 >/dev/null 2>&1 && echo "signed a version that this is not"
cd ..; git -C r -c core.autocrlf=false archive --prefix=r/ -o "$D/good.tar" HEAD
. ./updater; trap - EXIT; set +e
SIGNER="$(cut -d' ' -f1,2 key.pub)"; TAG=v1.1.0
check() { WORK="$D/w"; rm -rf "$WORK"; mkdir "$WORK"; gzip -c "$2" > "$WORK/a.tgz"; if out="$(signed_by_us "$WORK/a.tgz" "$WORK/src" 2>&1)"; then echo "$1: valid"; else echo "$1: $out"; fi; }
change() { rm -rf c; mkdir c; tar -xf good.tar -C c; (cd c/r; eval "$2"); tar -cf bad.tar -C c r; check "$1" bad.tar; }
check good good.tar
change changed 'echo evil >> version.go'
change added 'echo evil > init.go'
change hidden 'mkdir -p .x; echo evil > .x/y'
change removed 'rm "a file.txt"'
change unsigned 'rm RELEASE.sig'
change program 'sed -i s/^./x/ BINARIES'
change relisted 'echo evil >> version.go; { head -1 RELEASE; grep -v version.go RELEASE | tail -n +2; echo "$(sha256sum < version.go | cut -c1-64)  version.go"; } > R; mv R RELEASE'
change otherkey 'rm RELEASE.sig; ssh-keygen -q -Y sign -f ../../other -n hostq-release RELEASE 2>/dev/null'
change otherpurpose 'rm RELEASE.sig; ssh-keygen -q -Y sign -f ../../key -n file RELEASE 2>/dev/null'
rm -rf c; mkdir c; tar -xf good.tar -C c; python3 -c 1 2>/dev/null; ln -s /etc/passwd c/r/link 2>/dev/null && [ -L c/r/link ] && { tar -cf bad.tar -C c r; check link bad.tar; } || echo "link: It holds something other than files."
rm -rf c; mkdir c; tar -xf good.tar -C c; ln -s /etc/passwd c/r/0 2>/dev/null; mkdir c/r/z; for i in $(seq 400); do : > c/r/z/a-long-name-so-that-the-list-does-not-fit-into-a-pipe-$i-$i-$i-$i-$i-$i-$i-$i-$i-$i-$i-$i-$i-$i-$i-$i-$i-$i-$i-$i-$i-$i-$i-$i-$i-$i; done
if [ -L c/r/0 ]; then tar -cf bad.tar -C c r; check early bad.tar; else echo "early: It holds something other than files."; fi
TAG=v1.0.0; check older good.tar
`)
	out, err := exec.Command(bash, posix+"/test.sh", posix).CombinedOutput()
	want := `good: valid
changed: version.go: FAILED
sha256sum: WARNING: 1 computed checksum did NOT match
Files were changed.
added: It holds files that are not signed.
hidden: It holds files that are not signed.
removed: sha256sum: 'a file.txt': No such file or directory
a file.txt: FAILED open or read
sha256sum: WARNING: 1 listed file could not be read
Files were changed.
unsigned: It has no signature.
program: BINARIES: FAILED
sha256sum: WARNING: 1 computed checksum did NOT match
Files were changed.
relisted: The signature is wrong.
otherkey: The signature is wrong.
otherpurpose: The signature is wrong.
link: It holds something other than files.
early: It holds something other than files.
older: The signature belongs to another version.
`
	if err != nil || string(out) != want {
		t.Errorf("%v\n%s", err, out)
	}
	if strings.Contains(readRepoFile(t, "scripts", "sign-release.sh"), "PRIVATE KEY") {
		t.Error("the key itself does not belong here")
	}
	_ = os.Remove(filepath.Join(dir, "key"))
}

// The script for new servers has to check a release exactly as the updater does.
func TestNewServersCheckTheSignature(t *testing.T) {
	read := func(name string) string {
		return strings.ReplaceAll(readRepoFile(t, "scripts", name), "\r\n", "\n")
	}
	get, updater := read("get.sh"), read("hostq-update.sh")
	for _, part := range []string{`(?m)^SIGNER=.*$`, `(?ms)^signed_by_us\(\) \{.*?^\}$`} {
		re := regexp.MustCompile(part)
		if a, b := re.FindString(get), re.FindString(updater); a == "" || a != b {
			t.Errorf("get.sh and hostq-update.sh differ in %s", part)
		}
	}
	if !strings.HasSuffix(get, "\nmain\n") {
		t.Error("a script that was only half downloaded must do nothing")
	}
}
