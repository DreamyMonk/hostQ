package tuner

import "sort"

// SitePHP is a website with PHP workers of its own.
type SitePHP struct {
	Domain string
	Now    int  // how many visitors PHP answers at once today
	Usual  int  // what a website gets on a server of this size
	Full   int  // in how many minutes of the last seven days visitors waited
	Keep   bool // it was raised lately, so being quiet now only shows that this helped
}

const (
	// LeastWorkers: WordPress calls itself while it makes a page, so one is not enough.
	LeastWorkers = 2
	// OftenFull is when a limit counts as too low. A few minutes can be one visitor who
	// opened many pages together.
	OftenFull = 5
)

func (s SitePHP) Busy() bool { return s.Full >= OftenFull }

// ShareSites divides the workers that fit on the server between the websites. One that
// keeps reaching its limit gets half as many again. When they are too many together, the
// quiet websites give some back first. A busy one never gets less than it has, and may
// always go back up to what is usual.
// most is the limit for one website, connections what the database lets all of them have.
func ShareSites(sites []SitePHP, room, most, connections int) map[string]int {
	list := append([]SitePHP{}, sites...)
	sort.Slice(list, func(i, j int) bool { return list[i].Domain < list[j].Domain })
	want, sum := make([]int, len(list)), 0
	for i, s := range list {
		// More than usual was needed once. It costs nothing while it is not used.
		want[i] = Max(Max(s.Now, s.Usual), LeastWorkers)
		if s.Busy() {
			want[i] = Max(want[i], Min(s.Now+Max(s.Now/2, 1), most))
		}
		sum += want[i]
	}
	// lower takes one worker at a time from the website that has the most.
	lower := func(limit int, floor func(SitePHP) int) {
		for sum > limit {
			best := -1
			for i, s := range list {
				if want[i] > floor(s) && (best < 0 || want[i] > want[best]) {
					best = i
				}
			}
			if best < 0 {
				return
			}
			want[best]--
			sum--
		}
	}
	keep := func(s SitePHP) int {
		if s.Busy() {
			return Max(Max(s.Now, Min(s.Now+Max(s.Now/2, 1), s.Usual)), LeastWorkers)
		}
		if s.Keep {
			return Max(s.Now, LeastWorkers)
		}
		return LeastWorkers
	}
	lower(room, func(s SitePHP) int {
		if s.Busy() {
			return 1 << 30
		}
		return keep(s)
	})
	lower(room, keep)
	lower(connections, func(s SitePHP) int { return Max(s.Now, LeastWorkers) }) // only takes back what was added
	out := map[string]int{}
	for i, s := range list {
		out[s.Domain] = want[i]
	}
	return out
}
