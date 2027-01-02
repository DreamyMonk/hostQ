package panel

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/system"
)

const (
	uninstallWord    = "uninstall"
	uninstallAllWord = "delete everything"

	serverBackups = "/var/backups/hostq"
)

// uninstallRun starts the programs of the server; tests replace it.
var uninstallRun = func(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return system.CommandError(out, err)
	}
	return nil
}

// runUninstall is `hostq uninstall`. The websites stay online without hostQ. With
// --all they are deleted too, with their databases and backups. It asks for a word,
// so that a wrong key or a command from the history cannot do it.
func (a *App) runUninstall(args []string, in io.Reader, out io.Writer) error {
	all := false
	for _, arg := range args {
		if arg != "--all" {
			return fmt.Errorf("hostq uninstall does not know %q. Use it alone, or with --all to delete the websites too", arg)
		}
		all = true
	}
	sites, databases, kept := []Site{}, []string{}, []string{}
	for _, m := range a.listSiteMeta() {
		if site, ok := a.findSite(m.Domain); ok {
			sites = append(sites, site)
		}
		if m.Locked && !all {
			return fmt.Errorf("the code of %s is locked, and only hostQ can update a locked WordPress. Unlock it in the panel first: Web server > Lock code", m.Domain)
		}
	}
	if all && len(sites) > 0 {
		names, err := databaseNames()
		if err != nil {
			return fmt.Errorf("nothing was changed, because the database server does not answer: %w", err)
		}
		for _, site := range sites {
			for _, db := range a.databasesOf(site, names) {
				if a.ownsDatabase(site.Domain, db) {
					databases = append(databases, db)
				} else {
					kept = append(kept, db) // only named in the settings of the website
				}
			}
		}
	}

	word := uninstallWord
	if all {
		word = uninstallAllWord
		domains := []string{}
		for _, s := range sites {
			domains = append(domains, s.Domain)
		}
		fmt.Fprintf(out, "This DELETES, and nothing can bring it back:\n"+
			"  - the websites and their files: %s\n  - their databases: %s\n"+
			"  - all backups on this server, in %s\n  - hostQ, its settings and its customers\n\n",
			listOr(domains, "none"), listOr(databases, "none"), serverBackups)
		fmt.Fprint(out, "These stay: copies of backups in other places, HTTPS certificates, databases that\n"+
			"hostQ did not make, and Nginx, PHP and MariaDB with their settings.\n")
		if len(kept) > 0 {
			fmt.Fprintf(out, "Your websites use such databases: %s\n", strings.Join(kept, ", "))
		}
		fmt.Fprintln(out)
	} else {
		fmt.Fprintf(out, "This removes the panel. %d websites stay online, with their databases, scheduled tasks,\n"+
			"SFTP logins and certificates. Backups stay in %s, and the settings in\n%s, in case you install hostQ again.\n\n"+
			"Without hostQ nobody makes backups, repairs services, blocks attackers or opens\n"+
			"phpMyAdmin. The page cache is switched off, because nobody would clear it.\n\n",
			len(sites), serverBackups, a.cfg.DataDir)
	}
	fmt.Fprintf(out, "Type  %s  to go on: ", word)
	answer, _ := bufio.NewReader(in).ReadString('\n')
	if strings.TrimSpace(answer) != word {
		fmt.Fprintln(out, "\nNothing was changed.")
		return nil
	}
	fmt.Fprintln(out)

	problems := 0
	step := func(what string, err error) {
		if err != nil {
			problems++
			fmt.Fprintf(out, "[!!] %s: %v\n", what, err)
			return
		}
		fmt.Fprintln(out, "[ok] "+what)
	}
	if err := uninstallRun("systemctl", "disable", "--now", "hostq-panel"); err != nil {
		return fmt.Errorf("the panel could not be stopped, so nothing was removed: %w", err)
	}
	fmt.Fprintln(out, "[ok] The panel was stopped")

	a.withConfigLock(func() {
		if all {
			for _, site := range sites {
				_, err := a.deleteSite(site)
				step("Website "+site.Domain, err)
			}
			for _, db := range databases {
				step("Database "+db, a.dropDatabase(db))
			}
			if ftpOn() { // there is nobody left who could sign in
				step("FTP is off", turnFTPOff())
			}
		} else {
			for _, site := range sites {
				a.letGo(site, step)
			}
		}
		s := a.loadFilter()
		s.Blocks, s.Waves = nil, nil
		step("No address is blocked any more", a.applyFilter(s, time.Now()))
		dropPMAPools("")
	})
	step("The files of deleted websites are gone", a.emptyTrash())

	gone := []string{
		"/etc/systemd/system/hostq-panel.service", "/etc/systemd/system/hostq-panel.service.d",
		"/etc/cron.d/hostq-backups", panelVhostLink, panelVhostPath, "/run/hostq-front", "/var/lib/hostq-pma",
		"/opt/hostq", "/usr/local/bin/hostq-update", "/usr/local/bin/hostq", "/usr/local/bin/hostq-panel", "/usr/local/bin/hostq-panel.prev",
	}
	for link, program := range sudoLinks(distro.Here) {
		if to, err := os.Readlink(onServer(link)); err == nil && to == program {
			gone = append(gone, link)
		}
	}
	if all {
		gone = append(gone, tunnelConf, tunnelUnit, a.noWebsitePath(), hostqCronFile, "/var/lib/hostq-cache", acmeDir, "/var/lib/hostq-redis", appRunDir, nodeBase, distro.Here.ApacheDir+"/hostq-sites", "/var/cache/hostq", serverBackups)
	}
	var err error
	for _, path := range gone {
		if e := os.RemoveAll(onServer(path)); err == nil {
			err = e
		}
	}
	if all { // last, because the steps before read the settings
		if e := os.RemoveAll(a.cfg.DataDir); err == nil {
			err = e
		}
	}
	step("The files of hostQ were deleted", err)
	_ = uninstallRun("systemctl", "daemon-reload")
	for _, user := range []string{"hostq-web", "hostq-pma"} {
		_ = uninstallRun("userdel", user) // it may not exist
	}
	closePanelPort()
	step("Nginx accepts its settings", testAndReloadNginx())

	if problems > 0 {
		return errors.New("hostQ was removed, but not everything worked. Look at the lines with [!!]")
	}
	fmt.Fprintln(out, "\nhostQ was removed.")
	return nil
}

// letGo ends what only a running panel can look after on a website that stays.
func (a *App) letGo(site Site, step func(string, error)) {
	if c := a.loadCF(site.Domain); c.On() {
		if !c.AttackUntil.IsZero() {
			_, err := a.cfAttackOff(site.Domain, c)
			step("Under Attack mode at Cloudflare is off: "+site.Domain, err)
		}
		if c.Edge {
			step("Cloudflare does not keep pages any more: "+site.Domain, c.DropEdgeRule(site.Domain))
		}
	}
	if site.Cache {
		step("The page cache is off: "+site.Domain, a.writeNginxSite(site.Domain, site.Root, false, site.PHPVersion))
	}
}

// closePanelPort removes the firewall rule that the installer made for the panel.
func closePanelPort() {
	if usesFirewalld() {
		_ = changeFirewalld("--remove-service=" + panelService)
		_ = os.Remove(onServer("/etc/firewalld/services/" + panelService + ".xml"))
		return
	}
	text, err := exec.Command("ufw", "status").Output()
	if err != nil {
		return
	}
	for _, port := range panelPorts(string(text)) {
		_ = uninstallRun("ufw", "delete", "allow", port)
	}
}

// panelPorts finds the ports with the comment of the installer.
func panelPorts(status string) []string {
	ports, seen := []string{}, map[string]bool{}
	for _, line := range strings.Split(status, "\n") {
		f := strings.Fields(line)
		if len(f) > 0 && strings.HasSuffix(strings.TrimSpace(line), "# hostQ") && !seen[f[0]] {
			seen[f[0]] = true
			ports = append(ports, f[0])
		}
	}
	return ports
}

func listOr(list []string, none string) string {
	if len(list) == 0 {
		return none
	}
	return strings.Join(list, ", ")
}
