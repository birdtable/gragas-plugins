package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// enableableAt is the golangci-lint release enableable is of.
const enableableAt = "2.15.0"

// formatterNames are the formatters of that release, in order. A formatter is no linter: the tool takes it under
// formatters.enable alone.
var formatterNames = []string{"gci", "gofmt", "gofumpt", "goimports", "golines", "swaggo"}

// enableable are the names golangci-lint takes in linters.enable, as `golangci-lint linters --json` of the release
// enableableAt prints them. A formatter, typecheck, a name from before v2 and a linter of a later release are not
// among them.
var enableable = strings.Fields(`
	arangolint asasalint asciicheck bidichk bodyclose canonicalheader clickhouselint containedctx contextcheck
	copyloopvar cyclop decorder depguard dogsled dupl dupword durationcheck embeddedstructfieldcheck errcheck
	errchkjson errname errorlint err113 exhaustive exhaustruct exhaustruct_v5 exptostd fatcontext forbidigo
	forcetypeassert funcorder funlen ginkgolinter gocheckcompilerdirectives gochecknoglobals gochecknoinits
	gochecksumtype gocognit goconst gocritic gocyclo godoclint godot godox goheader gomoddirectives gomodguard
	gomodguard_v2 goprintffuncname gosec gosmopolitan govet grouper iface importas inamedparam ineffassign
	interfacebloat intrange iotamixing ireturn lll loggercheck maintidx makezero mirror misspell mnd modernize
	musttag nakedret nestif nilerr nilnesserr nilnil nlreturn noctx noinlineerr nolintlint nonamedreturns
	nosprintfhostport paralleltest perfsprint prealloc predeclared promlinter protogetter reassign recvcheck
	revive rowserrcheck sloglint spancheck sqlclosecheck staticcheck tagalign tagliatelle testableexamples
	testifylint testpackage thelper tparallel unconvert unparam unqueryvet unused usestdlibvars usetesting
	varnamelen wastedassign whitespace wrapcheck wsl wsl_v5 zerologlint
`)

// refuseUnknown refuses, by name, an entry that cannot be switched on: one of another target than source, which the
// tool does not cover, and one whose key golangci-lint cannot enable, since the preset writes every key into
// linters.enable and the tool refuses the whole file for one it does not know.
func refuseUnknown(entries []wire.PresetEntry) error {
	for i, e := range entries {
		if e.Target != "source" {
			return plugin.Refusedf(fmt.Sprintf("/entries/%d/target", i), "%s: golangci-lint does not cover the target %s, so %s cannot be switched on", e.Rules[0], e.Target, e.Key)
		}
		if slices.Contains(formatterNames, e.Key) {
			if len(e.Options) > 0 && string(e.Options) != "{}" {
				return plugin.Refusedf(fmt.Sprintf("/entries/%d/options", i), "%s is a formatter, which takes no options in an entry: write formatters.settings.%s in %s", e.Key, e.Key, settingsInput)
			}
			continue
		}
		if !slices.Contains(enableable, e.Key) {
			return plugin.Refusedf(fmt.Sprintf("/entries/%d/key", i), "%s is neither a linter golangci-lint %s can enable nor one of its formatters, so it would refuse the whole file", e.Key, enableableAt)
		}
	}
	return nil
}
