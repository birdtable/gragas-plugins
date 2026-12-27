# shellcheck shell=bash
# Sourced by person.sh when its third argument is five, after every line init printed is in the project. It asks two
# things of all five tools at once:
#   1. check leaves none of them unchecked, says of nothing of theirs that it is not judged, misses no line, and has
#      judged, for each, a rule that tool alone checks;
#   2. each tool's own file loosening one rule is named by check, by the tool's key or the rulebook's rule. ESLint
#      twice: for all files, and for src/** alone, whose finding has to show src/ too.
# A line check alone prints is not added by this job: its finding, wiring-missing, is red and prints the line.

# CI's lines go in a workflow, which init names no file for.
mkdir -p "$folder/.github/workflows"
{
  printf 'name: check\non: [push]\njobs:\n  check:\n    runs-on: ubuntu-latest\n    steps:\n      - run: gragas check\n'
  awk -F'\t' '$1 == "ci" { print "      - run: " $3 }' "$rows.once"
} >"$folder/.github/workflows/check.yml"
# The printed hooks call gragas by name, as it is on the PATH of a person who ran gragas init.
mkdir -p "$work/bin"
ln -sf "$gragas" "$work/bin/gragas"
# A holds file that git tracks is not written by check, so none is committed.
rm -f "$folder/.gragas/holds.json"
committed "$folder" "CI" || fail "the workflow could not be committed"

# Printed only: whether the hook's line, eslint over the whole project, lints the file gragas placed, and which config
# files ESLint loads when it is handed that file.
placed=.gragas/presets/eslint/eslint.config.mjs
linted=$(in_env "$folder" "$home" node_modules/.bin/eslint . --format json 2>/dev/null |
  jq --arg f "/$placed" 'any(.[]; .filePath | endswith($f))') || true
loads=$(in_env "$folder" "$home" env DEBUG='eslint:*' node_modules/.bin/eslint "$placed" 2>&1 |
  grep -E -i 'config file' | grep -F eslint.config | sed 's/.*eslint:[a-z-]* //; s/ +[0-9]*ms$//' | sort -u | tr '\n' ';') || true
echo "eslint and $placed: linted by eslint .: ${linted:-not read}; handed it, loads: ${loads:-none said}"

. .github/ci/trial/proof.sh
served_json=$(printf '%s\n' "${served[@]}" | jq -R . | jq -sc .)
# read_check <name>: check --json into $work/<name>.json.
read_check() {
  rm -f "$folder/.gragas/holds.json"
  local ended=0
  gg "$folder" check --json >"$work/$1.json" 2>"$work/$1.err" || ended=$?
  echo "check --json for $1 ended $ended"
  echo "---------------- $1: check's word, own settings, exempt and given"
  jq -c '{word, own, exempt, given}' "$work/$1.json" || true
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
  for tool in "${served[@]}"; do
    tool_judged "$folder/.gragas/holds.json" "$tool" "$folder/.gragas/pin.json" || fail "check judged no rule of $tool"
  done
fi

# named <case> <tool> <key> [text the same finding has to show] [unjudged]: with "unjudged" the finding expected is
# instead the one that says the plugin can't tell whether the rule is weaker. After a loosening, check has a finding it did not have, of that tool, that is a judgment
# and holds the loosened key or the id of a rule the book binds to it. Every new finding is printed. The project is
# then put back.
named_by_check() {
  local case=$1 tool=$2 key=$3 also=${4:-} want=${5:-} new names
  names=$(find "$work/book" -path '*/rules/*.jsonl' -exec cat {} + | jq -r --arg t "$tool" --arg k "$key" \
    'select(any(.bindings[]?; .tool == $t and .entry == $k)) | .id' | jq -R . | jq -sc --arg k "$key" '. + [$k]')
  echo "---------------- $case: a finding has to hold one of $names"
  echo "---------------- $case: what the project changed"
  git -C "$folder" status --short
  git -C "$folder" diff
  if read_check "$case" && [ -f "$work/base.json" ]; then
    new=$(jq -c --slurpfile base "$work/base.json" '.findings - $base[0].findings | .[]' "$work/$case.json")
    echo "---------------- $case: findings the loosening brought"
    printf '%s\n' "$new"
    # What that check says of itself, printed only: nothing here judges.
    echo "---------------- $case: what that check did not check"
    jq -c '.not_checked[]' "$work/$case.json" || true
    echo "---------------- $case: what it holds"
    jq -c '{held: .holds.held, open: [.holds.open[]?.rule]}' "$folder/.gragas/holds.json" || true
    echo "---------------- $case: every finding of it that names one of $names"
    jq -c --argjson names "$names" '.findings[] | select("\(.rule // "") \(.entity) \(.msg)" as $said |
      $names | any(. as $n | $said | contains($n)))' "$work/$case.json" || true
    local doc
    for doc in base "$case"; do
      echo "---------------- $case: every string of the $doc document that holds one of $names, with its path"
      jq -r --argjson names "$names" 'paths(strings) as $p | getpath($p) as $said |
        select($names | any(. as $n | $said | contains($n))) | "\($p | map(tostring) | join(".")): \($said)"' \
        "$work/$doc.json" || true
    done
    jq -se --arg t "$tool" --argjson names "$names" --arg also "$also" --arg want "$want" 'any(.[];
      (if $want == "unjudged" then (.msg | contains("is not judged: the plugin can")) else (.msg | contains("is not judged") | not) end) and
      ((.entity | startswith($t + " ")) or (.msg | contains(" " + $t + " ")) or (.msg | contains("(" + $t + " "))) and
      ("\(.rule // "") \(.entity) \(.msg)" as $said | ($said | contains($also)) and ($names | any(. as $n | $said | contains($n)))))' <<<"$new" >/dev/null ||
      fail "$case: check does not name the loosened rule of $tool"
  fi
  git -C "$folder" checkout -q -- .
  git -C "$folder" clean -qfd -e node_modules
}

# golangci-lint: unused is off in the project's own settings, the file a release since 7.0.0 builds into its own.
own=$folder/.gragas/presets/golangci-lint/project.yml
if [ -e "$own" ]; then
  fail "golangci-lint: the project has a project.yml already, which this case does not edit"
else
  mkdir -p "$(dirname "$own")"
  printf 'linters:\n  disable: [unused]\n' >"$own"
  # First with the placed file not built again: check has to say something of golangci-lint it did not.
  if read_check golangci-unplaced && [ -f "$work/base.json" ]; then
    stale=$(jq -c --slurpfile base "$work/base.json" '.findings - $base[0].findings | .[]' "$work/golangci-unplaced.json")
    echo "---------------- project.yml written, the placed file not built again: new findings"
    printf '%s\n' "$stale"
    grep -q 'golangci-lint' <<<"$stale" || fail "golangci-unplaced: check says nothing of a placed file out of date"
  fi
  gg "$folder" preset --apply || fail "golangci-lint: preset --apply failed"
  named_by_check golangci-lint golangci-lint unused
  # By name, since an ignored file outlives the clean.
  rm -f "$own"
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
  also=""
  [ "${case%%:*}" != eslint-src ] || also=src/
  named_by_check "${case%%:*}" eslint "@eslint-community/eslint-comments/no-unlimited-disable" "$also"
done

# ESLint: the same rule off for the test files alone, in a project that has one. An entry for some files can't be
# followed, so what is expected is that check says it is not judged and names the rule.
# Expected red until the ESLint plugin of this run says so.
if [ -z "$config" ] || [ -z "$(git -C "$folder" ls-files '*.test.ts')" ]; then
  fail "eslint-tests: the project has no ESLint config to loosen, or no test file"
else
  awk -v entry="  { files: [\"**/*.test.ts\"], $off }," '$0 == "];" { print entry } { print }' "$folder/$config" >"$work/eslint.new"
  cp "$work/eslint.new" "$folder/$config"
  named_by_check eslint-tests eslint "@eslint-community/eslint-comments/no-unlimited-disable" "" unjudged
fi

# tsc: noUnusedLocals is off in the project's tsconfig.json.
if [ -n "$left_out" ]; then
  echo "tsc: LEFT OUT of this run"
elif [ -f "$folder/tsconfig.json" ] && jq '.compilerOptions.noUnusedLocals = false' "$folder/tsconfig.json" >"$work/ts.new"; then
  cp "$work/ts.new" "$folder/tsconfig.json"
  named_by_check tsc tsc noUnusedLocals
else
  fail "tsc: the project has no tsconfig.json that reads as JSON"
fi

# ast-grep: the project's own rule of the same id and match, off.
rule=code-comments-2-todo-ts
# The built file's documents are JSON, between "---" lines and under a comment.
sed -e '/^---$/d' -e '/^#/d' "$folder/.gragas/presets/ast-grep/rules.yml" |
  jq --arg id "$rule" 'select(.id == $id) | .severity = "off"' >"$work/loose.yml" || true
if [ -s "$work/loose.yml" ]; then
  cp "$work/loose.yml" "$folder/rules/loose.yml"
  named_by_check ast-grep ast-grep "$rule"
else
  fail "ast-grep: the built rules hold no $rule"
  echo "---------------- the built file: its start, and every id it holds"
  head -c 1500 "$folder/.gragas/presets/ast-grep/rules.yml" || true
  echo
  grep -oE '"?id"?: *"?[A-Za-z0-9_-]+' "$folder/.gragas/presets/ast-grep/rules.yml" | tr '\n' ' ' || true
  echo
fi

# markdownlint-cli2: MD040 is off in the project's own config.
own=$folder/.markdownlint.jsonc
if [ -f "$own" ] && jq '.MD040 = false' "$own" >"$work/md.new"; then
  cp "$work/md.new" "$own"
  named_by_check markdownlint-cli2 markdownlint-cli2 MD040
else
  fail "markdownlint-cli2: its config does not read as JSON"
fi

[ "$red" = 0 ] || { echo "::error::red: the errors above name each thing that failed"; exit 1; }
echo "proved: ${served[*]}: each judged a rule it alone checks, nothing was left unchecked, and each loosened rule" \
  "is named"
