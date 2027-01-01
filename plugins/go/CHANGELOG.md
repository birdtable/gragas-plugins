# Changelog of the go plugin

## 5.0.2

Since 5.0.1. The module is the same.

- The manifest says that the tool needs a Go module (`wiring.go_module`): where no `go.mod` lies in the project's
  folder or above it, `gragas` prints no hook line and no run line of it, and says why. A `gragas` without the
  `go-module` feature refuses the plugin.

## 5.0.1

Since 5.0.0.

- The manifest says how gragas reads the version in what `go version` prints, which must be a release
  major.minor.patch.
- No step of the plan places a file: the runs take `tools/go.mod` and `tools/go.sum` from the folder the plan read
  them in.

## 5.0.0

Since 4.0.0.

- Built on gragas-plugin-sdk at commit 3b464163.
- The plugin builds `go-analyzers.json`, the analyzers that are on and their flags, and the plan runs those alone.
  What `go vet` cannot do is named as not done. The delivery is `place`.
- A flag's value is a list of words, also for one word, and `entries` reads it back as one. An entry whose options would not read back from the built
  file as written is refused, with what to write.
- `go tool` is asked for the build by the tool line's whole path.
- `entries` reads `go-analyzers.json`, one entry for each analyzer that runs, so a project's file can be compared with
  the one the release builds.
- The run line is the analyzers' own command with `--config`.
- The install line names the analyzers' command, `.../go-analyzers/v3/cmd/go-analyzers`.

## 4.0.0

Since 3.0.1. A major version: the manifest is plugin.json, where it was manifest.json. It is the only version the folder
holds. The plugin does what 3.0.1 did: it writes no preset, so an entry has no options for it to write.

The plugin is named `go`, as its tool is, where it was named `go-vet`: gragas releases a plugin only under its tool's
name. Its folder is `plugins/go`, and its release tags begin `go/`. A lock or a plugin source that names `go-vet` names
`go` to take this version. The tool is `go` as before, so a rule that binds it needs no change.
