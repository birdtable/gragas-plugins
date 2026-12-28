package installs

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Masterminds/semver/v3"
)

// The eslint peerWaived entries end when eslint-plugin-react's peer range admits the eslint we install: from then a
// release of it installs with no --legacy-peer-deps, and the waiver is dropped for the next eslint bundle. Everything
// here runs offline on every runner. The live registry read is TestTheEslintPeerWaiverHasNotEnded in
// peerwaiver_live_test.go, under the live build tag, and is red from that release on.

// installedEslint is the version of the eslint we install, from its one row in plugins/installs.yaml.
func installedEslint(fsys fs.FS) (*semver.Version, error) {
	table, _ := rows(fsys, time.Now()) // what is wrong with a row is check's to say
	var found []string
	for _, r := range table {
		if r.Plugin == "eslint" && r.Package == "eslint" {
			found = append(found, r.Version)
		}
	}
	if len(found) != 1 {
		return nil, fmt.Errorf("plugins/installs.yaml has %d rows for the eslint plugin's eslint, want one", len(found))
	}
	return semver.StrictNewVersion(found[0])
}

// The forms of a peer range that are read: alternatives parted by " || ", each a *, a hyphen range or comparators parted
// by one space, over versions of one to three numbers; a version with no operator may end in x. semver reads more than
// npm does, so any other form is red.
const (
	number     = `(0|[1-9][0-9]{0,8})`
	release    = number + `(\.` + number + `){0,2}`
	comparator = `((\^|~|(>=|>|<=|<) ?)?` + release + `|` + number + `(\.` + number + `)?\.x)`
	either     = `(\*|` + release + ` - ` + release + `|` + comparator + `( ` + comparator + `)*)`
)

var peerRange = regexp.MustCompile(`^` + either + `( \|\| ` + either + `)*$`)

// admits reports whether a peer range admits the release v. A range of another form is an error, and so is ~0.0.0,
// which semver takes for every release and npm for 0.0.x.
func admits(rng string, v *semver.Version) (bool, error) {
	if !peerRange.MatchString(rng) || strings.Contains(rng, "~0.0.0") {
		return false, fmt.Errorf("the range %q is not of a form this test reads: it must be judged by hand", rng)
	}
	c, err := semver.NewConstraint(rng)
	if err != nil {
		return false, fmt.Errorf("the range %q must be judged by hand: %w", rng, err)
	}
	return c.Check(v), nil
}

// TestAdmitsReadsThePeerRanges asks about the eslint we install, so a new major of it changes answers here.
func TestAdmitsReadsThePeerRanges(t *testing.T) {
	t.Parallel()
	v, err := installedEslint(os.DirFS(root))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		rng  string
		want bool
	}{
		{"^3 || ^4 || ^5 || ^6 || ^7 || ^8 || ^9.7", false},
		{"^8.57.0 || ^9.0.0", false},
		{"^9.7 || ^10", true},
		{"^10", true},
		{"^10.2.0", true},
		{"~10.2", false},
		{"~9.9", false},
		{"~9", false},
		{"<10.1", false},
		{"<10", false},
		{"<=10", true},
		{">10.0.0", true},
		{">10.0", true},
		{">=9.7 <10.2", false},
		{">=10.0.0", true},
		{">9", true},
		{">=11", false},
		{"<10.0.1", false},
		{">10.0.0 <10.0.1", false},
		{">=9 <11", true},
		{">=9 <10", false},
		{">= 9 < 10", false},
		{"9.x || 10", true},
		{"9.x || 10.x", true},
		{"9.x", false},
		{"9.1.x", false},
		{"10.x", true},
		{"8 - 9", false},
		{"8 - 10", true},
		{"8 - 10.1", false},
		{"9.2.1 - 9.9", false},
		{"3 || 8 - 9", false},
		{"^0.9", false},
		{"*", true},
		// one on each side of the version itself
		{"<=" + v.String(), true},
		{"<" + v.String(), false},
	} {
		got, err := admits(c.rng, v)
		if err != nil || got != c.want {
			t.Errorf("admits(%q, %s) = %v, %v; want %v", c.rng, v, got, err, c.want)
		}
	}
	for _, red := range []string{
		"", "latest", "^a.b", "1.2.3.4",
		// a prerelease
		"^10.0.0-rc.1", "10.0.0-rc.1", ">=9.7 <10.0.0-0", ">=10.0.0 <=10.0.0-rc.1", ">10.0.0-rc.1 <10.0.1", "^9.7 || 9.9.9-rc.1", "8 - 10.0.0-rc.1",
		// semver and npm give two answers
		"3||8 - 9", "~0.0.0", ">*", "^*", "<=*", "8 - *",
		// semver reads these and npm refuses them
		"!=9", "=>10", "=<11", ">=9, <11", "010", "^010", "10.x.5", "10.x.|", "10.x.1x", "x.1", "8 - 10 <11", "<99999999999999999",
	} {
		if got, err := admits(red, v); err == nil || !strings.Contains(err.Error(), "judged by hand") {
			t.Errorf("admits(%q, %s) = %v, %v; want red: judged by hand", red, v, got, err)
		}
	}
}

func TestTheEslintAskedAboutIsTheInstalledOne(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		versions []string
		want     bool // whether <10.1 admits it
		red      string
	}{
		{[]string{"10.0.5"}, true, ""},
		{[]string{"10.1.0"}, false, ""},
		{nil, false, "has 0 rows"},
		{[]string{"10.0.5", "10.1.0"}, false, "has 2 rows"},
	} {
		table := "packages:\n  - {plugin: eslint, package: typescript, version: 6.0.3}\n"
		for _, v := range c.versions {
			table += "  - {plugin: eslint, package: eslint, version: " + v + "}\n"
		}
		v, err := installedEslint(fstest.MapFS{"plugins/installs.yaml": {Data: []byte(table)}})
		if c.red != "" {
			if err == nil || !strings.Contains(err.Error(), c.red) {
				t.Errorf("eslint rows %v: %v, %v; want red: %s", c.versions, v, err, c.red)
			}
			continue
		}
		if err != nil {
			t.Errorf("eslint rows %v: %v", c.versions, err)
			continue
		}
		if got, err := admits("<10.1", v); err != nil || got != c.want {
			t.Errorf("eslint rows %v: admits(<10.1) = %v, %v; want %v", c.versions, got, err, c.want)
		}
	}
}

// latestEslintPeer reads the newest eslint-plugin-react from the registry at base: its version, its eslint peer range,
// and whether that range admits the eslint release installed.
func latestEslintPeer(client *http.Client, base string, installed *semver.Version) (version, rng string, admitted bool, err error) {
	resp, err := client.Get(base + "/eslint-plugin-react/latest")
	if err != nil {
		return "", "", false, fmt.Errorf("the registry could not be read: %w", err)
	}
	defer func() {
		if cerr := resp.Body.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("the registry's answer could not be closed: %w", cerr)
		}
	}()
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
	admitted, err = admits(rng, installed)
	if err != nil {
		return doc.Version, rng, false, fmt.Errorf("eslint-plugin-react %s peer range %q: %w", doc.Version, rng, err)
	}
	return doc.Version, rng, admitted, nil
}

func TestTheEndConditionReadsTheRegistryAnswer(t *testing.T) {
	t.Parallel()
	v, err := installedEslint(os.DirFS(root))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		peers string
		want  bool
		red   string
	}{
		{`{"eslint":"^9.7"}`, false, ""},
		{`{"eslint":"^9.7 || ^10"}`, true, ""},
		{`{"eslint":"^9.7 || <10.1"}`, false, ""},
		{`{"eslint":">=9.7 <10.2"}`, false, ""},
		{`{"eslint":">=9.7 <10"}`, false, ""},
		{`{"eslint":""}`, false, "judged by hand"},
		{`{}`, false, "declares no eslint peer"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/eslint-plugin-react/latest" {
				http.NotFound(w, r)
				return
			}
			if _, err := fmt.Fprintf(w, `{"version":"9.9.9","peerDependencies":%s}`, c.peers); err != nil {
				t.Errorf("registry serving %s: the answer could not be written: %v", c.peers, err)
			}
		}))
		_, _, got, err := latestEslintPeer(srv.Client(), srv.URL, v)
		srv.Close()
		if c.red != "" {
			if err == nil || !strings.Contains(err.Error(), c.red) {
				t.Errorf("registry serving %s: ended = %v, %v; want red: %s", c.peers, got, err, c.red)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("registry serving %s: ended = %v, %v; want %v", c.peers, got, err, c.want)
		}
	}
}
