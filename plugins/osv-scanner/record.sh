#!/bin/sh
# The recipe of the red-bundle workflow for this plugin: it records osv-scanner 2.7.1's own answers into the new
# bundle's testdata/recordings with `gragas plugin record`. Run from the repository's top with BUNDLE
# (plugins/osv-scanner/<version>) and GRAGAS_BIN set; it installs the tool as the manifest's wiring does.
#
# The scan is offline alone, over a snapshot the project carries at osv-db/osv-scalibr/Go/all.zip, so the snapshot is
# made here: one invented advisory (GO-2099-0002, for example.test/lib below 1.3.0), never a download.
set -eux

: "${BUNDLE:?BUNDLE is the bundle folder}"
: "${GRAGAS_BIN:?GRAGAS_BIN is the gragas binary}"

top=$(pwd -P)
bundle="$top/$BUNDLE"
# gragas refuses a tool found below the project root (a project may not supply its own tool), so the tool is installed
# in a folder of its own, outside $work, the project root this run works in, and the settings' tool-paths name it.
tools=$(mktemp -d)
work=$(mktemp -d)
state=$(mktemp -d)
trap 'rm -rf "$tools" "$work" "$state"' EXIT
mkdir -p "$tools/bin"
env GOBIN="$tools/bin" GOFLAGS=-mod=mod GOWORK=off go install github.com/google/osv-scanner/v2/cmd/osv-scanner@v2.7.1
"$tools/bin/osv-scanner" --version
tool_path=$(cd "$tools/bin" && pwd -P)/osv-scanner
mkdir -p "$work/src" "$work/osv-db/osv-scalibr/Go"

cat > "$work/src/go.mod" <<'EOF'
module example.test/app

go 1.22

require example.test/lib v1.2.0
EOF

cat > "$work/osv-scanner.toml" <<'EOF'
[[IgnoredVulns]]
id = "GO-2099-0001"
effectiveUntil = 2099-01-01T00:00:00Z
reason = "an invented advisory, waiting on a fix"

[[PackageOverrides]]
name = "example.test/lib"
ecosystem = "Go"
ignore = true
effectiveUntil = 2099-06-30
reason = "a test-only dependency"
EOF

python3 -I - "$work/osv-db/osv-scalibr/Go/all.zip" <<'EOF'
import json, sys, zipfile
rec = {
    "schema_version": "1.6.0",
    "id": "GO-2099-0002",
    "modified": "2099-01-01T00:00:00Z",
    "published": "2099-01-01T00:00:00Z",
    "aliases": ["CVE-2099-0002", "GHSA-xxxx-xxxx-xxxx"],
    "summary": "An invented flaw in lib",
    "affected": [{
        "package": {"name": "example.test/lib", "ecosystem": "Go"},
        "ranges": [{"type": "SEMVER", "events": [{"introduced": "0"}, {"fixed": "1.3.0"}]}],
    }],
}
with zipfile.ZipFile(sys.argv[1], "w") as z:
    z.writestr("GO-2099-0002.json", json.dumps(rec))
EOF

# gragas needs git named in its settings (docs/settings.md: programs.git, an absolute, clean path) and a settings file
# that only this account can write, so the file is made here, in $work, and named by GRAGAS_CONFIG for these two runs
# alone. The git identity is set by environment for these runs alone, never in a global git config.
git_path=$(command -v git)
root=$(cd "$work" && pwd -P)
umask 077
cat > "$work/settings.yaml" <<EOF
version: 1
programs:
  git: $git_path
sandbox: netblock
tool-paths:
  $root:
    osv-scanner@2.7.1: $tool_path
EOF
chmod 600 "$work/settings.yaml"

cd "$work"
export GRAGAS_CONFIG="$work/settings.yaml"
export GIT_AUTHOR_NAME=gragas-plugins-record GIT_AUTHOR_EMAIL=gragas-plugins-record@users.noreply.github.com
export GIT_COMMITTER_NAME=gragas-plugins-record GIT_COMMITTER_EMAIL=gragas-plugins-record@users.noreply.github.com
# gragas keeps its lock and run log under $XDG_STATE_HOME/gragas: a state folder of its own, never the caller's.
# It lies outside $work, the project root the run works in, which gragas refuses a state folder inside.
chmod 700 "$state"
export XDG_STATE_HOME="$state"
# record runs the plugin the project's lock names and the approvals record holds, so $work is made a throwaway
# project root, where the bundle is added (its lock lands in $work, not in the repository) and approved.
git init -q "$work"
"$GRAGAS_BIN" plugin add "$bundle" --apply
# approve records only the digest it is given, the installed bundle's: read from the lock that add just wrote.
[ -f "$work/plugins/lock.yaml" ] || { echo "plugin add wrote no lock" >&2; exit 1; }
digest=$(sed -n -E 's/^[[:space:]]*digest: "(sha256:[0-9a-f]{64})"$/\1/p' "$work/plugins/lock.yaml")
[ -n "$digest" ] && [ "$(printf '%s\n' "$digest" | wc -l | tr -d ' ')" = 1 ] || { echo "the lock does not hold one digest" >&2; exit 1; }
"$GRAGAS_BIN" plugin approve osv-scanner@1.0.0 --digest "$digest" --apply
"$GRAGAS_BIN" plugin record "$bundle" --op entries --config osv-scanner.toml --apply
"$GRAGAS_BIN" plugin record "$bundle" --op findings --fixture src/go.mod --fixture osv-db/osv-scalibr/Go/all.zip --apply
