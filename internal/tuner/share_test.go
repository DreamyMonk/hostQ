package tuner

import (
	"fmt"
	"reflect"
	"testing"
)

func TestWorkersOfWebsitesAreShared(t *testing.T) {
	site := func(name string, now, usual, full int) SitePHP { return SitePHP{name, now, usual, full, false} }
	for name, c := range map[string]struct {
		sites             []SitePHP
		room, most, conns int
		want              map[string]int
	}{
		"nothing to do":              {[]SitePHP{site("a", 4, 4, 0), site("b", 4, 4, 4)}, 20, 8, 90, map[string]int{"a": 4, "b": 4}},
		"a busy one gets more":       {[]SitePHP{site("a", 4, 4, 5), site("b", 4, 4, 0)}, 20, 8, 90, map[string]int{"a": 6, "b": 4}},
		"but not without end":        {[]SitePHP{site("a", 7, 4, 9)}, 40, 8, 90, map[string]int{"a": 8}},
		"more than most stays":       {[]SitePHP{site("a", 12, 4, 9)}, 40, 8, 90, map[string]int{"a": 12}},
		"quiet ones make room":       {[]SitePHP{site("a", 4, 4, 5), site("b", 4, 4, 0), site("c", 4, 4, 0)}, 11, 8, 90, map[string]int{"a": 6, "b": 2, "c": 3}},
		"never one worker":           {[]SitePHP{site("a", 4, 4, 0), site("b", 1, 1, 0)}, 1, 8, 90, map[string]int{"a": 2, "b": 2}},
		"a busy one is not cut":      {[]SitePHP{site("a", 5, 4, 5), site("b", 4, 4, 0)}, 3, 8, 90, map[string]int{"a": 5, "b": 2}},
		"it can come back":           {[]SitePHP{site("a", 2, 4, 5), site("b", 2, 4, 0)}, 3, 8, 90, map[string]int{"a": 3, "b": 2}},
		"the database sets a limit":  {[]SitePHP{site("a", 4, 4, 5), site("b", 4, 4, 0)}, 30, 8, 9, map[string]int{"a": 5, "b": 4}},
		"it does not lower the rest": {[]SitePHP{site("a", 4, 4, 5), site("b", 4, 4, 0)}, 30, 8, 3, map[string]int{"a": 4, "b": 4}},
		"no websites":                {nil, 5, 8, 90, map[string]int{}},
	} {
		got := ShareSites(c.sites, c.room, c.most, c.conns)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
		// Using it changes nothing the next time, or websites would go up and down each night.
		again := []SitePHP{}
		for _, s := range c.sites {
			next := SitePHP{s.Domain, got[s.Domain], s.Usual, s.Full, false}
			if next.Now != s.Now { // the minutes count again from zero
				next.Full, next.Keep = 0, next.Now > s.Now && s.Busy()
			}
			again = append(again, next)
		}
		calm := ShareSites(again, c.room, c.most, c.conns)
		for d, n := range calm {
			if n != got[d] {
				t.Errorf("%s: the next run gives %s %d instead of %d", name, d, n, got[d])
			}
		}
	}
}

func TestPlanCountsWorkersOfWebsites(t *testing.T) {
	for _, mem := range []int{957, 1960, 3900, 7900} {
		for _, sites := range []int{1, 3, 20} {
			name := fmt.Sprintf("%d MB, %d websites", mem, sites)
			own := sites * 4
			p := Make(Input{MemMB: mem, CPUs: 2, OwnWorkers: own, PHP: []PHPUse{{Version: "8.4", Sites: sites, Own: sites}}})
			if s, _ := p.Share("8.4"); s.Workers != 1 || !s.Idle {
				t.Errorf("%s: shared workers for nobody: %+v", name, s)
			}
			if p.SiteWorkers != own || (own > p.SiteRoom) != (p.FreeMB() < 0) {
				t.Errorf("%s: %d workers, room for %d, %d MB free", name, own, p.SiteRoom, p.FreeMB())
			}
			// Filling the room still fits.
			if full := Make(Input{MemMB: mem, CPUs: 2, OwnWorkers: p.SiteRoom, PHP: []PHPUse{{Version: "8.4", Sites: sites, Own: sites}}}); full.FreeMB() < 0 {
				t.Errorf("%s: %d MB too much", name, -full.FreeMB())
			}
			// A website that still uses the shared ones is not left with nothing.
			before, _ := Make(Input{MemMB: mem, CPUs: 2, PHP: []PHPUse{{Version: "8.4", Sites: sites + 1}}}).Share("8.4")
			mixed, _ := Make(Input{MemMB: mem, CPUs: 2, OwnWorkers: own, PHP: []PHPUse{{Version: "8.4", Sites: sites + 1, Own: sites}}}).Share("8.4")
			if mixed.Idle || mixed.Workers < before.Workers/2 || mixed.Workers > before.Workers {
				t.Errorf("%s: %d shared workers, %d without the others", name, mixed.Workers, before.Workers)
			}
		}
	}
}

func TestAppsGetConnections(t *testing.T) {
	in := Input{MemMB: 3900, CPUs: 2, OwnWorkers: 20, PHP: []PHPUse{{Version: "8.4", Sites: 4, Own: 4}}}
	without := Make(in).MaxConnections
	in.Apps, in.AppsMB = 3, 300
	if with := Make(in).MaxConnections; with < without+20 || without < 35 {
		t.Error(without, "connections, and with three apps", with)
	}
	if p := Make(Input{MemMB: 3900, CPUs: 2, Apps: 5}); p.MaxConnections < 65 {
		t.Error("a server with only apps has", p.MaxConnections)
	}
}
