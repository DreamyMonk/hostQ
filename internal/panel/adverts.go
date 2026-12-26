package panel

import (
	"os"
	"strings"
)

// Google, Facebook and newsletters add a code of their own to the address for
// every click. With it, no two visitors would ask for the same address, and PHP
// would make a new page for each of them. So the page cache leaves these codes
// out, and so does PHP when it makes a page that is going to be stored: otherwise
// the code of one visitor could end up in the links that all the others get.
//
// The browser still has the whole address, which is where statistics read it. A
// redirect gets the codes back, or they would be lost on the way.

// adCode is one of these codes. "possessive" and at most sixteen of them: a very
// long address must not keep Nginx busy.
const (
	adCode  = `(?:utm_[a-z_]+|gclid|gbraid|wbraid|dclid|gclsrc|gad_[a-z]+|srsltid|fbclid|msclkid|ttclid|twclid|li_fat_id|igshid|igsh|yclid|epik|mc_cid|mc_eid|_ga|_gl|_hsenc|_hsmi)=[^&]*+`
	adCodes = adCode + `(?:&` + adCode + `){0,15}+$`
)

// advertMaps belong to all websites. Only pages that may be stored are concerned:
// a visitor who is signed in and a form that is sent keep the address as it is.
//
//	$hostq_page   the address without the codes, which names the stored page
//	$hostq_query  the same for what comes after the question mark
//	$hostq_codes  the codes that were left out
//	$hostq_to     where a redirect leads, with the codes if it stays on the website
const advertMaps = `# Codes of adverts and newsletters at the end of an address, see adverts.go.
map "" $hostq_skip { default ""; }
map "$request_method$hostq_skip $request_uri" $hostq_page { default $request_uri; "~^(?:GET|HEAD) (?<hostq_p>[^?]*(?:\?.*?)?)[?&]` + adCodes + `" $hostq_p; }
map "$request_method$hostq_skip $request_uri" $hostq_codes { default ""; "~^(?:GET|HEAD) [^?]*\?(?:.*?&)?(?<hostq_c>` + adCodes + `)" $hostq_c; }
map "$request_method$hostq_skip $args" $hostq_query { default $args; "~^(?:GET|HEAD) (?<hostq_q>.*?)(?:(?<= )|&)` + adCodes + `" $hostq_q; }
map "$host $upstream_http_location $hostq_codes" $hostq_to {
    default $upstream_http_location;
    "~^(?:www\.)?(?<hostq_h>\S+) (?<hostq_l>(?:https?://(?:www\.)?\k<hostq_h>(?::\d+)?(?=[/ ?])|(?=/(?!/)))[^\s?#]*) (?<hostq_x>\S+)$" $hostq_l?$hostq_x;
    "~^(?:www\.)?(?<hostq_i>\S+) (?<hostq_m>(?:https?://(?:www\.)?\k<hostq_i>(?::\d+)?(?=[/ ?])|(?=/(?!/)))[^\s?#]*\?[^\s#]+) (?<hostq_y>\S+)$" $hostq_m&$hostq_y;
}
`

// withoutAdverts changes the cache rules of a website, once Nginx knows the maps.
func withoutAdverts(cacheBlock string) string {
	if data, err := os.ReadFile(staticZipPath); err != nil || !strings.Contains(string(data), "$hostq_page {") {
		return cacheBlock
	}
	return strings.Replace(cacheBlock, "$host$request_uri", "$host$hostq_page", 1) + `
        fastcgi_param REQUEST_URI $hostq_page;
        fastcgi_param QUERY_STRING $hostq_query;
        fastcgi_hide_header Location;
        add_header Location $hostq_to always;`
}
