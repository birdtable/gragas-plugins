package installs

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The eslint 3.0.0 peerWaived entries end when eslint-plugin-react declares eslint 10 in its peer range: from then
// a release of it installs under eslint 10 with no --legacy-peer-deps, and the waiver is dropped for the next eslint
// bundle. TestTheEslintPeerWaiverHasNotEnded reads the registry on the nightly and is red from that release on.

// ver is a point in npm's order of versions: major, minor, patch, and last 1 for the release itself or 0 for the
// prereleases of that core, which sort below it (all the prereleases of one core are one point here). A comparator is
// read as the interval [lo, hi) of points it admits. npm's rule for a prerelease holds: it satisfies a range only
// through a comparator of the same ||-alternative that names a prerelease of the same major.minor.patch.
type ver [4]int

func (a ver) less(b ver) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

func maxVer(a, b ver) ver {
	if a.less(b) {
		return b
	}
	return a
}

func minVer(a, b ver) ver {
	if b.less(a) {
		return b
	}
	return a
}

// top is past every version.
var top = ver{1 << 30, 0, 0, 0}

// succ is the point after v: after a release, the prereleases of the next patch; after the prereleases of a core,
// its release.
func succ(v ver) ver {
	if v[3] == 0 {
		return ver{v[0], v[1], v[2], 1}
	}
	return ver{v[0], v[1], v[2] + 1, 0}
}

// partial is a version of one to three numbers; n counts the numbers given before the first x, X or *, and pre is
// whether a full version carries a prerelease tail. v is the core, zero for what is not given, with 1 as its last.
type partial struct {
	v   ver
	n   int
	pre bool
}

func parsePartial(s string) (partial, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	p := partial{v: ver{0, 0, 0, 1}}
	if s == "" || s == "*" || s == "x" || s == "X" {
		return p, nil
	}
	// a prerelease tail (10.0.0-rc.1, which holds a dot) or a build tail is cut before the numbers are read
	s, _, hasPre := strings.Cut(s, "-")
	s, _, _ = strings.Cut(s, "+")
	parts := strings.Split(s, ".")
	if len(parts) > 3 {
		return p, fmt.Errorf("the range word %q has more than three numbers", s)
	}
	for i, w := range parts {
		if w == "x" || w == "X" || w == "*" {
			break
		}
		n, err := strconv.Atoi(w)
		if err != nil || n < 0 {
			return p, fmt.Errorf("the range word %q is not a version this test reads", s)
		}
		p.v[i] = n
		p.n = i + 1
	}
	p.pre = hasPre && p.n == 3
	return p, nil
}

// point is the version the partial names, the lowest it can be: the release, or the prereleases when it has a tail.
func (p partial) point() ver {
	if p.pre {
		p.v[3] = 0
	}
	return p.v
}

// bump is the first core past everything the partial names (10 -> 11.0.0, 10.2 -> 10.3.0, 10.2.3 -> 10.2.4), as the
// point k of it; the empty partial names every version and has none.
func (p partial) bump(k int) ver {
	if p.n == 0 {
		return top
	}
	b := p.v
	b[p.n-1]++
	for i := p.n; i < 3; i++ {
		b[i] = 0
	}
	b[3] = k
	return b
}

// span is [lo, hi), with the core of a prerelease the comparator names, if it names one.
type span struct {
	lo, hi ver
	pre    bool
	core   ver
}

func every() span { return span{hi: top} }

// caretHi is the end of a caret: the leftmost nonzero number given is bumped, or the last given when all are zero.
func caretHi(p partial) ver {
	if p.n == 0 {
		return top
	}
	at := p.n - 1
	for i := 0; i < p.n; i++ {
		if p.v[i] != 0 {
			at = i
			break
		}
	}
	hi := p.v
	hi[at]++
	for i := at + 1; i < 3; i++ {
		hi[i] = 0
	}
	hi[3] = 0
	return hi
}

func tildeHi(p partial) ver {
	switch p.n {
	case 0:
		return top
	case 1:
		return ver{p.v[0] + 1, 0, 0, 0}
	}
	return ver{p.v[0], p.v[1] + 1, 0, 0}
}

func comparator(w string) (span, error) {
	op := ""
	for _, o := range []string{">=", "<=", ">", "<", "^", "~", "="} {
		if strings.HasPrefix(w, o) {
			op, w = o, strings.TrimPrefix(w, o)
			break
		}
	}
	p, err := parsePartial(w)
	if err != nil {
		return every(), err
	}
	s := span{hi: top, pre: p.pre, core: ver{p.v[0], p.v[1], p.v[2], 0}}
	full := p.n == 3
	switch op {
	case ">=":
		s.lo = p.point()
	case ">":
		switch {
		case p.pre:
			// the other prereleases of the core, and its release, are greater
			s.lo = p.point()
		case full:
			s.lo = succ(p.point())
		default:
			s.lo = p.bump(1)
		}
	case "<":
		s.hi = p.point()
	case "<=":
		switch {
		case p.pre, full:
			s.hi = succ(p.point())
		default:
			s.hi = p.bump(1)
		}
	case "^":
		s.lo, s.hi = p.point(), caretHi(p)
	case "~":
		s.lo, s.hi = p.point(), tildeHi(p)
	default:
		s.lo = p.point()
		switch {
		case p.pre, full:
			s.hi = succ(p.point())
		default:
			s.hi = p.bump(0)
		}
	}
	return s, nil
}

// admits reports whether a peer range, as npm writes it, admits some version in [lo, hi). A word it does not read
// is an error, so a new range shape is never taken for one that excludes the versions.
func admits(rng string, lo, hi ver) (bool, error) {
	for _, alt := range strings.Split(rng, "||") {
		words := strings.Fields(alt)
		// an operator written apart from its version (">= 9") is joined to it
		var joined []string
		for i := 0; i < len(words); i++ {
			if strings.Trim(words[i], "<>=^~") == "" && i+1 < len(words) {
				words[i+1] = words[i] + words[i+1]
				continue
			}
			joined = append(joined, words[i])
		}
		words = joined
		sp := every()
		var cores []ver
		if len(words) == 3 && words[1] == "-" {
			a, err := parsePartial(words[0])
			if err != nil {
				return false, err
			}
			b, err := parsePartial(words[2])
			if err != nil {
				return false, err
			}
			sp.lo = a.point()
			switch {
			case b.pre, b.n == 3:
				sp.hi = succ(b.point())
			default:
				sp.hi = b.bump(0)
			}
			for _, x := range []partial{a, b} {
				if x.pre {
					cores = append(cores, ver{x.v[0], x.v[1], x.v[2], 0})
				}
			}
		} else {
			for _, w := range words {
				c, err := comparator(w)
				if err != nil {
					return false, err
				}
				sp.lo, sp.hi = maxVer(sp.lo, c.lo), minVer(sp.hi, c.hi)
				if c.pre {
					cores = append(cores, c.core)
				}
			}
		}
		l, h := maxVer(sp.lo, lo), minVer(sp.hi, hi)
		if !l.less(h) {
			continue
		}
		// a release in [l, h), or the prereleases of a core some comparator of the alternative names
		r := l
		r[3] = 1
		if r.less(h) {
			return true, nil
		}
		for _, c := range cores {
			if !c.less(l) && c.less(h) {
				return true, nil
			}
		}
	}
	return false, nil
}

// admitsMajor reports whether the range admits some release major.x.y.
func admitsMajor(rng string, major int) (bool, error) {
	return admits(rng, ver{major, 0, 0, 0}, ver{major + 1, 0, 0, 0})
}

func TestAdmitsMajorReadsThePeerRanges(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		rng  string
		want bool
	}{
		{"^3 || ^4 || ^5 || ^6 || ^7 || ^8 || ^9.7", false},
		{"^8.57.0 || ^9.0.0", false},
		{"^9.7 || ^10", true},
		{"^10", true},
		{"^10.2.0", true},
		{"~10.2", true},
		{"~9.9", false},
		{"~9", false},
		{"<10.1", true},
		{"<10", false},
		{"<=10", true},
		{">10.0.0", true},
		{">10.0", true},
		{"^10.0.0-rc.1", true},
		{"10.0.0-rc.1", true},
		{">=10.0.0-rc.1 <11", true},
		{">=9.7 <10.0.0-0", false},
		// a prerelease in an inclusive upper bound or an exact version admits prereleases only, never the release
		{">=10.0.0 <=10.0.0-rc.1", false},
		{"^9.7 || 9.9.9-rc.1", false},
		{"<=10.0.0-rc.1", true},
		// a prerelease compares below its release: >10.0.0-rc.1 holds the release 10.0.0
		{">10.0.0-rc.1 <10.0.1", true},
		{">10.0.0-rc.1 <=10.0.0", true},
		{">=10.0.0 <10.0.0", false},
		{">=9.7 <10.2", true},
		{">=10.0.0", true},
		{">9", true},
		{">=11", false},
		{"<10.0.1", true},
		{">10.0.0 <10.0.1", false},
		{">=9 <11", true},
		{">=9 <10", false},
		{">= 9 < 10", false},
		{"9.x || 10", true},
		{"9.x || 10.x", true},
		{"9.x", false},
		{"8 - 9", false},
		{"8 - 10", true},
		{"8 - 10.1", true},
		{"9.2.1 - 9.9", false},
		{"^0.9", false},
		{"*", true},
		{"", true},
	} {
		got, err := admitsMajor(c.rng, 10)
		if err != nil || got != c.want {
			t.Errorf("admitsMajor(%q, 10) = %v, %v; want %v", c.rng, got, err, c.want)
		}
	}
	for _, bad := range []string{"latest", "^a.b", "1.2.3.4"} {
		if _, err := admitsMajor(bad, 10); err == nil {
			t.Errorf("admitsMajor(%q, 10) read a range word it does not know as an answer, want an error", bad)
		}
	}
}

// registryBase is where the registry is read; a test serves its own.
const registryBase = "https://registry.npmjs.org"

// latestEslintPeer reads the newest eslint-plugin-react from the registry at base: its version, its eslint peer range,
// and whether that range admits eslint 10.
func latestEslintPeer(client *http.Client, base string) (version, rng string, admits10 bool, err error) {
	resp, err := client.Get(base + "/eslint-plugin-react/latest")
	if err != nil {
		return "", "", false, fmt.Errorf("the registry could not be read: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", false, fmt.Errorf("the registry answered %s", resp.Status)
	}
	var doc struct {
		Version string            `json:"version"`
		Peers   map[string]string `json:"peerDependencies"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return "", "", false, fmt.Errorf("the registry's answer is not the package document: %w", err)
	}
	rng, ok := doc.Peers["eslint"]
	if !ok {
		return doc.Version, "", false, fmt.Errorf("eslint-plugin-react %s declares no eslint peer: read the entry again", doc.Version)
	}
	admits10, err = admitsMajor(rng, 10)
	if err != nil {
		return doc.Version, rng, false, fmt.Errorf("eslint-plugin-react %s peer range %q: %w", doc.Version, rng, err)
	}
	return doc.Version, rng, admits10, nil
}

func TestTheEndConditionReadsTheRegistryAnswer(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		peer string
		want bool
	}{
		{"^9.7", false},
		{"^9.7 || ^10", true},
		{"^9.7 || <10.1", true},
		{">=9.7 <10.2", true},
		{">=9.7 <10", false},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/eslint-plugin-react/latest" {
				http.NotFound(w, r)
				return
			}
			fmt.Fprintf(w, `{"version":"9.9.9","peerDependencies":{"eslint":%q}}`, c.peer)
		}))
		_, _, got, err := latestEslintPeer(srv.Client(), srv.URL)
		srv.Close()
		if err != nil || got != c.want {
			t.Errorf("registry serving %q: ended = %v, %v; want %v", c.peer, got, err, c.want)
		}
	}
}

// TestTheEslintPeerWaiverHasNotEnded is the end condition of the eslint 3.0.0 peerWaived entries. It reads the
// registry, so it runs only on the nightly (GITHUB_EVENT_NAME schedule or workflow_dispatch) and is skipped on a push,
// where the gate holds no network; on the nightly it is red when the newest eslint-plugin-react admits eslint 10.
func TestTheEslintPeerWaiverHasNotEnded(t *testing.T) {
	if ev := os.Getenv("GITHUB_EVENT_NAME"); ev != "schedule" && ev != "workflow_dispatch" {
		t.Skip("reads the npm registry: runs on the nightly only")
	}
	version, rng, ended, err := latestEslintPeer(&http.Client{Timeout: 30 * time.Second}, registryBase)
	if err != nil {
		t.Fatal(err)
	}
	if ended {
		t.Errorf("eslint-plugin-react %s declares eslint 10 in its peer range (%q): drop the eslint 3.0.0 entries of peerWaived for the next eslint bundle", version, rng)
	}
}
