# Changelog of the go-vet plugin

## 4.0.0

Since 3.0.1. A major version: the manifest is plugin.json, where it was manifest.json. It is the only version the folder
holds.

- A preset: the plugin writes one file, `go-analyzers.json`, placed at `.gragas/presets/go/`, from the entries'
  options: `build`, the path of the `tool` line that runs, and `flags`, handed to `go vet` as `-<entry>.<name>=<value>`,
  a list joined by commas.
- `plan` reads that file, so a `tools/go.mod` with several tool lines runs the one it names. A flag the analyzers do not
  know ends the run as not run. A placed file that is missing or does not read is refused.
