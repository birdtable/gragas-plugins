# gitleaks

The gitleaks plugin is written on the SDK's `plugin` package, for the `source` target. It serves one TOML config,
read in lower case as gitleaks reads it, and one file it extends.

## The config

The default rules of the release must be in: `useDefault = true` under `[extend]`, in the config or in the file it
extends. With no config, the plan places one that says so, and the run always names its config.
So the run does not read `GITLEAKS_CONFIG`. `compare` reads the project's `.gitleaks.toml`: a config that the project's
own runs name by that variable is not compared.

The keys served are `title`, `description`, `minVersion`, `extend` and `rules`; under `[extend]`, `path`, `url`,
`useDefault` and `disabledRules`; in a rule, `id`, `description`, `path`, `regex`, `secretGroup`, `entropy`,
`keywords`, `tags`, `required` and `skipReport`; in a `required` table, `id`, `withinLines` and `withinColumns`.
Any other key is refused, `allowlist` and `allowlists` among them: to switch a default rule off, name it in
`disabledRules`, which shows as an entry that is off, as does a rule with `skipReport`. A rule with the id of a
default rule is refused; a rule of the project's own takes an id of its own. So are an `[extend]` that names a url, a
rule with no id, and an ignore file, as config or as fixture.

The plan reads the built file that the config extends, `.gragas/presets/gitleaks/gitleaks.toml`, and places it for the run.

A relative `[extend] path` resolves against the scratch folder, which holds the config and is the run's working
folder, and must name the other TOML file of the config set. That file is held to the same keys and may not extend
another. An absolute path and one that leaves the folder are refused.

Entries are keyed by gitleaks's rule id: the default rules of the release less those in `disabledRules`, and the
config's own `[[rules]]`. The list of default ids, `default-rules.txt`, is written by `TestDefaultRules -update` from
the `config/gitleaks.toml` that gitleaks 8.30.1 compiles in, and the test reds when the file's digest or its rules
change; so the bundle takes 8.30.1 alone, since a patch release may add a default rule.

## A run

The run is `gitleaks dir --redact` with a JSON report on stdout. A finding takes its rule's description as its
message, and the plugin never reads the text a rule matched. Of what gitleaks writes to stderr, an answer holds only a
file path taken from its log, in the reason of a run that did not run. A leak in the config is not a finding; a leak
anywhere else that is not a fixture makes the run one that did not run.

The run reads files, not the git history. A shallow checkout, which holds the files of the last commit, is enough for
it, and a secret that only an earlier commit holds is not found.

**A file that was not scanned is never clean.** The run is at debug level, where gitleaks says what it skipped. A
binary file, a path the default allowlist skips (a picture or a PDF is one), a file it may not read and a file it failed on
each make the run one that did not run, and its why lists the leaks found and then each file with the reason, ten of
each at most. So does an archive, which gitleaks does not open here: the plugin knows one by its name, as gitleaks
does. An empty file is clean. Leave such a file out of what is checked.

## Waiving a leak

A leak is waived by `gitleaks:allow gragas waiver <id>`, in a comment on the line the leak starts on. It waives every
leak that starts on that line. The comment without `gragas waiver` and an id waives nothing, and neither does one on
the line above.

The plugin reads the line from the file as the run had it: after the scan, a second round runs `gitleaks version` and
collects the files with leaks, 256 at most, 16 to a run. A line it cannot read holds no waiver, so the leak stands; a
collected file over 1 MiB, or 16 that are more than 8 MiB together, ends the run in an error. Both limits are gragas's.

## The built file

`build` writes `gitleaks.toml`, which holds `useDefault = true` and, in `disabledRules`, each rule the root's entries
switch off. The project's `.gitleaks.toml` extends it by `[extend] path`, and the run line names no `--config`. A config
that sets `useDefault`, or extends another file, gets no line. gitleaks reads one config for every file and fails a run
on every leak, so what is asked of some folders or files only, and the warning level, are named as not done. A default
rule stays on where nothing switches it off, and a rule that no default rule has the id of is named as not done. It
refuses an entry with options or with a value: a gitleaks rule's value is its own regex in the project's config.

A rule on trial fails a run like any other, and is named as not done.

`compare` reads `.gitleaks.toml` and the file it extends. A default rule switched off that the entries want on is weaker,
and so is a config without the default rules. A rule of the project's own is listed as extra.

## The cases

The planted cases use rules the cases' own config defines, so no tracked file holds a secret's shape, and no path
holds the name the secret scan exempts. The recordings are of gitleaks 8.30.1, in the layout `gragas plugin record`
writes: the config round of `entries`, run with the plan's argv over the null device, and the rounds of four findings
calls.

## What works today

- `gragas check` reads `.gitleaks.toml` at the repository's root itself, not through this plugin, and compares the keys
  that the rules name with it.
- `build` writes `gitleaks.toml` from the rulebook, and `compare` sets the project's config against it.
- `gragas prove` runs the rules' example pairs with that file. If it says that it leaves the tool out, name the
  level with `--level`.
- `gragas plugin record` records a run of the tool.

## Setting gitleaks up for gragas

gragas starts no program below the project, so a gitleaks in `.tools/bin` there is not taken, also when a `tool-paths`
line names it. Install gitleaks 8.30.1 in a folder of its own outside every project:

```sh
GOBIN=/home/me/tools/gitleaks go install -tags=gore2regex -ldflags=-X=github.com/zricethezav/gitleaks/v8/version.Version=8.30.1 github.com/zricethezav/gitleaks/v8@v8.30.1
```

Then name it under `tool-paths` in gragas's settings file (`~/.config/gragas/settings.json`). Both paths are absolute, the project's as `pwd -P` prints it:

```json
{
  "version": 1,
  "tool-paths": {
    "/home/me/src/shop": {
      "gitleaks@8.30.1": "/home/me/tools/gitleaks/gitleaks"
    }
  }
}
```

To name it for every project, write the `gitleaks@8.30.1` line in the tools file instead.
Set `sandbox: netblock` in the settings file: a read of `.gitleaks.toml` through this plugin needs that block.
gragas's `docs/settings.md`, "Which reads need the block", says more.
