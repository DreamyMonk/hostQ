package panel

import (
	"testing"

	"github.com/DreamyMonk/hostQ/internal/tuner"
)

// "maxmemory 0" is no limit at all.
func TestNoLimitIsNotWritten(t *testing.T) {
	a := siteTestApp(t)
	if part := a.redisPart(tuner.Plan{}, false); len(part.Files) != 0 || part.Apply != nil {
		t.Errorf("%+v", part.Files)
	}
}

func TestRedisStaysAndNewServersGetValkey(t *testing.T) {
	root, offers := tuneRoot, offersValkey
	t.Cleanup(func() { tuneRoot, offersValkey = root, offers })
	for _, c := range []struct {
		name   string
		files  []string
		offers bool
		want   string
	}{
		{"new server", nil, true, "Valkey"},
		{"new server without Valkey", nil, false, "Redis"},
		{"has Redis", []string{"/etc/redis/redis.conf", "/usr/bin/redis-server"}, true, "Redis"},
		{"has Valkey", []string{"/etc/valkey/valkey.conf", "/usr/bin/valkey-server"}, false, "Valkey"},
		{"has both", []string{"/etc/redis/redis.conf", "/usr/bin/redis-server", "/usr/bin/valkey-server"}, true, "Redis"},
		{"Valkey with the old command", []string{"/usr/bin/redis-server", "/usr/bin/valkey-server"}, true, "Valkey"},
	} {
		tuneRoot = t.TempDir()
		offersValkey = func() bool { return c.offers }
		for _, f := range c.files {
			put(t, onServer(f), "")
		}
		if got := store().Name; got != c.want {
			t.Errorf("%s: %s", c.name, got)
		}
	}
}
