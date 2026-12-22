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
