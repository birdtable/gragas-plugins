#!/bin/sh
# How a bundle is judged, by what its manifest says it is:
#
#   sh gate/plugin-road.sh <bundle folder> <plugin name>
#
# Prints "harness" for a plugin gate/harness-plugins names whose manifest.json has the root "kind" "harness",
# and "tool" for any other: that one goes to `gragas plugin test`, which is red for a manifest it cannot read,
# so an unknown kind, a wrong type or no JSON is never let past. A manifest that says harness and is not named,
# and a named one that does not say it, are each refused (exit 1): no tool plugin leaves its tests by one word.
set -eu
[ $# -eq 2 ] || { echo "plugin-road: usage: sh gate/plugin-road.sh <bundle folder> <plugin name>" >&2; exit 2; }
# The kind is read as JSON, one document, never searched for in the text. A manifest jq cannot read says nothing.
said="$(jq -s 'length == 1 and (.[0] | type == "object" and .kind == "harness")' "$1/manifest.json" 2>/dev/null)" || said=false
said="$(printf '%s' "$said" | tr -d '\r')"
listed=false
if awk -v n="$2" '$1 == n { found = 1 } END { exit !found }' "$(dirname "$0")/harness-plugins"; then listed=true; fi
case "$said:$listed" in
  true:true) echo harness ;;
  false:false) echo tool ;;
  true:false) echo "plugin-road: $2 says it is a harness plugin, and gate/harness-plugins does not name it" >&2; exit 1 ;;
  *) echo "plugin-road: gate/harness-plugins names $2, and $1/manifest.json does not say \"kind\": \"harness\"" >&2; exit 1 ;;
esac
