package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestServerFactsParsing(t *testing.T) {
	for _, c := range [][2]string{
		{parseOSName("NAME=\"Ubuntu\"\nPRETTY_NAME=\"Ubuntu 24.04.3 LTS\"\n"), "Ubuntu 24.04.3 LTS"},
		{parseCPUModel("processor\t: 0\nmodel name\t: AMD EPYC  7543 32-Core\nmodel name\t: other\n"), "AMD EPYC 7543 32-Core"},
		{parseCPUModel("processor\t: 0\nBogoMIPS\t: 50.00\n"), ""},
		{parseSwap("SwapTotal: 0 kB\nSwapFree: 0 kB\n"), "None. Add 2 GB with: sudo hostq add-swap"},
		{parseSwap(""), ""},
		{parseSwap("SwapTotal: 2097152 kB\nSwapFree: 1048576 kB\n"), humanSize(1<<30) + " of " + humanSize(2<<30) + " used"},
		{parseToolVersion("nginx version: nginx/1.24.0 (Ubuntu)"), "1.24.0"},
		{parseToolVersion("mariadb from 12.3.1-MariaDB, client 15.2 for debian-linux-gnu (x86_64)"), "MariaDB 12.3.1"},
		{parseToolVersion("mysql  Ver 15.1 Distrib 10.11.8-MariaDB, for debian-linux-gnu"), "MariaDB 10.11.8"},
		{parseToolVersion("certbot 2.9.0"), "2.9.0"},
	} {
		if c[0] != c[1] {
			t.Errorf("got %q, want %q", c[0], c[1])
		}
	}
}

func TestMonitoringShowsServerDetails(t *testing.T) {
	w := httptest.NewRecorder()
	updateTestApp(t).monitoring(w, httptest.NewRequest("GET", "/monitoring", nil))
	for _, want := range []string{"Server details", "Hostname", "Processor", "<td>hostQ</td><td>" + panelVersion} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("page lacks %q", want)
		}
	}
}
