#!/bin/sh
# sh gate/load-marks.sh <book folder>: writes nine bindings' shown_by into the small book gate/load.sh makes, before
# gragas reads it. The pinned gragas asks a waiting must rule's binding what shows its place, and the rule book at
# book_sha does not say yet. A binding is named by its rule and entry: one that is not there, is there twice or has a
# shown_by of its own ends the job red with that name, and nothing is written.
# The mark goes where gragas writes it, or validate calls the line edited by hand: before options, remedy, tightens,
# checker or owner, whichever comes first, and last where there is none.
# This script and gate/load-marks-plants.sh go when book_sha in gate/load.sh holds these marks.
set -eu
[ $# -eq 1 ] || { echo "load-marks: usage: sh gate/load-marks.sh <book folder>" >&2; exit 2; }
cd "$1"
w=$(mktemp -d)
trap 'rm -rf "$w"' EXIT
cat >"$w/marks.json" <<'MARKS'
[
  {"file": "rulebook/framework/react/rules/components.jsonl", "rule": "react.components.1", "entry": "react-components-1-query-in-view",
   "shown_by": [{"dependency":"@tanstack/react-query"},{"dependency":"swr"}]},
  {"file": "rulebook/framework/react/rules/routing.jsonl", "rule": "react.routing.5", "entry": "react-routing-5-loader-fetch",
   "shown_by": [{"dependency":"@tanstack/react-router"},{"dependency":"@tanstack/react-start"},{"path":"**/routes/**/*.tsx"},{"path":"**/__root.tsx"}]},
  {"file": "rulebook/framework/react/rules/routing.jsonl", "rule": "react.routing.11", "entry": "react-routing-11-markup-in-route",
   "shown_by": [{"dependency":"@tanstack/react-router"},{"dependency":"@tanstack/react-start"},{"path":"**/routes/**/*.tsx"},{"path":"**/__root.tsx"}]},
  {"file": "rulebook/program/service/rules/consumers.jsonl", "rule": "service.consumers.8", "entry": "service-consumers-8-strict-schema",
   "shown_by": [{"path":"**/consumers/**"},{"path":"**/consumer/**"},{"path":"**/subscribers/**"},{"path":"**/subscriber/**"}]},
  {"file": "rulebook/program/service/rules/consumers.jsonl", "rule": "service.consumers.8", "entry": "service-consumers-8-disallow-unknown",
   "shown_by": [{"path":"**/consumers/**"},{"path":"**/consumer/**"},{"path":"**/subscribers/**"},{"path":"**/subscriber/**"}]},
  {"file": "rulebook/program/web/rules/content.jsonl", "rule": "web.content.11", "entry": "web-content-11-config-import",
   "shown_by": [{"path":"**/*.tsx"}]},
  {"file": "rulebook/program/web/rules/states.jsonl", "rule": "web.states.5", "entry": "web-states-5-zero-fallback",
   "shown_by": [{"path":"**/*.tsx"}]},
  {"file": "rulebook/program/web/rules/states.jsonl", "rule": "web.states.5", "entry": "web-states-5-zero-fallback-ts",
   "shown_by": [{"path":"**/*.tsx"},{"path":"**/views/**/*.ts"}]},
  {"file": "rulebook/program/web/rules/structure.jsonl", "rule": "web.structure.5", "entry": "web-structure-5-browser-global",
   "shown_by": [{"path":"**/core/**/*.ts"},{"path":"**/domain/**/*.ts"}]}
]
MARKS
files=$(jq -r '[.[].file] | unique[]' "$w/marks.json")

# Every name is held before any file is written.
: >"$w/wrong"
for file in $files; do
  rules=/dev/null
  [ ! -f "$file" ] || rules=$file
  jq -s -r --arg file "$file" --slurpfile marks "$w/marks.json" '
    . as $rules | $marks[0][] | select(.file == $file) | . as $m
    | [$rules[] | select(.id == $m.rule) | .bindings[]? | select(.entry == $m.entry)]
    | if length != 1 then "\($m.rule) \($m.entry): \(length) bindings of this name in \($file), not one"
      elif (.[0] | has("shown_by")) then "\($m.rule) \($m.entry): has a shown_by of its own"
      else empty end' "$rules" >>"$w/wrong"
done
if [ -s "$w/wrong" ]; then
  sed 's/^/::error::load-marks: /' "$w/wrong" >&2
  exit 1
fi

for file in $files; do
  jq -c --arg file "$file" --slurpfile marks "$w/marks.json" '
    .id as $rule | [$marks[0][] | select(.file == $file and .rule == $rule)] as $here
    | if $here == [] then . else
        .bindings |= map(.entry as $entry | ([$here[] | select(.entry == $entry)][0]) as $m
          | if $m then
              (to_entries | map(.key | IN("options", "remedy", "tightens", "checker", "owner")) | index(true)) as $at
              | to_entries | .[:$at] + [{key: "shown_by", value: $m.shown_by}] + (if $at then .[$at:] else [] end)
              | from_entries
            else . end)
      end' "$file" >"$w/rules"
  cp "$w/rules" "$file"
done
echo "load-marks: $(jq 'length' "$w/marks.json") bindings have their shown_by"
