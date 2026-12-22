# osv-scanner

The osv-scanner plugin of plugin contract 3, for osv-scanner 2.7.1 and later 2.7 releases.

osv-scanner has no rules: a finding is an advisory a package matches, and the advisory set changes daily. So there is
one entry, `vulnerability`, always on at severity error, and every finding is keyed by it. The entry's value lists
what `osv-scanner.toml` exempts, each with its reason and date as written. An ignore with no id or no reason, and an id
ignored twice, are refused.

A run is offline alone, over a database the project carries at `osv-db/osv-scalibr/<Ecosystem>/all.zip`. The plugin
never downloads one, and reads no licences.

Every run passes `--no-call-analysis=all`: osv-scanner turns call analysis for Go on by default, and call analysis runs
the project's toolchain.

The value also shows `GoVersionOverride` and `ScanGoModVersion` when the config sets them: both change which Go standard
library advisories a `go.mod` matches.

A run needs a snapshot for every ecosystem among its lockfiles. osv-scanner fails a clean scan that lacks one, but
when another ecosystem has advisories it exits 1 with a report that leaves the missing one out, so the plugin takes a
report beside any error as a run that did not happen.

## A project with an osv-scanner.toml is not scanned at the sandboxed level

gragas reads a TOML config at the sandboxed level. osv-scanner 2.7 walks from the file system's root folder, even for
files named one by one, and the sandbox does not let it open that folder: it finds no lockfile, and the run is reported
as one that did not happen, never as clean. A project with no `osv-scanner.toml` runs at the isolated level and is
scanned. The recordings are made that way.
