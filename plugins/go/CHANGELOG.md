# Changelog of the go plugin

## 5.0.0

Since 4.0.0. A major version: the plugin is built on gragas-plugin-sdk v0.17.0, and a gragas that reads only the
plugins before it does not load this one. It does what 4.0.0 did.

## 4.0.0

Since 3.0.1. A major version: the manifest is plugin.json, where it was manifest.json. It is the only version the folder
holds. The plugin does what 3.0.1 did: it writes no preset, so an entry has no options for it to write.

The plugin is named `go`, as its tool is, where it was named `go-vet`: gragas releases a plugin only under its tool's
name. Its folder is `plugins/go`, and its release tags begin `go/`. A lock or a plugin source that names `go-vet` names
`go` to take this version. The tool is `go` as before, so a rule that binds it needs no change.
