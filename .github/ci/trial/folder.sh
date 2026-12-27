# shellcheck shell=bash
# Sourced by person.sh for folder-ts and folder-go, after the project was set up in the root of its repository. The
# same project in a folder of a repository is not served, and gragas says so. The home is the same, so every plugin is
# approved already and init gets as far as it can.
#   1. new there: init ends not ready, names a tool in plain words, writes nothing, and prints no line to add;
#   2. with the files there already, moved in from the root: check ends not ready or on findings, and names each tool
#      whose build asks for a line; a tool that needs none has a row.
says='is not served yet for a project in a folder of its repository'
needing=()
for name in "${served[@]}"; do [ "$name" = golangci-lint ] || needing+=("$name"); done

new=$work/new-below
mkdir -p "$new"
git -C "$new" init -q -b main
committed "$new" empty
git -C "$new" branch base
mkdir "$new/app"
# The person's own files, as they were before init: the commit named project.
before=$(git -C "$folder" log --format=%H --grep='^project$' -n 1)
git -C "$folder" archive "$before" | tar -x -C "$new/app"
committed "$new" project
printf '  %s:\n' "$new/app" >>"$home/.config/gragas/settings.yaml"
sed -n '/^    [a-z]/p' "$home/.config/gragas/settings.yaml" | awk '!seen[$0]++' >"$work/paths"
{
  cat "$work/paths"
  printf '  %s:\n' "$work/moved/app"
  cat "$work/paths"
} >>"$home/.config/gragas/settings.yaml"

below() {
  local where=$1
  shift
  in_env "$where" "$home" env GRAGAS_BASE_REF=base COLUMNS=10000 "$gragas" "$@" </dev/null
}
pinned=$(jq -r '[.tags[] | select(startswith("part:")) | ltrimstr("part:")] | join(",")' "$folder/.gragas/pin.json")
for apply in "" --apply; do
  ended=0
  below "$new/app" init --kind project --rulebook gragas-rules --from "$from" --version "$version_made" \
    --kinds "$kinds" --parts "$pinned" ${apply:+"$apply"} >"$work/below.out" 2>&1 || ended=$?
  echo "---------------- init ${apply:-without --apply} in a folder of the repository, ended $ended"
  cat "$work/below.out"
  [ "$ended" != 0 ] || fail "init ${apply:-without --apply} in a folder ends 0"
  grep -q -F 'not ready' "$work/below.out" || fail "init ${apply:-without --apply} in a folder does not say not ready"
  grep -q -F "$says" "$work/below.out" || fail "init ${apply:-without --apply} in a folder does not say that a tool is not served there"
  if grep -E 'needs a line, which gragas never writes|^Add these to the project|^Or save |goes in ' "$work/below.out"; then
    fail "init ${apply:-without --apply} in a folder prints a line to add"
  fi
done
left=$(git -C "$new" status --short --ignored)
[ -z "$left" ] || { printf '%s\n' "$left"; fail "init in a folder wrote something"; }

moved=$work/moved
git clone -q "$folder" "$moved"
git -C "$moved" branch -q base origin/base
mkdir "$moved/app"
while IFS= read -r name; do git -C "$moved" mv "$name" "app/$name"; done < <(git -C "$moved" ls-tree --name-only HEAD)
committed "$moved" "the project moved into a folder"
cp -R "$folder/node_modules" "$moved/app/node_modules" 2>/dev/null || echo "no npm package to take along"
ended=0
below "$moved/app" check || ended=$?
echo "check in a folder ended $ended"
[ "$ended" != 0 ] || fail "check of a project in a folder ends 0"
below "$moved/app" check --json >"$work/below.json" 2>"$work/below.err" || true
if ! jq -e '(.findings | type) == "array" and (.not_checked | type) == "array"' "$work/below.json" >/dev/null; then
  cat "$work/below.err"
  fail "check in a folder gave no JSON to judge"
else
  jq -c '.findings[], .not_checked[]' "$work/below.json"
  for name in "${needing[@]}"; do
    jq -e --arg t "$name" --arg s "$says" 'any(.findings[]; .fails and (.msg | contains($t + " " + $s)))' \
      "$work/below.json" >/dev/null || fail "check in a folder has no failing finding that says $name is not served there"
  done
  if [[ " ${served[*]} " == *" golangci-lint "* ]]; then
    jq -e 'any(.not_checked[]; (.msg // "") | startswith("golangci-lint: in a project in a folder of its repository"))' \
      "$work/below.json" >/dev/null || fail "check in a folder has no row for golangci-lint, which needs no line"
  fi
fi

[ "$red" = 0 ] || { echo "::error::red: the errors above name each thing that failed"; exit 1; }
echo "proved: in a folder of its repository init ends not ready and writes nothing, and check names ${needing[*]}"
