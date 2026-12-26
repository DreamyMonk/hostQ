// Package nginxrules checks the Nginx rules that customers write for their website. Only
// rules that cannot reach another website, and that cannot keep the server busy,
// are built into its configuration.
package nginxrules

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Nginx tries expressions the slow way: when one part does not fit, it goes back
// and tries the earlier parts differently. An expression can then keep a worker,
// which serves every website, busy for minutes with one long address.

const (
	longText    = 8000 // the longest address or header line that Nginx takes
	oneStartMax = 1e7  // where PCRE gives up, for each place it starts at
	costMax     = 11e7 // about a second at worst
)

var letters = regexp.MustCompile(`^[A-Za-z0-9/_-]*`)

// expressionCost estimates the most steps that a valid expression can take.
func expressionCost(s string) float64 {
	starts, body := float64(longText), strings.TrimPrefix(s, "(?i)")
	switch {
	case strings.HasPrefix(body, "^"), strings.HasPrefix(body, ".*"), strings.HasPrefix(body, "(.*)"):
		starts = 1 // PCRE knows that .* covers the later places too
	default: // the letters at the beginning fit in fewer places
		starts /= math.Max(1, float64(len(letters.FindString(body))-1))
	}
	combos, tail, repeated, depth := 1.0, 1.0, false, 0
	groups := []group{{}}
	fresh := true // the next part begins an alternative
	for i := 0; i < len(body); {
		c := body[i]
		switch c {
		case '(':
			groups[len(groups)-1].note(&fresh, 0)
			groups, depth = append(groups, group{}), depth+1
			i, fresh = i+1, true
			if strings.HasPrefix(body[i:], "?:") {
				i += 2
			}
			continue
		case '|', ')':
			g := &groups[len(groups)-1]
			g.note(&fresh, 0) // an empty alternative
			if fresh = c == '|'; !fresh && depth > 0 {
				combos *= g.ways()
				groups, depth = groups[:len(groups)-1], depth-1
			} else if fresh && depth == 0 {
				starts = longText // a ^ holds for the first alternative only
			}
			i++
			continue
		case '^', '$':
			i++
			continue
		}
		end := partEnd(body, i)
		part := body[i:end]
		groups[len(groups)-1].note(&fresh, plainChar(part))
		most, n := repeats(body[end:])
		i = end + n
		switch {
		case most > 1 && repeated && stopsAt(part, body[i:]):
			tail += most // looked through again for each way to get here
		case most > 1 && !stopsAt(part, body[i:]):
			combos, repeated = combos*most, true
		case n > 0 && most == 1: // may be left out
			combos *= 2
		}
		if repeated {
			tail++
		}
	}
	combos *= groups[0].ways()
	return starts * math.Min(combos, oneStartMax) * tail
}

// group collects what the alternatives between two brackets begin with.
type group struct{ firsts []byte }

func (g *group) note(fresh *bool, c byte) {
	if *fresh {
		g.firsts, *fresh = append(g.firsts, c), false
	}
}

// ways is how many alternatives can fit at the same place: those that begin
// with the same letter, or all when that is not plain to see.
func (g group) ways() float64 {
	most, seen := 1, map[byte]int{}
	for _, c := range g.firsts {
		if c == 0 {
			return float64(len(g.firsts))
		}
		if seen[c]++; seen[c] > most {
			most = seen[c]
		}
	}
	return float64(most)
}

// partEnd returns where the letter, escape or [class] at i ends.
func partEnd(s string, i int) int {
	switch {
	case s[i] == '\\' && i+1 < len(s):
		return i + 2
	case s[i] != '[':
		return i + 1
	}
	j := i + 1
	if j < len(s) && s[j] == '^' {
		j++
	}
	for first := true; j < len(s); first = false {
		switch {
		case s[j] == '\\':
			j++
		case s[j] == '[' && strings.HasPrefix(s[j:], "[:") && strings.Contains(s[j:], ":]"):
			j += strings.Index(s[j:], ":]") + 1
		case s[j] == ']' && !first:
			return j + 1
		}
		j++
	}
	return len(s)
}

// plainChar is the letter that a part stands for, or 0.
func plainChar(part string) byte {
	switch {
	case len(part) == 1 && part != ".":
		return strings.ToLower(part)[0]
	case len(part) == 2 && part[0] == '\\' && !strings.ContainsAny(part[1:], "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"):
		return part[1]
	}
	return 0
}

// repeats reads what follows a part: how often it can come, and how long that is
// written. n is 0 when nothing is said, and most is 1 for a question mark.
func repeats(s string) (most float64, n int) {
	if s == "" {
		return 1, 0
	}
	switch s[0] {
	case '*', '+':
		most, n = longText, 1
	case '?':
		most, n = 1, 1
	case '{':
		end := strings.IndexByte(s, '}')
		if end < 0 {
			return 1, 0
		}
		most, n = longText, end+1
		numbers := strings.Split(s[1:end], ",")
		if v, err := strconv.Atoi(numbers[len(numbers)-1]); err == nil {
			most = math.Max(1, float64(v))
		}
	default:
		return 1, 0
	}
	if len(s) > n && s[n] == '?' {
		n++
	}
	return most, n
}

// stopsAt reports whether a repeated part can end in one place only: [^/]+ in
// front of a /, or anything at the very end.
func stopsAt(part, rest string) bool {
	rest = strings.TrimLeft(rest, ")")
	if rest == "" {
		return true
	}
	if !strings.HasPrefix(part, "[^") || strings.ContainsAny(part, `\-:`) {
		return false
	}
	next := rest[:partEnd(rest, 0)]
	if _, n := repeats(rest[len(next):]); n > 0 {
		return false
	}
	c := plainChar(next)
	return c != 0 && !strings.ContainsAny(next, "()|$^") && strings.IndexByte(part[2:len(part)-1], c) >= 0
}
