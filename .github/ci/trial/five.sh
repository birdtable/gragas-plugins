# shellcheck shell=bash
# Sourced by person.sh when its third argument is five, after every line init printed is in the project. It asks four
# things of all five tools at once:
#   1. what untouched.sh asks;
#   2. the line that loads the rulebook's rules, taken out one tool at a time, is missed by check;
#   3. ESLint itself, with the config gragas placed, reports the bad half of a pair of ts.errors.2 and not the good;
#   4. each tool's own file loosening one rule is named by check, by the tool's key or the rulebook's rule. ESLint
#      twice: for all files, and for src/** alone, whose finding has to show src/ too.
# shellcheck source=untouched.sh
. .github/ci/trial/untouched.sh

# back: the project as it was committed.
back() {
  git -C "$folder" checkout -q -- .
  git -C "$folder" clean -qfd -e node_modules
}

# unloaded <tool> <file> <filter program>...: with the tool's loading line out of its file, check says so.
unloaded() {
  local tool=$1 file=$2 new rows
  shift 2
  if ! "$@" <"$folder/$file" >"$work/unloaded.new" || cmp -s "$work/unloaded.new" "$folder/$file"; then
    fail "$tool: its loading line could not be taken out of $file"
    return 0
  fi
  cp "$work/unloaded.new" "$folder/$file"
  echo "---------------- $tool: its loading line taken out of $file"
  git -C "$folder" diff
  if read_check "unloaded-$tool" && [ -f "$work/base.json" ]; then
    new=$(jq -c --slurpfile base "$work/base.json" '.findings - $base[0].findings | .[]' "$work/unloaded-$tool.json")
    rows=$(jq -c --slurpfile base "$work/base.json" '.not_checked - $base[0].not_checked | .[]' "$work/unloaded-$tool.json")
    printf '%s\n' "$new" "$rows"
    if [ "$tool" = markdownlint-cli2 ]; then
      grep -q -F "$tool" <<<"$new$rows" || fail "$tool: check says nothing of its loading line taken out"
    else
      [ "$ended" != 0 ] || fail "$tool: check ends 0 with its loading line taken out"
      # ESLint's preset out of the file shows as every entry it held missing there: a failing row names the file.
      jq -se --arg t "$tool" --arg f "$file" 'any(.[]; .fails and (if $t == "eslint" then .entity == $f
        else .kind == "wiring-missing" and ((.entity + " " + .msg) | contains($t)) end))' \
        <<<"$new" >/dev/null || fail "$tool: no failing finding says that its loading line is out"
    fi
  fi
  back
}
eslint_file=$(git -C "$folder" ls-files 'eslint.config.*' | head -n 1)
unloaded eslint "${eslint_file:-eslint.config.mjs}" awk '!/\.gragas\/presets\/eslint/ && !/^  \.\.\.[A-Za-z]+,?$/'
unloaded tsc tsconfig.json jq 'del(.extends)'
unloaded ast-grep sgconfig.yml grep -v -F .gragas/presets/ast-grep
unloaded markdownlint-cli2 .markdownlint.jsonc jq 'del(.extends)'
# golangci-lint's line is a CI step. The workflow calls "task landing" too, which gragas does not follow, and the
# Taskfile names golangci-lint: with its own step out, check says that it cannot be told and counts nothing as held.
# With that call out as well, nothing is left that may run it, and a failing finding says so.
grep -v -F 'golangci-lint run' "$folder/.github/workflows/check.yml" >"$work/untold.yml" || true
cp "$work/untold.yml" "$folder/.github/workflows/check.yml"
echo "---------------- golangci-lint: its CI step taken out, the call of task landing left"
if read_check untold; then
  jq -c '.not_checked[] | select(.msg | startswith("whether CI runs golangci-lint, "))' "$work/untold.json" >"$work/untold.rows"
  cat "$work/untold.rows"
  { [ "$(grep -c . "$work/untold.rows")" = 1 ] && grep -q -F 'cannot be told' "$work/untold.rows" &&
    grep -q -F 'it is not counted as held' "$work/untold.rows"; } ||
    fail "golangci-lint: with its CI step out, not one row says that it cannot be told and is not counted as held"
fi
back
unloaded golangci-lint .github/workflows/check.yml grep -v -E 'golangci-lint run|task landing'

# ESLint itself over the rulebook's own pairs of ts.errors.2, with the config as placed. Pair 2 is the one the rule is
# bound with; pair 1 is printed and not judged.
for pair in 1 2; do
  for half in bad good; do
    cp "$work/book/rulebook/pairs/ts.errors.2/$pair/$half.ts" "$folder/src/index.ts"
    told=$(in_env "$folder" "$home" node_modules/.bin/eslint --format json src/index.ts 2>"$work/pair.err" |
      jq '[.[].messages[] | select(.ruleId == "preserve-caught-error" and .severity == 2)] | length') || true
    echo "ts.errors.2, pair $pair, $half: ESLint reports preserve-caught-error ${told:-not read} times"
    [ -n "$told" ] || { cat "$work/pair.err"; fail "ts.errors.2, pair $pair, $half: ESLint's answer could not be read"; continue; }
    [ "$pair" = 2 ] || continue
    if [ "$half" = bad ]; then
      [ "$told" -gt 0 ] || fail "ts.errors.2: ESLint does not report the bad half of pair 2"
    else
      [ "$told" = 0 ] || fail "ts.errors.2: ESLint reports the good half of pair 2"
    fi
  done
done
back

# named <case> <tool> <key> [row]: with "row" the finding expected is instead exactly the not-judged row on
# gates.exemptions.1 in eslint.config.mjs that fails the check, printed. After a loosening, check has a finding it did not have, of that tool, that is a judgment
# and holds the loosened key or the id of a rule the book binds to it. Every new finding is printed. The project is
# then put back.
named_by_check() {
  local case=$1 tool=$2 key=$3 want=${4:-} new names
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
    if [ "$want" = row ]; then
      echo "---------------- $case: the row accepted"
      jq -se --arg said "(eslint $key): not judged:" '[.[] | select(.kind == "not-judged" and .rule == "gates.exemptions.1"
        and .entity == "eslint.config.mjs" and .fails == true and (.msg | contains($said)))] | if length > 0 then .[] else false end' \
        <<<"$new" || fail "$case: check gives no not-judged row for the loosened rule of $tool"
    else
      jq -se --arg t "$tool" --argjson names "$names" 'any(.[];
        (.msg | contains("is not judged") | not) and
        ((.entity | startswith($t + " ")) or (.msg | contains(" " + $t + " ")) or (.msg | contains("(" + $t + " "))) and
        ("\(.rule // "") \(.entity) \(.msg)" as $said | $names | any(. as $n | $said | contains($n))))' <<<"$new" >/dev/null ||
        fail "$case: check does not name the loosened rule of $tool"
    fi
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

# ESLint: one rule off, for all files and then for src/** alone, which check can't follow: it says so in a row.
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
  want=""
  [ "${case%%:*}" != eslint-src ] || want=row
  named_by_check "${case%%:*}" eslint "@eslint-community/eslint-comments/no-unlimited-disable" "$want"
done

# ESLint: the same rule off for the test files alone, in a project that has one. An entry for some files can't be
# followed, so what is expected is that check says it is not judged and names the rule.
if [ -z "$config" ] || [ -z "$(git -C "$folder" ls-files '*.test.ts')" ]; then
  fail "eslint-tests: the project has no ESLint config to loosen, or no test file"
else
  awk -v entry="  { files: [\"**/*.test.ts\"], $off }," '$0 == "];" { print entry } { print }' "$folder/$config" >"$work/eslint.new"
  cp "$work/eslint.new" "$folder/$config"
  named_by_check eslint-tests eslint "@eslint-community/eslint-comments/no-unlimited-disable" row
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
