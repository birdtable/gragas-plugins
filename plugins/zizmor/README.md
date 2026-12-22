# zizmor

The zizmor plugin of plugin contract 3, for zizmor 1.32.0. One entry for each of the 41 audits of that release; an entry's
value lists the ignores the config holds for it, and the audit's own `config` where the config sets one. The run is
offline, takes the default persona, and fails on a file it cannot parse, so that such a file never reads as clean.

An audit that cannot report in that run has its entry off: `impostor-commit`, `known-vulnerable-actions`,
`ref-confusion` and `stale-action-refs` need the network, and `anonymous-definition`, `concurrency-limits`,
`secrets-outside-env`, `self-hosted-runner` and `undocumented-permissions` report only to a stricter persona.
`forbidden-uses` is on only when its config sets `allow` or `deny`. Parts of `artipacked`, `excessive-permissions`,
`insecure-commands`, `misfeature`, `obfuscation`, `ref-version-mismatch`, `superfluous-actions`, `template-injection` and
`unpinned-images` also need a stricter persona, so a run here does not report them.

Known gap: zizmor honours a `# zizmor: ignore[<audit>]` comment in a workflow, and this bundle does not list it in an
entry's value, so a finding waived that way is waived without being shown.

The manifest names no install command. Install the release where the grant looks for it:
`cargo install --locked --version 1.32.0 --root .tools zizmor`.
