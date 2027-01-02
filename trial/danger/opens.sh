#!/usr/bin/env bash
# The committed module is the one this source builds, and the pinned gragas opens the bundle: its manifest, its module and its stored cases.
set -euo pipefail
. "${GITHUB_WORKSPACE:?}/trial/danger/common.sh"

(cd "$root" && sh gate/build-wasm.sh plugins/danger "$work/rebuilt.wasm")
sha256sum "$root/plugins/danger/1.0.0/plugin.wasm" "$work/rebuilt.wasm"
cmp "$root/plugins/danger/1.0.0/plugin.wasm" "$work/rebuilt.wasm" || fail "the source builds other bytes than the committed module"

build_gragas
mkdir -p "$work/tree/plugins/danger"
cp -R "$root/plugins/danger/1.0.0" "$work/tree/plugins/danger/1.0.0"
printf '{"version": 1, "programs": {"git": "%s"}, "sandbox": "netblock"}\n' "$(command -v git)" >"$work/settings.json"
chmod 600 "$work/settings.json"
cd "$work/tree"
git init -q
GRAGAS_CONFIG="$work/settings.json" XDG_STATE_HOME="$work/state" "$work/gragas" plugin test plugins/danger/1.0.0
