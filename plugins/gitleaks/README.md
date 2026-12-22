# gitleaks

The gitleaks plugin is written on the SDK's `plugin` package, for the `source` target. Its
config is the project's TOML file, read in lower case as gitleaks reads it. The plugin refuses an `[extend]` that
names a url, a rule with no id, and an ignore file, as config or as fixture. The run's working folder is the scratch
folder that holds the placed preset (`gitleaks.toml`, which the preset op writes and `--config {file}` hands the tool)
and the project's config, and the preset op's note says so. A relative `[extend] path` resolves against that folder
and must name the one other TOML file of the config set, whose rules are read as the config's own (one level: that
file may not extend another); an absolute path and one that leaves the folder are refused, naming the path. With no config, the plan places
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

The preset refuses an entry with options or with a value: a gitleaks rule's value is its own regex in the project's
config.

## What works today

- `gragas check` reads `.gitleaks.toml` at the repository's root itself, not through this plugin, and compares the keys
  that the rules name with it.
- `gragas preset` writes `gitleaks.toml` from the rulebook's bindings.
- `gragas prove` runs the rules' example pairs with that preset. If it says that it leaves the tool out, name the
  level with `--level`.
- `gragas plugin record` records a run of the tool.
