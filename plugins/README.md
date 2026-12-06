# plugins

The plugins of plugin contract 1. Each is a Go module (`plugins/<tool>`); a bundle is `plugins/<tool>/<version>/`:

    plugin.yaml          the manifest, with the digest of plugin.wasm
    plugin.wasm          the module, built for wasip1
    testdata/cases       a request and its response, one folder a case (replayed by the module's tests)
    testdata/fixtures    the planted and the clean files a run reads
    testdata/recordings  made by `gragas plugin record`

Rebuild the module, then write its digest into `plugin.yaml` (`TestManifestDigest` refuses a stale one):

    GOWORK=off CGO_ENABLED=0 GOOS=wasip1 GOARCH=wasm go -C plugins/<tool> build -trimpath -buildvcs=false -ldflags=-buildid= -o <version>/plugin.wasm .
    shasum -a 256 plugins/<tool>/<version>/plugin.wasm

The digests in the manifests come from go1.27.4, the pin of `gate/pins.conf`; a build under another Go gives another digest.
Build with the pin (`GOTOOLCHAIN=go1.27.4`).

The ESLint plugin wraps the SDK's plan: the config round runs `--print-config` on the plugin's own `probe.js` at the
sandboxed level, since an ESLint config is code.

The Conftest plugin does not use `declarative`: its config is `conftest.toml` and its entries are the
`deny`, `violation` and `warn` rules of the Rego files that config names, which an adapter's data cannot say. It is
written on the SDK's `plugin` package (`plugins/conftest`): the config round reads the policy folders, the run places
their files, and the findings come from `conftest test --output json`. Its keys are read in lower case, as
Conftest reads them. The run names `conftest.toml` with `--config-file` when the project has one, and with none it
refuses a `conftest.<ext>` at the root that Conftest would find for itself. Its recordings are made against Conftest 0.71.1
(`gragas plugin record`, with the policy file brought in as a config file, so a recording's policy sits at the root).

The dependency-cruiser plugin wraps the SDK's plan as the ESLint plugin does: its config may be a JS module, so the
config round cruises the plugin's own empty `probe.js` at the isolated level, and the entries are the forbidden rules of
the rule set the JSON report says it used (`/summary/ruleSetUsed/forbidden`), keyed by name, with a rule's `to` as the
value and its `from` as the options. The plan refuses a config that extends, imports or requires a file by a relative
or absolute path, since it places only the config; an extends of a package is the tool's to resolve. The SDK's list
placement writes bare names, and `forbidden` is a list of mappings, so the plugin writes each rule whole (`name`, `severity`,
`from`, `to`) in place of its name, keeping the declarative preset's choice of entries and its notes. The preset refuses
a rule with no `from` or no `to`, which dependency-cruiser does not load. Its cases are made against dependency-cruiser
18.9.0, with the scratch folder written `/s`; case 1-entries is the tool's run over the file case 11-preset writes, the
read-back of check C23.

The gitleaks plugin is written on the SDK's `plugin` package too (`plugins/gitleaks`), for the `source` target. Its
config is the project's one TOML file, read in lower case as gitleaks reads it. The plugin refuses an `[extend]` that
names a path or a url, a rule with no id, and an ignore file, as config or as fixture. With no config, the plan places
one that extends the defaults, so the run always names its config. Its entries are keyed by gitleaks's rule id: the
config's own `[[rules]]` and, with `useDefault`, the default rules of the release, less those in `disabledRules`. The
list of default ids, `default-rules.txt`, is written by `TestDefaultRules -update` from the `config/gitleaks.toml` that
gitleaks 8.30.1 compiles in, and the test reds when the file's digest or its rules change; so the bundle takes 8.30.1
alone, since a patch release may add a default rule. The run is `gitleaks dir --redact` with a JSON report on stdout.
A finding takes its rule's description as its message, and the plugin never reads the text a rule matched. A
reported path is compared with the scratch folder with both read in slashes, as gitleaks reports with slashes on
Windows too. A leak in the config is not a finding; a leak anywhere else that is not a fixture makes the run one that
did not run, never a clean one. The planted cases use rules the cases' own config defines, so no tracked file holds a
secret's shape, and no path holds the name the secret scan exempts. Its recording is the config round of gitleaks 8.30.1, run with the plan's argv over
the null device, in the layout `gragas plugin record` writes.

The ast-grep plugin (`plugins/ast-grep`) is the SDK's declarative one over one file of YAML documents. Its rules are
`rules.yml`, a rule to a document opened by `---`, written by the preset in the order of the keys and read back the same
way, and its run is `ast-grep scan --rule rules.yml`, so the project needs no `sgconfig.yml` and no rules folder. The
pinned ast-grep reads every document of such a file (`multidoc_test.go` runs the real tool over one). Its recording is a
run of ast-grep 0.51.0 over the rules of case 2-findings, in the layout `gragas plugin record` writes.

The osv-scanner plugin is written on the SDK's `plugin` package (`plugins/osv-scanner`), for the `source` target and
osv-scanner 2.7.1 alone (`>=2.7.1 <2.8.0`). osv-scanner has no rules: a finding is an advisory a package matches, and
the advisory set changes daily. So the plugin has one entry, `vulnerability`, always on at severity `error`, and every
finding is keyed by it; a binding is to that key, never to an advisory id. A finding is one group of advisories one
package matches, at the manifest or lockfile the package was read from; its message names the package, its version, its
ecosystem and the group's ids and aliases, and its url is the osv.dev page of the group's first id. The run is offline
only (`scan source --offline --format json`, with `--config` naming the one `osv-scanner.toml` the plan places, since a
config found beside a manifest is otherwise dropped with a logged error), over a snapshot the fixtures carry at
`osv-db/osv-scalibr/<Ecosystem>/all.zip`. The plugin never downloads a snapshot: a run with none is refused, naming
`osv-scanner scan source --offline-vulnerabilities --download-offline-databases --local-db-path osv-db <project>`. The
entry's value is `{"exemptions": [...]}`: each `IgnoredVulns` id and each `PackageOverrides` package that ignores
advisories, with `reason` and the date as written (`effectiveUntil`, or the deprecated `ignoreUntil`). The plugin refuses
an ignore with no id, an exemption with no reason, an id ignored twice, a licence setting (licences are not read), and a
key osv-scanner would not decode. Only exit 0 (clean) and 1 (advisories found) are a finished scan; 127, 128 and 130 did
not run. Its cases are the plugin's answers to requests its own tests write (`TestCases -update`): none is a recording
of the tool yet, and the config round over a folder holding no manifest (`--allow-no-lockfiles`) is the plugin's reading
of osv-scanner's source, to be held by a recording.
