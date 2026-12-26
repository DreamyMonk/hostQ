package nginxrules

import (
	"strings"
	"testing"
)

func TestSlowExpressionsAreRefused(t *testing.T) {
	for _, s := range []string{`a*a*[bc]`, `^a*a*` + strings.Repeat("a", 250) + "b", `(a|a)(a|a)(a|a)(a|a)(a|a)(a|a)(a|a)(a|a)(a|a)(a|a)(a|a)(a|a)(a|a)(a|a)(a|a)(a|a)(a|a)b`,
		`a?a?a?a?a?a?a?a?a?a?a?a?a?a?a?a?a?a?a?a?b`, `x|a*a*b`, `^x|a*a*b`, `a{1,900}a{1,900}b`, `[^/]*[^/]*/`, `.*.*x.*.*y.*.*zzzzzzzzz`, `/(.*)/x`, `^a*a*` + strings.Repeat("a", 50) + "b"} {
		if _, err := Build(`if ($args ~ "` + s + `") { return 403; }`); err == nil {
			t.Errorf("%.60s: accepted, cost %g", s, expressionCost(s))
		}
	}
	for _, s := range []string{`^/(.*)/(.*)/(.*)$`, `/shop/(.*)/index`, `^/([^/]+)/([^/]+)/([^/]+)/?$`, `/([^/]+)/([^/]+)/([^/]+)/$`, `(.*)\.php$`, `\.(jpg|jpeg|png|gif|webp|svg|ico|css|js|woff|woff2)$`,
		`^/(en|de|fr|es|it)/(.*)$`, `(ahrefs|semrush|mj12bot|dotbot|petalbot)`, `^https?://([a-z0-9-]+)\.example\.com`, `(?i)^/old/(.+)$`, `^/product-([0-9]+)-(.*)\.html$`, `^/[0-9]{4}/[0-9]{2}/(.+)$`} {
		if _, err := Build(`if ($request_uri ~ "` + s + `") { return 403; }`); err != nil {
			t.Errorf("%s: %v, cost %g", s, err, expressionCost(s))
		}
	}
	for in, ok := range map[string]bool{`/x?/$arg_f =404`: false, `/x? /y`: false, `/a.html /b.html?$args`: true, `$uri /index.php?q=$uri&$args`: true} {
		if _, err := Build("location /x/ { try_files " + in + "; }"); (err == nil) != ok {
			t.Errorf("try_files %s: %v", in, err)
		}
	}
}

func TestNginxRulesThatStayInside(t *testing.T) {
	good := map[string]string{
		`rewrite ^/shop/([^/]+)/?$ /index.php?route=shop&cat=$1 last;`:                       `rewrite "^/shop/([^/]+)/?$" "/index.php?route=shop&cat=$1" last;`,
		`rewrite ^/a$ /b.html break;`:                                                        `rewrite "^/a$" "/b.html" last;`,
		`rewrite ^/a/(.*)$ https://example.org/$1 permanent;`:                                `rewrite "^/a/(.*)$" "https://example.org/$1" permanent;`,
		"# note\nadd_header X-Test 'a b' always;":                                            `add_header X-Test "a b" always;`,
		`location / { try_files $uri $uri/ /index.php?$args; }`:                              `try_files "$uri" "$uri/" "/index.php?$args";`,
		`location ~* \.(jpg|png)$ { expires 7d; }`:                                           `location ~* "\.(jpg|png)$" {`,
		`location = /x { return 301 https://$host/y; }`:                                      `return 301 "https://$host/y";`,
		`if ($host = www.a.com) { return 301 https://a.com$request_uri; }`:                   `if ($host = "www.a.com") {`,
		`if ( !-e $request_filename ) { rewrite ^/(.*)$ /index.php?q=$1 last; }`:             `if (!-e $request_filename) {`,
		`if ($http_user_agent ~* "(bad bot|evil)") { return 403; }`:                          `if ($http_user_agent ~* "(bad bot|evil)") {`,
		`error_page 404 /404.html;`:                                                          `error_page 404 "/404.html";`,
		`deny 203.0.113.0/24;`:                                                               `deny 203.0.113.0/24;`,
		"location /files/ {\n  deny all;\n}\nexpires max;":                                   `expires max;`,
		"rewrite ^/a$ /b; # words ; and } after it\nreturn 200 \"text; with { brackets }\";": `return 200 "text; with { brackets }";`,
	}
	for in, want := range good {
		if out, err := Build(in); err != nil || !strings.Contains(out, want) {
			t.Errorf("%s\n gave %q, %v", in, out, err)
		}
	}
	for _, in := range []string{
		// files and services of the server
		`root /etc;`, `location /x { alias /etc/; }`, `location /x { root /; }`, `include /etc/passwd;`, `location /x { proxy_pass http://127.0.0.1:8090; }`,
		`location /x { fastcgi_pass unix:/run/php/other.sock; }`, `access_log /var/www/other/x;`, `error_log /etc/x;`, `ssl_certificate /x;`, `server { }`, `listen 81;`,
		`set $hostq_skip 0;`, `disable_symlinks off;`, `auth_basic_user_file /etc/shadow;`, `load_module x;`, `"root" /etc;`, `internal;`, `autoindex on;`,
		// paths made of what the visitor sends
		`rewrite ^/(.)x(.*)$ /$1$2 last;`, `rewrite ^ /$arg_f;`, `rewrite ^/a$ /../../etc/passwd;`, `location / { try_files /$arg_f /x; }`, `location / { try_files $uri$args =404; }`,
		`error_page 404 /../x;`, `error_page 404 /$arg_x;`, `error_page 404 = /x$uri;`, `rewrite ^/a$ /%2e%2e/x;`, `location / { try_files /../../../etc/passwd =404; }`,
		// other values
		`return 200 $document_root;`, `return 200 $realpath_root;`, `add_header X $ssl_client_cert;`, `return 200 "${document_root}";`, `add_header "X;root /etc" 1;`,
		// code of the website itself
		`location = /wp-config.php { expires 1d; }`, `location = /.env { expires 1d; }`, `location ^~ / { expires 1d; }`, `location / { try_files $uri.php =404; }`, `location / { try_files /wp-config.php?x =404; }`,
		// getting out of the block, or out of a value
		"}", "} server { listen 81;", `add_header X "a";} root /etc;`, `add_header X a"b;`, `add_header X a\;`, `return 200 "x\";`, "return 200 \"a\nroot /etc;\";", `add_header X "a"b;`, `expires 1d`, `location / {`, `location / { location /x { } }`, `if ($host = a) { if ($host = b) { } }`,
		// slow or strange expressions
		`rewrite ^/(a+)+$ /x;`, `rewrite ^/(a*)*b$ /x;`, `rewrite ^/(a|b){9,}$ /x;`, `rewrite ^/(?P<document_root>.*)$ /x;`, `rewrite ^/(?!x) /x;`, `rewrite ^/[ /x;`, `if ($host) root /etc;`, `if (-f /etc/passwd) { return 403; }`, `if ("$host" = a) { }`,
		`deny 0.0.0.0/0;`, `deny 127.0.0.1;`, strings.Repeat("#", MaxText+1), strings.Repeat("expires 1d;", MaxCount+1),
	} {
		if out, err := Build(in); err == nil {
			t.Errorf("%.80q was accepted as %.200s", in, out)
		}
	}
}
