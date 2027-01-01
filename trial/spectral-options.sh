#!/usr/bin/env bash
# A trial, never merged: real Spectral reads the rulesets the build writes from an entry's options.
set -euo pipefail

here=$(pwd)
work=$(mktemp -d)
(cd plugins/spectral && TRIAL_OUT="$work" GOWORK=off go test -count=1 -v -run '^TestTrialWritesTheRulesets$' .)

doc() { # doc <file> <property>
  cat >"$work/$1" <<EOF
openapi: 3.0.3
info:
  title: trial
  version: "1"
paths: {}
components:
  schemas:
    User:
      type: object
      properties:
        $2:
          type: string
EOF
}
doc camel-doc.yaml userName
doc snake-doc.yaml user_name

cd "$work"
npm install --silent --no-audit --no-fund @stoplight/spectral-cli@6.17.1
bad=0
ask() { # ask <ruleset> <doc> <green|red>
  code=0
  said=$(./node_modules/.bin/spectral lint "$2" --ruleset "$1" 2>&1) || code=$?
  got=red
  [ "$code" -eq 0 ] && got=green
  # A red is the rule's own finding, nothing else.
  if [ "$got" = red ] && ! { [ "$code" -eq 1 ] && grep -q 'path-casing' <<<"$said"; }; then got="broken($code)"; fi
  echo "TRIAL $1 $2: $got, wanted $3"
  echo "$said"
  [ "$got" = "$3" ] || bad=1
}
for r in camel snake own-snake; do cat "$r.yaml"; done
ask camel.yaml camel-doc.yaml green
ask camel.yaml snake-doc.yaml red
ask snake.yaml snake-doc.yaml green
ask snake.yaml camel-doc.yaml red
ask own-snake.yaml snake-doc.yaml green
ask own-snake.yaml camel-doc.yaml red
cd "$here"
exit "$bad"
