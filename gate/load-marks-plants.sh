#!/bin/sh
# sh gate/load-marks-plants.sh: gate/load-marks.sh over a made-up book in a temporary folder, with no network. With
# all nine bindings there and unmarked it is green, each has its mark before options, or last where there are none,
# and with the marks taken out every file is byte for byte what it was. With one missing, or
# one marked already, it is red with that name and writes nothing.
set -eu
script=$(pwd -P)/gate/load-marks.sh
w=$(mktemp -d)
trap 'rm -rf "$w"' EXIT
failed=0
say() { echo "::error::load-marks-plants: $1"; failed=1; }

# <file> <rule> <entry>, one binding a line.
cat >"$w/names" <<'NAMES'
rulebook/framework/react/rules/components.jsonl react.components.1 react-components-1-query-in-view
rulebook/framework/react/rules/routing.jsonl react.routing.5 react-routing-5-loader-fetch
rulebook/framework/react/rules/routing.jsonl react.routing.11 react-routing-11-markup-in-route
rulebook/program/service/rules/consumers.jsonl service.consumers.8 service-consumers-8-strict-schema
rulebook/program/service/rules/consumers.jsonl service.consumers.8 service-consumers-8-disallow-unknown
rulebook/program/web/rules/content.jsonl web.content.11 web-content-11-config-import
rulebook/program/web/rules/states.jsonl web.states.5 web-states-5-zero-fallback
rulebook/program/web/rules/states.jsonl web.states.5 web-states-5-zero-fallback-ts
rulebook/program/web/rules/structure.jsonl web.structure.5 web-structure-5-browser-global
NAMES

# book <folder>: each rule with its bindings, some with options, and one the script does not name, and a rule of no name of its own.
book() {
  while read -r file rule entry; do
    mkdir -p "$1/$(dirname "$file")"
    echo "$rule $entry" >>"$1/$file.names"
  done <"$w/names"
  find "$1" -name '*.names' | while read -r names; do
    file=${names%.names}
    jq -R -s -c 'split("\n") | map(select(. != "") | split(" ")) | group_by(.[0])[]
      | {id: .[0][0], strength: "must", bindings: (map({tool: "ast-grep", entry: .[1]}
        + if .[1] | IN("react-components-1-query-in-view", "react-routing-5-loader-fetch",
            "service-consumers-8-strict-schema", "web-states-5-zero-fallback") then {options: {a: 1}} else {} end) + [{tool: "review", entry: "other"}])}' \
      "$names" >"$file"
    echo '{"id":"made.up.1","strength":"may"}' >>"$file"
    rm "$names"
  done
}
rules() { (cd "$1" && find rulebook -type f | LC_ALL=C sort | while read -r f; do echo "$f"; jq -c "$2" "$f"; done); }

book "$w/green"
rules "$w/green" . >"$w/before"
if ! sh "$script" "$w/green"; then say "nine unmarked bindings are refused"; fi
while read -r file rule entry; do
  jq -s -e --arg rule "$rule" --arg entry "$entry" \
    '[.[] | select(.id == $rule) | .bindings[] | select(.entry == $entry) | .shown_by | length > 0] == [true]' \
    "$w/green/$file" >/dev/null || say "$rule $entry has no mark"
  jq -s -e --arg rule "$rule" --arg entry "$entry" \
    '[.[] | select(.id == $rule) | .bindings[] | select(.entry == $entry)
      | keys_unsorted == ["tool", "entry", "shown_by"] + if has("options") then ["options"] else [] end] == [true]' \
    "$w/green/$file" >/dev/null || say "$rule $entry: shown_by is not in its place"
done <"$w/names"
rules "$w/green" 'del(.bindings[]?.shown_by)' >"$w/after"
cmp -s "$w/before" "$w/after" || say "the step changed more than the marks"
marked=$(rules "$w/green" . | grep -o '"shown_by"' | wc -l | tr -d ' ')
[ "$marked" = 9 ] || say "$marked bindings are marked, not 9"

# red <what> <folder> <name>: the script ends red, names <name> and leaves the book as it was.
red() {
  rules "$2" . >"$w/before"
  code=0
  said=$(sh "$script" "$2" 2>&1) || code=$?
  rules "$2" . >"$w/after"
  case "$code $said" in
    "1 "*"$3"*) cmp -s "$w/before" "$w/after" || say "$1: the book was written" ;;
    *) say "$1: not red with its name (exit $code): $said" ;;
  esac
}
states=rulebook/program/web/rules/states.jsonl
book "$w/missing"
jq -c 'del(.bindings[]? | select(.entry == "web-states-5-zero-fallback-ts"))' "$w/missing/$states" >"$w/rules"
cp "$w/rules" "$w/missing/$states"
red "a binding that is not there" "$w/missing" "web.states.5 web-states-5-zero-fallback-ts: 0 bindings"
book "$w/own"
jq -c '(.bindings[]? | select(.entry == "web-states-5-zero-fallback-ts")).shown_by = [{path: "x"}]' "$w/own/$states" >"$w/rules"
cp "$w/rules" "$w/own/$states"
red "a binding with a mark of its own" "$w/own" "web.states.5 web-states-5-zero-fallback-ts: has a shown_by of its own"

[ "$failed" != 0 ] || echo "load-marks-plants: green: nine marks written; a missing binding and a marked one are red"
exit "$failed"
