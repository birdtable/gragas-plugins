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

// ver is a release, major.minor.patch. A comparator is read as the interval [lo, hi) of releases it admits; a release
// is admitted by a ||-alternative when it lies in the intersection of its comparators' intervals.
type ver [3]int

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

// top is past every release.
var top = ver{1 << 30, 0, 0}

// partial is a version of one to three numbers; n counts the numbers given before the first x, X or *.
type partial struct {
	v ver
	n int
}

func parsePartial(s string) (partial, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	var p partial
	if s == "" || s == "*" || s == "x" || s == "X" {
		return p, nil
	}
	// the end check judges release ranges only: npm's prerelease matching is not read here, and a range that names a
	// prerelease is red, to be judged by hand
	if strings.Contains(s, "-") {
		return p, fmt.Errorf("the range word %q names a prerelease: it must be judged by hand", s)
	}
	s, _, _ = strings.Cut(s, "+") // build metadata is no part of a version's order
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
	return p, nil
}

// next is the first release past everything the partial names: 10 -> 11.0.0, 10.2 -> 10.3.0, 10.2.3 -> 10.2.4;
// the empty partial names every release and has no next.
func (p partial) next() ver {
	if p.n == 0 {
		return top
	}
	n := p.v
	n[p.n-1]++
	for i := p.n; i < 3; i++ {
		n[i] = 0
	}
	return n
}

// span is [lo, hi): the releases a comparator admits.
type span struct{ lo, hi ver }

var every = span{ver{}, top}

// caret keeps the leftmost nonzero number given; with every given number zero it keeps all but the last.
func caret(p partial) span {
	if p.n == 0 {
		return every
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
	return span{p.v, hi}
}

func tilde(p partial) span {
	switch p.n {
	case 0:
		return every
	case 1:
		return span{p.v, ver{p.v[0] + 1, 0, 0}}
	}
	return span{p.v, ver{p.v[0], p.v[1] + 1, 0}}
}

func comparator(w string) (span, error) {
	for _, op := range []string{">=", "<=", ">", "<", "^", "~", "="} {
		if !strings.HasPrefix(w, op) {
			continue
		}
		p, err := parsePartial(strings.TrimPrefix(w, op))
		if err != nil {
			return every, err
		}
		switch op {
		case ">=":
			return span{p.v, top}, nil
		case ">":
			return span{p.next(), top}, nil
		case "<":
			return span{ver{}, p.v}, nil
		case "<=":
			return span{ver{}, p.next()}, nil
		case "^":
			return caret(p), nil
		case "~":
			return tilde(p), nil
		}
		return span{p.v, p.next()}, nil
	}
	p, err := parsePartial(w)
	if err != nil {
		return every, err
	}
	return span{p.v, p.next()}, nil
}

// admits reports whether a peer range, as npm writes it, admits some release in [lo, hi). A word it does not read
// is an error, so a new range shape is never taken for one that excludes the releases.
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
		sp := every
		if len(words) == 3 && words[1] == "-" {
			a, err := parsePartial(words[0])
			if err != nil {
				return false, err
			}
			b, err := parsePartial(words[2])
			if err != nil {
				return false, err
			}
			sp = span{a.v, b.next()}
		} else {
			for _, w := range words {
				c, err := comparator(w)
				if err != nil {
					return false, err
				}
				sp = span{maxVer(sp.lo, c.lo), minVer(sp.hi, c.hi)}
			}
		}
		if maxVer(sp.lo, lo).less(minVer(sp.hi, hi)) {
			return true, nil
		}
	}
	return false, nil
}

// admitsMajor reports whether the range admits some release major.x.y.
func admitsMajor(rng string, major int) (bool, error) {
	return admits(rng, ver{major, 0, 0}, ver{major + 1, 0, 0})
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
	for _, pre := range []string{"^10.0.0-rc.1", "10.0.0-rc.1", ">=9.7 <10.0.0-0", ">=10.0.0 <=10.0.0-rc.1", ">10.0.0-rc.1 <10.0.1", "^9.7 || 9.9.9-rc.1", "8 - 10.0.0-rc.1"} {
		if _, err := admitsMajor(pre, 10); err == nil || !strings.Contains(err.Error(), "names a prerelease") {
			t.Errorf("admitsMajor(%q, 10): err = %v; want red: names a prerelease", pre, err)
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
