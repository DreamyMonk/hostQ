package panel

import (
	"log"
	"os"
	"strings"

	"github.com/DreamyMonk/hostQ/internal/system"
	"github.com/DreamyMonk/hostQ/internal/web"
)

// Visitors of a website behind Cloudflare arrive from Cloudflare's addresses.
// This tells Nginx to believe Cloudflare, and nobody else, about who they are, so
// that logs, statistics and blocked addresses are about the visitor.

var realIPPath = "/etc/nginx/conf.d/hostq-real-ip.conf"

func realIPConf() string {
	return "# hostQ managed. The addresses are those on https://www.cloudflare.com/ips/.\nset_real_ip_from " +
		strings.Join(web.CloudflareRanges, ";\nset_real_ip_from ") + ";\nreal_ip_header CF-Connecting-IP;\n"
}

// ensureRealIP leaves a server alone where somebody set this up already: Nginx
// then refuses the second one, and it is taken back.
func ensureRealIP() {
	old, err := os.ReadFile(realIPPath)
	if err == nil && string(old) == realIPConf() || !system.FileExists("/etc/nginx/conf.d") {
		return
	}
	had := err == nil
	if err = system.WriteFileAtomic(realIPPath, []byte(realIPConf()), 0644); err == nil {
		if err = testAndReloadNginx(); err != nil {
			if had {
				_ = system.WriteFileAtomic(realIPPath, old, 0644)
			} else {
				_ = os.Remove(realIPPath)
			}
		}
	}
	if err != nil {
		log.Printf("visitor addresses behind Cloudflare: %v", err)
	}
}
