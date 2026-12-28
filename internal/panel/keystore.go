package panel

import (
	"sync"
	"time"

	"github.com/DreamyMonk/hostQ/internal/distro"
	"github.com/DreamyMonk/hostQ/internal/stack"
	"github.com/DreamyMonk/hostQ/internal/system"
)

// Valkey continues Redis under a free licence and answers to the same commands. New
// servers get it where their system has it. A server that has Redis keeps it: hostQ
// never changes one for the other.

// keyStore has the names of the one that this server uses.
type keyStore struct {
	Name, Package, Unit, Program, CLI string
	Config, Tuning                    string
}

var (
	redisStore = keyStore{Name: "Redis", Package: "redis-server", Unit: "redis-server", Program: "/usr/bin/redis-server", CLI: "redis-cli",
		Config: "/etc/redis/redis.conf", Tuning: "/etc/redis/hostq-tuning.conf"}
	valkeyStore = keyStore{Name: "Valkey", Package: "valkey-server", Unit: "valkey-server", Program: "/usr/bin/valkey-server", CLI: "valkey-cli",
		Config: "/etc/valkey/valkey.conf", Tuning: "/etc/valkey/hostq-tuning.conf"}
)

func (k keyStore) include() string { return "include " + k.Tuning }
func (k keyStore) unit() string    { return distro.Here.Unit(k.Unit) }

// offersValkey asks the packages of the system. The answer is kept for a while,
// because Home needs it each time.
var offersValkey = func() func() bool {
	var mu sync.Mutex
	var until time.Time
	var answer bool
	return func() bool {
		mu.Lock()
		defer mu.Unlock()
		if time.Now().After(until) {
			answer = distro.Here.UsesDNF() || stack.AptCandidate(valkeyStore.Package) != ""
			until = time.Now().Add(10 * time.Minute)
		}
		return answer
	}
}()

// store is what is installed, or what would be.
func store() keyStore {
	switch {
	case system.FileExists(onServer(redisStore.Config)) && system.FileExists(onServer(redisStore.Program)):
		return redisStore
	case system.FileExists(onServer(valkeyStore.Program)):
		return valkeyStore
	case system.FileExists(onServer(redisStore.Program)):
		return redisStore
	case offersValkey():
		return valkeyStore
	}
	return redisStore
}
