# shellcheck

The ShellCheck plugin lints shell scripts, for the `source` target. It takes ShellCheck 0.12.0 alone: the codes its
entries list (`codes.go`) are read from that release's source, since ShellCheck prints no list of them. Put the
`shellcheck` binary of the v0.12.0 release of `koalaman/shellcheck` at `.tools/bin/shellcheck`.

Its config is one `.shellcheckrc`. A directive that would make the run check less than the entries say
(`extended-analysis`) or read files that are not placed (`external-sources=true`) is refused, and so is a key the
plugin does not read. `source`, `source-path` and `shell` pass with a value, and an empty one is refused.
ShellCheck runs no config file as code, so `code_configs` is empty. With no config, the plan places an empty one, so
the run always names its config.

A `.shellcheckrc` with CRLF line ends (a Windows checkout with `autocrlf`) is refused, since ShellCheck itself stops
on it with SC1017. Give the file `eol=lf` in `.gitattributes`.

ShellCheck also reads `shellcheck.*` keys of `.editorconfig` files. The run does not see the project's: the plan places
an `.editorconfig` that ends the search. A project that sets them there moves them to its `.shellcheckrc`.
`SHELLCHECK_OPTS` and an XDG `editorconfig.ini` are kept out only by the engine's scrubbed environment: a run of
ShellCheck outside gragas, with the written config, still reads them.

Entries are keyed by code (`SC2086`), as a finding is. A code only an optional check raises is off until that check is
enabled, so the entries switch a check on by naming its codes. `check-unassigned-uppercase` raises no code of its own
(it widens SC2154), so it is an entry by its name.

A config holds no severity, so the preset writes none: a finding carries the level ShellCheck gives it, with `style`
read as info. A script that needs a waiver takes `# shellcheck disable=SC2086` above the line.

gragas's own read-back check of the written preset (C23) doesn't run for this plugin: every code is on by default,
and that list is longer than the manifest takes. The plugin's test `TestPresetReadBack` reads the preset back.
