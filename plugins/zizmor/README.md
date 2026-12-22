# zizmor

The zizmor plugin of plugin contract 3, for zizmor 1.32.0. One entry for each of the 41 audits of that release; an entry's
value lists the ignores the config holds for it. The run is offline.

Known gap: zizmor honours a `# zizmor: ignore[<audit>]` comment in a workflow, and this bundle does not list it in an
entry's value, so a finding waived that way is waived without being shown.

The manifest names no install command. Install the release where the grant looks for it:
`cargo install --locked --version 1.32.0 --root .tools zizmor`.
