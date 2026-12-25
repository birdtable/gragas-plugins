#!/bin/sh
# sh gate/wasm-update.sh <plugin>: writes plugin.wasm, and its digest in plugin.json, into the one bundle folder
# plugins/<plugin>/<version>/ that RELEASES does not record, built by gate/build-wasm.sh with the pin of
# gate/pins.conf; it writes nothing else, and never a released folder. It is run by gate/wasm's test under -update,
# which golden-update.yml dispatches, so it runs on a GitHub-hosted runner of GitHub Actions alone.
set -eu

if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
  echo "gate/wasm-update.sh runs on a GitHub-hosted runner of GitHub Actions alone" >&2
  exit 1
fi
[ $# -eq 1 ] || { echo "wasm-update: usage: sh gate/wasm-update.sh <plugin>" >&2; exit 2; }
plugin=$1
case "$plugin" in '' | *[!a-z0-9-]*) echo "wasm-update: '$plugin' is not a plugin folder's name" >&2; exit 2 ;; esac
cd "$(dirname "$0")/.."
root=$(pwd -P)

# Released is what gate/plugins.sh takes for released: <plugin>/v<version> as a RELEASES line's first word.
released=$(awk '!/^#/ && NF { print $1 }' RELEASES)
found=
n=0
for b in "plugins/$plugin"/*/; do
  [ -f "${b}plugin.json" ] || continue
  if printf '%s\n' "$released" | grep -q -x -F -- "$plugin/v$(basename "$b")"; then continue; fi
  found="$found ${b%/}"
  n=$((n + 1))
done
[ "$n" -eq 1 ] || {
  echo "wasm-update: plugins/$plugin holds $n bundle folders that RELEASES does not record, and one is written:${found:- none}" >&2
  exit 1
}
dir=${found# }
[ "$(grep -c '"wasm": "sha256:[0-9a-f]*"' "$dir/plugin.json")" = 1 ] || {
  echo "wasm-update: $dir/plugin.json does not hold one wasm digest line" >&2
  exit 1
}

pin=$(sh gate/read-pins.sh GOTOOLCHAIN)
tmp=$(mktemp -d)
trap 'rm -f "$tmp/plugin.wasm" "$tmp/plugin.json"; rmdir "$tmp"' EXIT
GO_PIN=$pin sh gate/build-wasm.sh "$root/plugins/$plugin" "$tmp/plugin.wasm"
sum=$(sha256sum < "$tmp/plugin.wasm" | cut -d ' ' -f 1)
awk -v sum="$sum" '{ sub(/"wasm": "sha256:[0-9a-f]*"/, "\"wasm\": \"sha256:" sum "\""); print }' "$dir/plugin.json" > "$tmp/plugin.json"
cat "$tmp/plugin.wasm" > "$dir/plugin.wasm"
cat "$tmp/plugin.json" > "$dir/plugin.json"
echo "wasm-update: $dir: plugin.wasm sha256:$sum"
