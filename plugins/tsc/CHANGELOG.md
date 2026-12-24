# tsc

## 4.0.0

Since 3.1.1. A major version: the manifest is plugin.json, where it was manifest.json. It is the only version the folder
holds. The manifest names the tool's config file and the comments that turn a finding off.

The preset refuses an entry it cannot write (another target, or one of two that set a key otherwise), by name, where
it left it out with a note.

A run over source files, as `gragas prove` hands them, runs `tsc` on the sent config, not on a file.

## 3.1.1

Update from 3.0.0.

- A preset that sets `noCheck` is refused. In a config, the run's `--noCheck false` wins over it.
- A run emits nothing, and its build info goes to the scratch folder.
