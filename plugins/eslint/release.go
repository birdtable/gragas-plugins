package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// The read knows four plugins' rules as one release of each has them: typescript-eslint from typed_rules.json, and the
// other three from the lists here. A project may run a newer one, so the read says where it cannot tell.
const (
	tableRelease     = "8.74.0" // of typescript-eslint, as typed_rules.json has it
	uncheckedRelease = "release.installed"
	tableReleaseKey  = "release.table"
)

// table is one plugin as the release the lists were made from has it.
type table struct {
	prefix, release string
	has             func(rule string) (bool, error)
}

var tables = []table{
	{scopeMark + "typescript-eslint", tableRelease, typescriptHas},
	{"vitest", "1.6.28", among(vitestRules)},
	{scopeMark + "tanstack/query", "5.108.6", among(tanstackRules)},
	{scopeMark + "eslint-react", versionRulesReadAt, among(reactRules)},
}

func typescriptHas(rule string) (bool, error) {
	var doc struct {
		Rules map[string]bool `json:"rules"`
	}
	if err := json.Unmarshal(typedRulesFile, &doc); err != nil {
		return false, plugin.Bugf("typed_rules.json: %v", err)
	}
	_, ok := doc.Rules[rule]
	return ok, nil
}

func among(names string) func(string) (bool, error) {
	all := strings.Fields(names)
	return func(rule string) (bool, error) { return slices.Contains(all, rule), nil }
}

// vitestRules are the rules of @vitest/eslint-plugin 1.6.28.
const vitestRules = `consistent-each-for consistent-test-filename consistent-test-it consistent-vitest-vi expect-expect
hoisted-apis-on-top max-expects max-nested-describe no-alias-methods no-commented-out-tests no-conditional-expect
no-conditional-in-test no-conditional-tests no-disabled-tests no-done-callback no-duplicate-hooks no-focused-tests
no-hooks no-identical-title no-import-node-test no-importing-vitest-globals no-interpolation-in-snapshots
no-large-snapshots no-mocks-import no-restricted-matchers no-restricted-vi-methods no-standalone-expect
no-test-prefixes no-test-return-statement no-unneeded-async-expect-function padding-around-after-all-blocks
padding-around-after-each-blocks padding-around-all padding-around-before-all-blocks padding-around-before-each-blocks
padding-around-describe-blocks padding-around-expect-groups padding-around-test-blocks prefer-called-exactly-once-with
prefer-called-once prefer-called-times prefer-called-with prefer-comparison-matcher prefer-describe-function-title
prefer-each prefer-equality-matcher prefer-expect-assertions prefer-expect-resolves prefer-expect-type-of
prefer-hooks-in-order prefer-hooks-on-top prefer-import-in-mock prefer-importing-vitest-globals prefer-lowercase-title
prefer-mock-promise-shorthand prefer-mock-return-shorthand prefer-snapshot-hint prefer-spy-on
prefer-strict-boolean-matchers prefer-strict-equal prefer-to-be-falsy prefer-to-be-object prefer-to-be-truthy
prefer-to-be prefer-to-contain prefer-to-have-been-called-times prefer-to-have-length prefer-todo prefer-vi-mocked
require-awaited-expect-poll require-hook require-local-test-context-for-concurrent-snapshots
require-mock-type-parameters require-test-timeout require-to-throw-message require-top-level-describe unbound-method
valid-describe-callback valid-expect-in-promise valid-expect valid-title warn-todo`

// tanstackRules are the rules of @tanstack/eslint-plugin-query 5.108.6.
const tanstackRules = `exhaustive-deps infinite-query-property-order mutation-property-order no-rest-destructuring
no-unstable-deps no-void-query-fn prefer-query-options stable-query-client`

// reactXRules are the rules of eslint-plugin-react-x 5.28.8, which @eslint-react holds bare and after "x-".
const reactXRules = `error-boundaries exhaustive-deps globals immutability no-access-state-in-setstate
no-array-index-key no-children-count no-children-for-each no-children-map no-children-only no-children-to-array
no-class-component no-clone-element no-component-will-mount no-component-will-receive-props no-component-will-update
no-context-provider no-create-ref no-direct-mutation-state no-duplicate-key no-forward-ref no-implicit-children
no-implicit-key no-implicit-ref no-leaked-conditional-rendering no-missing-component-display-name
no-missing-context-display-name no-missing-key no-misused-capture-owner-stack no-nested-component-definitions
no-nested-lazy-component-declarations no-set-state-in-component-did-mount no-set-state-in-component-did-update
no-set-state-in-component-will-update no-unnecessary-use-prefix no-unsafe-component-will-mount
no-unsafe-component-will-receive-props no-unsafe-component-will-update no-unstable-context-value
no-unstable-default-props no-unused-class-component-members no-unused-props no-unused-state no-use-context purity refs
rules-of-hooks set-state-in-effect set-state-in-render static-components unsupported-syntax use-memo use-state`

// reactRules are the rules of @eslint-react/eslint-plugin 5.28.8.
var reactRules = func() string {
	out := reactXRules
	for _, name := range strings.Fields(reactXRules) {
		out += " x-" + name
	}
	for prefix, names := range map[string]string{
		"jsx-": `no-children-prop no-children-prop-with-children no-comment-textnodes no-key-after-spread
			no-leaked-dollar no-leaked-semicolon no-namespace no-useless-fragment`,
		"rsc-": `function-definition`,
		"dom-": `no-dangerously-set-innerhtml no-dangerously-set-innerhtml-with-children no-find-dom-node no-flush-sync
			no-hydrate no-missing-button-type no-missing-iframe-sandbox no-render no-render-return-value no-script-url
			no-string-style-prop no-unknown-property no-unsafe-iframe-sandbox no-unsafe-target-blank no-use-form-state
			no-void-elements-with-children`,
		"web-api-": `no-leaked-event-listener no-leaked-fetch no-leaked-intersection-observer no-leaked-interval
			no-leaked-resize-observer no-leaked-timeout`,
		"naming-convention-": `context-name id-name ref-name`,
	} {
		for _, name := range strings.Fields(names) {
			out += " " + prefix + name
		}
	}
	return out
}()

// tableOf is the table of the plugin whose rule this key is, and the rule's name in it.
func tableOf(key string) (table, string, bool) {
	rule, _, _ := splitBan(key) // a ban is of its rule
	for _, t := range tables {
		if name, ok := strings.CutPrefix(rule, t.prefix+"/"); ok {
			return t, name, true
		}
	}
	return table{}, "", false
}

// unknownRule says whether the key is of one of the four plugins and its table does not hold it.
func unknownRule(key string) (bool, error) {
	t, name, ok := tableOf(key)
	if !ok {
		return false, nil
	}
	has, err := t.has(name)
	return !has && err == nil, err
}

// releases is what the prints say of the plugins' releases and of React's version.
type releases struct {
	of         map[string]string // by the plugin's prefix; a plugin that states no version is not in it
	belowReact bool              // settings["react-x"].version is a plain version below 19
}

// releasesOf reads them from the prints in have, since a print lists the plugins of its file alone. Each print is judged
// as it is read: one that states a newer major than a table's makes the read unreadable.
func releasesOf(have []wire.Result) (releases, error) {
	out := releases{of: map[string]string{}}
	for i, result := range have {
		if result.Kind != wire.KindRun || result.Stdout == nil {
			continue
		}
		var print struct {
			Plugins  []string        `json:"plugins"`
			Settings json.RawMessage `json:"settings"`
		}
		// The word undefined, or a print that does not read, which is refused where its entries are. The settings are
		// read apart, since a config may hold anything there.
		if json.Unmarshal(result.Stdout.Data, &print) != nil {
			continue
		}
		for _, p := range print.Plugins {
			prefix, named, ok := strings.Cut(p, ":")
			at := strings.LastIndex(named, "@")
			if !ok || at <= 0 {
				continue
			}
			version := named[at+1:]
			listed := ""
			for _, t := range tables {
				if t.prefix != prefix {
					continue
				}
				if major(version) > major(t.release) {
					return out, plugin.Unreadablef(fmt.Sprintf("/have/%d/stdout", i), "%s %s is a newer major than %s, which this plugin reads: the config read did not run", prefix, version, t.release)
				}
				listed = t.release
			}
			// A release that is not the table's is never replaced by one that is.
			if out.of[prefix] == "" || version != listed {
				out.of[prefix] = version
			}
		}
		var settings struct {
			React struct {
				Version any `json:"version"`
			} `json:"react-x"`
		}
		// Settings of another shape state no version of React.
		if json.Unmarshal(print.Settings, &settings) != nil {
			continue
		}
		if v, ok := settings.React.Version.(string); ok {
			if m := plainVersion.FindStringSubmatch(v); m != nil {
				major, err := strconv.Atoi(m[1])
				out.belowReact = out.belowReact || err == nil && major < 19
			}
		}
	}
	return out, nil
}

// major is a version's first number, or -1 where it has none.
func major(version string) int {
	first, _, _ := strings.Cut(version, ".")
	n, err := strconv.Atoi(first)
	if err != nil {
		return -1
	}
	return n
}

// readsTyped says whether the config read takes this rule from the TypeScript print alone. A rule its table does not
// know it takes from both, since nothing says that the rule needs types; the preset still writes it as one that does.
func readsTyped(key string) (bool, error) {
	typed, err := needsTypes(key)
	if err != nil || !typed {
		return false, err
	}
	unknown, err := unknownRule(key)
	return !unknown, err
}

// unsure says whether what the tables hold of this rule may not hold of the installed release: the table does not know
// the rule, or it is @eslint-react's at another release with a React below 19, and not one of versionRules, so what that
// release does of React's version is not known.
func (r releases) unsure(key string) (table, bool, error) {
	t, _, ok := tableOf(key)
	if !ok {
		return t, false, nil
	}
	unknown, err := unknownRule(key)
	if err != nil || unknown {
		return t, unknown, err
	}
	other := r.of[t.prefix] != "" && r.of[t.prefix] != t.release
	return t, t.prefix == scopeMark+"eslint-react" && other && r.belowReact && !slices.Contains(versionRules, key), nil
}

// withReleases adds both releases to the options of each rule that is unsure and is on in one of the prints, so that it
// does not read as equal to the preset's.
func withReleases(resp wire.EntriesResponse, r releases, prints ...[]wire.Entry) (wire.EntriesResponse, error) {
	on := map[string]bool{}
	for _, entries := range prints {
		for _, e := range entries {
			on[e.Key] = on[e.Key] || e.On
		}
	}
	for n, e := range resp.Entries {
		t, unsure, err := r.unsure(e.Key)
		if err != nil {
			return resp, err
		}
		if !unsure || !on[e.Key] {
			continue
		}
		options := map[string]json.RawMessage{}
		if o := strings.TrimSpace(string(e.Options)); strings.HasPrefix(o, "{") {
			if err := json.Unmarshal(e.Options, &options); err != nil {
				return resp, plugin.Unreadablef("/have", "the options of %s are not an object: %v", e.Key, err)
			}
		} else if o != "" && o != "null" {
			options[keptOptions] = json.RawMessage(e.Options)
		}
		add := map[string]string{tableReleaseKey: t.release, uncheckedRelease: r.of[t.prefix]}
		for member, release := range add {
			if release == "" {
				continue
			}
			if options[member], err = marshal(release); err != nil {
				return resp, err
			}
		}
		b, err := marshal(options)
		if err != nil {
			return resp, err
		}
		resp.Entries[n].Options = wire.Value(b)
	}
	return resp, nil
}
