# shellcheck shell=bash
# Sourced by person.sh when its third argument is five, after every line init printed is in the project. It asks two
# things of all five tools at once:
#   1. check leaves none of them unchecked, says of nothing of theirs that it is not judged, and misses no line;
#   2. each tool's own file loosening one rule is named by check. ESLint twice: for all files, and for src/** alone.
# A line check alone prints is not added by this job: its finding, wiring-missing, is red and prints the line.

# CI's lines go in a workflow, which init names no file for.
mkdir -p "$folder/.github/workflows"
{
  printf 'name: check\non: [push]\njobs:\n  check:\n    runs-on: ubuntu-latest\n    steps:\n      - run: gragas check\n'
  awk -F'\t' '$1 == "ci" { print "      - run: " $3 }' "$rows.once"
} >"$folder/.github/workflows/check.yml"
committed "$folder" "CI" || fail "the workflow could not be committed"

served_json=$(printf '%s\n' "${served[@]}" | jq -R . | jq -sc .)
# read_check <name>: check --json into $work/<name>.json.
read_check() {
  gg "$folder" check --json >"$work/$1.json" 2>"$work/$1.err" || true
  jq -e '(.not_checked | type) == "array" and (.findings | type) == "array"' "$work/$1.json" >/dev/null ||
    { cat "$work/$1.err"; fail "the check $1 gave no JSON to judge"; return 1; }
}

gg "$folder" check || echo "check ended $?"
if read_check base; then
  rows_left=$(jq -c --argjson served "$served_json" '.not_checked[] | select((.tool // "") as $tool | .msg as $msg |
    $served | any(. as $t | $tool == $t or ($msg | startswith("the own lines of " + $t + " were not held") or
    startswith("whether CI runs " + $t + ","))))' "$work/base.json")
  [ -z "$rows_left" ] || { printf '%s\n' "$rows_left"; fail "check left a tool not checked"; }
  unjudged=$(jq -c --argjson served "$served_json" '.findings[] | select((.msg | contains("is not judged")) and
    (.entity as $entity | .msg as $msg | $served | any(. as $t |
    ($entity | startswith($t + " ")) or ($msg | contains("the plugin of " + $t + " ")))))' "$work/base.json")
  [ -z "$unjudged" ] || { printf '%s\n' "$unjudged"; fail "check did not judge something of a tool"; }
  missing=$(jq -c '.findings[] | select(.kind == "wiring-missing")' "$work/base.json")
  [ -z "$missing" ] || { printf '%s\n' "$missing"; fail "check misses a line"; }
fi

# named <case> <tool>: after a loosening, check has a finding it did not have, of that tool, that is a judgment.
# The project is then put back.
named_by_check() {
  local case=$1 tool=$2 new
  echo "---------------- $case: what the project changed"
  git -C "$folder" status --short
  git -C "$folder" diff
  if read_check "$case" && [ -f "$work/base.json" ]; then
    new=$(jq -c --slurpfile base "$work/base.json" '.findings - $base[0].findings | .[]' "$work/$case.json")
    echo "---------------- $case: findings the loosening brought"
    printf '%s\n' "$new"
    jq -se --arg t "$tool" 'any(.[]; (.msg | contains("is not judged") | not) and
      ((.entity | startswith($t + " ")) or (.msg | contains(" " + $t + " "))))' <<<"$new" >/dev/null ||
      fail "$case: check does not name the loosened rule of $tool"
  fi
  git -C "$folder" checkout -q -- .
  git -C "$folder" clean -qfd -e node_modules
}

# golangci-lint: unused is off in the project's own config.
own=$folder/.golangci.yml
if [ -e "$own" ]; then
  fail "golangci-lint: the project has a .golangci.yml already, which this case does not edit"
else
  printf 'version: "2"\nlinters:\n  disable:\n    - unused\n' >"$own"
  named_by_check golangci-lint golangci-lint
fi

# ESLint: one rule off, for all files and then for src/** alone.
config=$(git -C "$folder" ls-files 'eslint.config.*' | head -n 1)
off='rules: { "@eslint-community/eslint-comments/no-unlimited-disable": "off" }'
for case in "eslint-all:{ $off }," "eslint-src:{ files: [\"src/**\"], $off },"; do
  if [ -z "$config" ]; then
    fail "${case%%:*}: the project has no ESLint config to loosen"
    continue
  fi
  # The entry goes last in the exported list, so it wins.
  awk -v entry="  ${case#*:}" '$0 == "];" { print entry } { print }' "$folder/$config" >"$work/eslint.new"
  cp "$work/eslint.new" "$folder/$config"
  named_by_check "${case%%:*}" eslint
done

# tsc: noUnusedLocals is off in the project's tsconfig.json.
if [ -f "$folder/tsconfig.json" ] && jq '.compilerOptions.noUnusedLocals = false' "$folder/tsconfig.json" >"$work/ts.new"; then
  cp "$work/ts.new" "$folder/tsconfig.json"
  named_by_check tsc tsc
else
  fail "tsc: the project has no tsconfig.json that reads as JSON"
fi

# ast-grep: the project's own rule of the same id and match, off.
rule=code-comments-2-todo-ts
awk -v id="id: $rule" '
  /^---/ { if (hit) exit; doc = ""; next }
  { sub(/^severity: .*/, "severity: off"); doc = doc $0 "\n"; if ($0 == id) hit = 1 }
  END { if (hit) printf "%s", doc }
' "$folder/.gragas/presets/ast-grep/rules.yml" >"$work/loose.yml" || true
if [ -s "$work/loose.yml" ]; then
  cp "$work/loose.yml" "$folder/rules/loose.yml"
  named_by_check ast-grep ast-grep
else
  fail "ast-grep: the built rules hold no $rule"
fi

# markdownlint-cli2: MD040 is off in the project's own config.
own=$folder/.markdownlint-cli2.jsonc
[ -f "$own" ] || echo '{}' >"$own"
if jq '.config.MD040 = false' "$own" >"$work/md.new"; then
  cp "$work/md.new" "$own"
  named_by_check markdownlint-cli2 markdownlint-cli2
else
  fail "markdownlint-cli2: its config does not read as JSON"
fi

[ "$red" = 0 ] || { echo "::error::red: the errors above name each thing that failed"; exit 1; }
echo "all five: nothing left unchecked, and each loosened rule is named"
