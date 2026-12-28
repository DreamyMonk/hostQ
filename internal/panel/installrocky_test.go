package panel

import (
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

// The default website of Rocky's Nginx answers for every unknown name. It has to go,
// and the folders of hostQ have to be read, each once.
func TestInstallerRewritesNginxOfRocky(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash")
	}
	script := strings.ReplaceAll(readRepoFile(t, "scripts/hostq-rhel.sh"), "\r", "")
	part := regexp.MustCompile(`(?ms)^nginx_conf\(\) \{.*?^\}`).FindString(script)
	cmd := exec.Command(bash, "-c", part+"\nnginx_conf")
	cmd.Stdin = strings.NewReader("user nginx;\nevents {\n    worker_connections 1024;\n}\nhttp {\n    include /etc/nginx/conf.d/*.conf;\n    server {\n        listen 80;\n        location / { root /x; }\n    }\n#    server {\n#    }\n}\n")
	out, err := cmd.CombinedOutput()
	const want = "user nginx;\ninclude /etc/nginx/modules-enabled/*.conf;\n\nevents {\n    worker_connections 1024;\n}\nhttp {\n    include /etc/nginx/conf.d/*.conf;\n#    server {\n#    }\n    include /etc/nginx/sites-enabled/*;\n}\n"
	if err != nil || string(out) != want {
		t.Errorf("%v\n%s", err, out)
	}
}
