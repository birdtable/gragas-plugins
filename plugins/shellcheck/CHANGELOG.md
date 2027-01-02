# Changelog of the shellcheck plugin

## 1.0.0

The first release.

- ShellCheck 0.12. `build` writes `run.sh`, which lints every shell file git tracks, found by its ending or its first
  line.
- Entries: the level findings are reported from, and single codes.
- A directive that turns checks off for a whole file, or every check for a command, is red.
- `compare` reads `.shellcheckrc`.
