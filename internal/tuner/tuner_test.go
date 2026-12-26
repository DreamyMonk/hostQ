package tuner

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
)

func TestPlansFitTheServer(t *testing.T) {
	sizes := map[string][]int{"512 MB": {460, 512, 699}, "1 GB": {700, 957, 1024, 1399}, "2 GB": {1400, 1960, 2048}, "4 GB": {2800, 3900, 4096, 5999}, "8 GB or more": {6000, 7900, 8192, 16000, 64000}}
	uses := [][]PHPUse{
		{{Version: "8.4", Sites: 1}},
		{{Version: "8.3", Admin: true}, {Version: "8.4", Sites: 3}},
	}
	for tier, mems := range sizes {
		for _, mem := range mems {
			for _, cpus := range []int{0, 1, 2, 8} {
				for _, php := range uses {
					for _, extra := range []bool{false, true} {
						p := Make(Input{MemMB: mem, CPUs: cpus, PHP: php, Redis: extra, Apache: extra && mem >= 700})
						name := fmt.Sprintf("%d MB, %d cores, %d PHP, extra %v", mem, cpus, len(php), extra)
						if p.Tier != tier {
							t.Errorf("%s: tier %s, want %s", name, p.Tier, tier)
						}
						if p.TotalMB() > mem {
							t.Errorf("%s: %d MB is more than there is: %+v", name, p.TotalMB(), p)
						}
						for what, v := range map[string]int{"pool": p.BufferPoolMB, "connections": p.MaxConnections - 29, "tmp": p.TmpTableMB, "worker": p.WorkerMB, "reserve": p.ReserveMB} {
							if v < 1 {
								t.Errorf("%s: %s is %d", name, what, v)
							}
						}
						for _, s := range p.PHP {
							if s.Workers < 1 || s.OPcacheMB < 8 {
								t.Errorf("%s: PHP %s got %+v", name, s.Version, s)
							}
						}
						if extra && p.RedisMB < 1 {
							t.Errorf("%s: Redis has no limit", name)
						}
						if p.Workers() > 20*Max(cpus, 1) {
							t.Errorf("%s: %d workers", name, p.Workers())
						}
					}
				}
			}
		}
	}
}

func TestPlanOfOneGB(t *testing.T) {
	p := Make(Input{MemMB: 957, CPUs: 1, PHP: []PHPUse{{Version: "8.4", Sites: 3}, {Version: "8.3", Admin: true}}})
	site, _ := p.Share("8.4")
	pma, _ := p.Share("8.3")
	if site.Workers < 4 || pma.Workers > 3 || site.Workers <= pma.Workers || p.BufferPoolMB != 128 {
		t.Fatalf("%+v", p)
	}
	// Many PHP versions on a tiny server: everybody gets one, and it says so.
	many := Make(Input{MemMB: 460, CPUs: 1, Redis: true, PHP: []PHPUse{{Version: "8.2", Sites: 1}, {Version: "8.3", Sites: 1}, {Version: "8.4", Sites: 1}, {Version: "8.5", Sites: 1}}})
	if many.Workers() != 4 || many.FreeMB() >= 0 {
		t.Fatalf("%d workers, %d MB free", many.Workers(), many.FreeMB())
	}
	// A server that needed more connections before keeps them.
	if p := Make(Input{MemMB: 957, CPUs: 1, PeakConnections: 90}); p.MaxConnections != 100 {
		t.Fatal(p.MaxConnections)
	}
	// Nothing known about PHP must not give an empty plan.
	if p := Make(Input{MemMB: 957}); p.Workers() < 1 {
		t.Fatal(p)
	}
}

func TestConfigFilesHaveNoEmptyValues(t *testing.T) {
	for _, mem := range []int{460, 957, 1960, 3900, 7900} {
		p := Make(Input{MemMB: mem, CPUs: 1, Redis: true, Apache: true, PHP: []PHPUse{{Version: "8.4", Sites: 2}, {Version: "8.3", Admin: true}}})
		none := map[string]bool{}
		for _, text := range []string{p.PHPPoolConf("8.4", false), p.PHPPoolConf("8.3", false), p.PHPPoolConf("8.2", false), p.PHPIni("8.4", none), p.MariaDBConf(none), p.NginxConf(none), p.ApacheConf(), p.RedisConf("allkeys-lru", p.RedisMB)} {
			if !strings.Contains(text, Mark) {
				t.Errorf("not marked as hostQ's: %s", text)
			}
			if bad := regexp.MustCompile(`(?m)(=\s*$|%!|-\d+M|\s0M|max_children = 0|Workers 0|ServerLimit 0|memory 0)`).FindString(text); bad != "" {
				t.Errorf("%d MB: %q in\n%s", mem, bad, text)
			}
		}
		pool := p.PHPPoolConf("8.4", false)
		if mem < 2800 != strings.Contains(pool, "pm = ondemand") {
			t.Errorf("%d MB: %s", mem, pool)
		}
	}
	p := Make(Input{MemMB: 957})
	if text := p.PHPPoolConf("8.4", true); strings.Contains(text, "[") {
		t.Errorf("the operator's own pool was changed: %s", text)
	}
	if text := p.MariaDBConf(map[string]bool{"innodb_buffer_pool_size": true}); strings.Contains(text, "innodb_buffer_pool_size") || !strings.Contains(text, "max_connections") {
		t.Error(text)
	}
	// Database users are made for localhost, and some apps connect to 127.0.0.1.
	if strings.Contains(p.MariaDBConf(map[string]bool{}), "skip_name_resolve") || strings.Contains(p.MariaDBConf(map[string]bool{}), "flush_log") {
		t.Error("a setting that can break websites or lose orders")
	}
}

func TestOwnSettingsAreFound(t *testing.T) {
	main := "user www-data;\nevents { worker_connections 768; }\nhttp {\n  # gzip_types text/plain;\n  gzip on; log_format x '$a; { keepalive_timeout';\n  map $a $b { default 1; open_file_cache 2; }\n  server { fastcgi_buffers 4 4k; }\n}\n"
	got := HTTPDirectives(main, false)
	for name, want := range map[string]bool{"gzip": true, "log_format": true, "map": true, "server": true, "gzip_types": false, "keepalive_timeout": false, "open_file_cache": false, "fastcgi_buffers": false, "worker_connections": false, "user": false} {
		if got[name] != want {
			t.Errorf("%s: %v", name, got[name])
		}
	}
	if got := HTTPDirectives("gzip_types a b;\nserver { gzip off; }", true); !got["gzip_types"] || got["gzip"] {
		t.Error(got)
	}
	keys := IniKeys("[client]\nmax_connections=1\n[mysqld]\ninnodb-buffer-pool-size = 1G\n#tmp_table_size=1\n", "mysqld")
	if !keys["innodb_buffer_pool_size"] || keys["max_connections"] || keys["tmp_table_size"] {
		t.Error(keys)
	}
}
