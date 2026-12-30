# Changelog of the go plugin

## 5.0.0

Since 4.0.0.

- Built on gragas-plugin-sdk at commit 8f9dd672.
- The plugin builds `go-analyzers.json`, the analyzers that are on and their flags, and the plan runs those alone.
  What `go vet` cannot do is named as not done. The delivery is `place`, where it was `none`.
- `go tool` is asked for the build by the tool line's whole path. By its last element it could give one of Go's own
  tools.
- The run line is the analyzers' own command with `--config`, where it was `go vet -vettool`.
- The install line names the analyzers' command, `.../go-analyzers/v3/cmd/go-analyzers`. It named the module's root,
  which holds no command, so the tool line it wrote could not be run.

## 4.0.0

Since 3.0.1. A major version: the manifest is plugin.json, where it was manifest.json. It is the only version the folder
holds. The plugin does what 3.0.1 did: it writes no preset, so an entry has no options for it to write.

The plugin is named `go`, as its tool is, where it was named `go-vet`: gragas releases a plugin only under its tool's
name. Its folder is `plugins/go`, and its release tags begin `go/`. A lock or a plugin source that names `go-vet` names
`go` to take this version. The tool is `go` as before, so a rule that binds it needs no change.
