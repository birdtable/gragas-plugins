package installs

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The eslint 3.0.0 peerWaived entries end when eslint-plugin-react declares eslint 10 in its peer range: from then
// a release of it installs under eslint 10 with no --legacy-peer-deps, and the waiver is dropped for the next eslint
// bundle. TestTheEslintPeerWaiverHasNotEnded reads the registry on the nightly and is red from that release on.

// admitsMajor reports whether a peer range, as npm writes eslint-plugin-react's, admits some release of the major
// version: each || alternative is a ^, ~, >=, >, <, <=, = or x-range, a hyphen range, or a set of those joined by
// spaces. A word it does not read is an error, so a new range shape is never taken for one that excludes the major.
func admitsMajor(rng string, major int) (bool, error) {
	for _, alt := range strings.Split(rng, "||") {
		ok, err := altAdmits(strings.TrimSpace(alt), major)
		if err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}

func altAdmits(alt string, major int) (bool, error) {
	if alt == "" || alt == "*" || alt == "x" {
		return true, nil
	}
	words := strings.Fields(alt)
	if len(words) == 3 && words[1] == "-" {
		lo, err := majorOf(words[0])
		if err != nil {
			return false, err
		}
		hi, err := majorOf(words[2])
		if err != nil {
			return false, err
		}
		return lo <= major && major <= hi, nil
	}
	for _, w := range words {
		var op string
		for _, p := range []string{">=", "<=", ">", "<", "^", "~", "="} {
			if strings.HasPrefix(w, p) {
				op, w = p, strings.TrimPrefix(w, p)
				break
			}
		}
		n, err := majorOf(w)
		if err != nil {
			return false, err
		}
		var ok bool
		switch op {
		case ">=":
			ok = major >= n
		case ">":
			ok = major > n
		case "<=":
			ok = major <= n
		case "<":
			ok = major < n
		default:
			ok = major == n
		}
		if !ok {
			return false, nil
		}
	}
	return true, nil
}

func majorOf(v string) (int, error) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	head, _, _ := strings.Cut(v, ".")
	n, err := strconv.Atoi(head)
	if err != nil {
		return 0, fmt.Errorf("the range word %q has no major version this test reads", v)
	}
	return n, nil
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
		{">=9 <11", true},
		{">=9 <10", false},
		{"9.x || 10.x", true},
		{"8 - 9", false},
		{"8 - 10", true},
		{"*", true},
	} {
		got, err := admitsMajor(c.rng, 10)
		if err != nil || got != c.want {
			t.Errorf("admitsMajor(%q, 10) = %v, %v; want %v", c.rng, got, err, c.want)
		}
	}
	if _, err := admitsMajor("latest", 10); err == nil {
		t.Errorf("a range word with no major is read as an answer, want an error")
	}
}

// TestTheEslintPeerWaiverHasNotEnded is the end condition of the eslint 3.0.0 peerWaived entries. It reads the
// registry, so it runs only on the nightly (GITHUB_EVENT_NAME schedule or workflow_dispatch) and is skipped on a push,
// where the gate holds no network; on the nightly it is red when the newest eslint-plugin-react admits eslint 10.
func TestTheEslintPeerWaiverHasNotEnded(t *testing.T) {
	if ev := os.Getenv("GITHUB_EVENT_NAME"); ev != "schedule" && ev != "workflow_dispatch" {
		t.Skip("reads the npm registry: runs on the nightly only")
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get("https://registry.npmjs.org/eslint-plugin-react/latest")
	if err != nil {
		t.Fatalf("the registry could not be read: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("the registry answered %s", resp.Status)
	}
	var doc struct {
		Version string            `json:"version"`
		Peers   map[string]string `json:"peerDependencies"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		t.Fatalf("the registry's answer is not the package document: %v", err)
	}
	rng, ok := doc.Peers["eslint"]
	if !ok {
		t.Fatalf("eslint-plugin-react %s declares no eslint peer: read the entry again", doc.Version)
	}
	admits, err := admitsMajor(rng, 10)
	if err != nil {
		t.Fatalf("eslint-plugin-react %s peer range %q: %v", doc.Version, rng, err)
	}
	if admits {
		t.Errorf("eslint-plugin-react %s declares eslint 10 in its peer range (%q): drop the eslint 3.0.0 entries of peerWaived for the next eslint bundle", doc.Version, rng)
	}
}
