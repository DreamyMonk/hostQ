package panel

import (
	"fmt"
	"path/filepath"

	"github.com/DreamyMonk/hostQ/internal/system"
)

// Every website with the page cache has a store of its own. In one for all, a search
// engine that reads one website pushes out the pages of the others.
//
// The one for all is still declared, because websites with older settings use it.

var pageStorePrefix = system.Env("HOSTQ_PAGE_STORE", "/var/cache/nginx/hostq-site-")

func pageStore(domain string) string { return pageStorePrefix + domain }

func pageZone(domain string) string { return "hostq_" + domain }

// pageStoreLine declares the store. Nginx makes the folder.
func (a *App) pageStoreLine(domain string) string {
	return fmt.Sprintf("fastcgi_cache_path %s levels=1:2 keys_zone=%s:2m inactive=60m max_size=%dm use_temp_path=off;\n",
		filepath.ToSlash(pageStore(domain)), pageZone(domain), a.pageStoreMB(domain))
}

// pageStoreMB shares a tenth of the disk. A page that nobody opens goes after an hour, so
// that the stores are hardly ever full at the same time.
func (a *App) pageStoreMB(domain string) int {
	n := 1
	for _, m := range a.listSiteMeta() {
		if m.Cache && m.Domain != domain {
			n++
		}
	}
	_, total, ok := diskUsage("/")
	if !ok {
		return 512
	}
	return shareOfDisk(int(total>>20), n)
}

func shareOfDisk(diskMB, sites int) int {
	return system.Min(system.Max(diskMB/10/sites, 128), 512)
}

// pageStores are the folders that can hold pages of a website.
func pageStores(domain string) []string { return []string{pageStore(domain), fastcgiCacheDir} }

// allPageStores are those of all websites.
func allPageStores() []string {
	found, _ := filepath.Glob(pageStorePrefix + "*")
	return append(found, fastcgiCacheDir)
}

// clearAllPages works as the user of Nginx, which owns the files.
func clearAllPages() error {
	for _, dir := range allPageStores() {
		if !system.FileExists(dir) {
			continue
		}
		if _, err := asWebShell("/", "", `find "$1" -type f -delete`, dir); err != nil {
			return err
		}
	}
	return nil
}
