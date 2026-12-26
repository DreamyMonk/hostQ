// Package certs reads what Certbot says, and explains in plain words why a certificate
// was not issued.
package certs

import (
	"regexp"
	"strconv"
	"time"
)

// Hostnames lists the names one certificate should cover: the domain, plus
// its www name and aliases when their DNS points at the same server. Nginx
// serves all of them over HTTPS, so any name left out shows visitors a
// certificate warning; but one name without working DNS would make Let's
// Encrypt refuse the whole request.
func Hostnames(domain string, aliases []string, lookup func(string) ([]string, error)) []string {
	names := []string{domain}
	main, err := lookup(domain)
	if err != nil {
		return names
	}
	same := map[string]bool{}
	for _, ip := range main {
		same[ip] = true
	}
	seen := map[string]bool{domain: true}
	for _, name := range append([]string{"www." + domain}, aliases...) {
		if seen[name] {
			continue
		}
		seen[name] = true
		ips, err := lookup(name)
		if err != nil {
			continue
		}
		for _, ip := range ips {
			if same[ip] {
				names = append(names, name)
				break
			}
		}
	}
	return names
}

var LineRe = regexp.MustCompile(`(?m)^\s*ssl_certificate(_key)?\s+"?([^;"\s]+)"?\s*;`)

func DaysLeft(block, expiry string) int {
	if match := regexp.MustCompile(`(?i)\((?:VALID:\s*)?(\d+)\s+days?\)`).FindStringSubmatch(block); len(match) > 1 {
		days, _ := strconv.Atoi(match[1])
		return days
	}
	match := regexp.MustCompile(`(\d{4}-\d{2}-\d{2})(?:\s+(\d{2}:\d{2}:\d{2}))?`).FindStringSubmatch(expiry)
	if len(match) < 2 {
		return 0
	}
	stamp := match[1] + "T23:59:59Z"
	if len(match) > 2 && match[2] != "" {
		stamp = match[1] + "T" + match[2] + "Z"
	}
	expiresAt, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		return 0
	}
	days := int(time.Until(expiresAt).Hours() / 24)
	if time.Until(expiresAt) > 0 && time.Until(expiresAt).Hours() > float64(days*24) {
		days++
	}
	if days < 0 {
		return 0
	}
	return days
}

func Status(days int) string {
	if days < 7 {
		return "critical"
	}
	if days < 30 {
		return "expiring"
	}
	return "valid"
}
