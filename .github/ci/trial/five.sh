# shellcheck shell=bash
# Sourced by person.sh when its third argument is five, after every line init printed is in the project. It asks two
# things of all five tools at once:
#   1. check leaves none of them unchecked, says of nothing of theirs that it is not judged, misses no line, and has
#      judged, for each, a rule that tool alone checks;
#   2. each tool's own file loosening one rule is named by check, by the tool's key or the rulebook's rule. ESLint
#      twice: for all files, and for src/** alone, whose finding has to show src/ too.
# A CI step check prints is added as printed, once, and check is asked again. Any other line check alone prints is not
# added by this job: its finding, wiring-missing, is red and prints the line.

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
# Staged, not committed: check judges the files git tracks. A commit would run the printed hook, whose check ends 1
# while the untouched project has a finding that ends it, so the hook is run by itself and printed only.
git -C "$folder" add -A || fail "the workflow could not be staged"
in_env "$folder" "$home" .git/hooks/pre-commit || echo "the printed pre-commit hook ended $?"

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

# init's last line says check names any step still to add. Each CI step check prints is added word for word, and the
# check after that is the one judged.
step='^add the step to your CI: (?<run>[A-Za-z0-9._/ -]+); or, where a script of yours runs [a-z0-9-]+, write a waiver of the rule whose path is that script$'
if read_check first; then
  jq -r '.findings[] | select(.kind == "wiring-missing") | .fix // "" | select(startswith("add the step to your CI"))' \
    "$work/first.json" | awk '!seen[$0]++' >"$work/steps"
  while IFS= read -r said; do
    line=$(jq -rn --arg said "$said" --arg step "$step" '$said | capture($step).run')
    if [ -z "$line" ]; then
      fail "a CI step check printed can't be taken word for word: $said"
      continue
    fi
    echo "added to the workflow, as check printed it: $line"
    printf '      - run: %s\n' "$line" >>"$folder/.github/workflows/check.yml"
  done <"$work/steps"
  # Staged, since each case below puts the project back to what git holds.
  rm -f "$folder/.gragas/holds.json"
  git -C "$folder" add -A || fail "the added CI steps could not be staged"
fi

if read_check base; then
  # One row is expected and named: markdownlint-cli2 has no run line, since the form cannot hold its pattern.
  no_line='(.msg | startswith("whether CI runs markdownlint-cli2, which holds ") and
    endswith(", was not checked: its plugin gives no command that reads the whole tree"))'
  echo "---------------- the one row named: whether CI runs markdownlint-cli2"
  named=$(jq -c ".not_checked[] | select($no_line)" "$work/base.json")
  printf '%s\n' "$named"
  [ "$(printf '%s' "$named" | grep -c .)" = 1 ] || fail "the named row of markdownlint-cli2 is not there exactly once"
  rows_left=$(jq -c --argjson served "$served_json" ".not_checked[] | select($no_line | not)"' | select((.tool // "") as $tool | .msg as $msg |
    $served | any(. as $t | $tool == $t or ($msg | startswith($t + ":") or startswith("the own lines of " + $t + " were not held") or
    startswith("whether CI runs " + $t + ","))))' "$work/base.json")
  [ -z "$rows_left" ] || { printf '%s\n' "$rows_left"; fail "check left a tool not checked"; }
  unjudged=$(jq -c --argjson served "$served_json" '.findings[] | select((.msg | contains("is not judged")) and
    (.entity as $entity | .msg as $msg | $served | any(. as $t |
    ($entity | startswith($t + " ")) or ($msg | contains("the plugin of " + $t + " ")))))' "$work/base.json")
  [ -z "$unjudged" ] || { printf '%s\n' "$unjudged"; fail "check did not judge something of a tool"; }
  missing=$(jq -c '.findings[] | select(.kind == "wiring-missing")' "$work/base.json")
  [ -z "$missing" ] || { printf '%s\n' "$missing"; fail "check misses a line"; }
  # Every finding of the untouched project that fails the check, and every not-judged row, is printed. Red on each but
  # seven named one by one: six ESLint keys not judged, and the Taskfile the project does not have.
  known='["tests.admission.11 (eslint vitest/no-conditional-expect)",
    "tests.admission.2 (eslint vitest/expect-expect)",
    "tests.admission.2 (eslint vitest/no-conditional-expect)",
    "tests.admission.5 (eslint vitest/no-focused-tests)",
    "ts.errors.1 (eslint no-empty)",
    "ts.errors.2 (eslint preserve-caught-error)"]'
  echo "---------------- the failing and the not-judged rows of the untouched project"
  jq -c '.findings[] | select(.fails or .kind == "not-judged")' "$work/base.json"
  others=$(jq -c --argjson known "$known" '.findings[] | select(.fails or .kind == "not-judged") | select(
    (.kind == "not-judged" and .entity == "eslint.config.mjs" and
      (.msg as $msg | $known | any(. as $k | $msg | startswith($k + ": not judged:")))) or
    (.kind == "tier-contract" and .entity == "Taskfile.yml" and
      (.msg | startswith("gates.command.1 (task tiers): there is no Taskfile.yml")))
    | not)' "$work/base.json")
  [ -z "$others" ] || { printf '%s\n' "$others"; fail "the untouched project has a row that is none of the seven named"; }
  # The plugin of this run looks for a rule on trial as an error: 23 rows of ast-grep are expected, listed, and no more.
  short=$(jq '[.findings[] | select(.msg | contains("leaves ast-grep without what release"))] | length' "$work/base.json")
  echo "rows that say ast-grep is left without what the release gives it: $short"
  [ "$short" = 23 ] || fail "$short rows say ast-grep is left without what the release gives it, where 23 are expected"
  # What the untouched project's check only lists is printed: counted by tool and reason, then the rules of the rows
  # that call a severity weaker. Neither is judged.
  echo "---------------- the listed rows of the untouched project, by tool and reason"
  jq -r '[.findings[] | select(.fails | not) |
      ((.msg | capture("^[^(]*\\((?<tool>[a-z0-9-]+) [^)]*\\): (?<reason>.*)$")) //
       {tool: (.entity | split(" ")[0]), reason: (.msg | sub(" for [a-z0-9.-]+ in .*$"; ""))}) |
      "\(.tool): \(.reason)"] | group_by(.) | .[] | "\(length) \(.[0])"' "$work/base.json"
  echo "---------------- the rules of the rows that say severity warning where the rulebook has error"
  jq -r '[.findings[] | select(.msg | test("severity warning( options .*)?, where the rulebook has severity error")) | .rule] |
    unique | .[]' "$work/base.json"
  for tool in "${served[@]}"; do
    tool_judged "$folder/.gragas/holds.json" "$tool" "$folder/.gragas/pin.json" || fail "check judged no rule of $tool"
  done
fi

# Printed once, not judged: what ESLint itself holds, in the untouched project, for the five keys of the rows check
# leaves not judged, on a source file and on a test file.
for file in src/answer.ts src/answer.test.ts; do
  echo "---------------- eslint --print-config $file, the five keys"
  in_env "$folder" "$home" node_modules/.bin/eslint --print-config "$file" |
    jq -c '.rules as $rules | ["vitest/no-conditional-expect", "vitest/expect-expect", "vitest/no-focused-tests",
      "no-empty", "preserve-caught-error"][] | {key: ., held: $rules[.]}' || echo "not read"
done
# Beside it, what the release binds for the same five keys, rule by rule.
echo "---------------- what the release binds for the five keys"
find "$work/book" -path '*/rules/*.jsonl' -exec cat {} + |
  jq -c 'select(.id) | .id as $id | .bindings[]? | select(.tool == "eslint" and (.entry as $key |
    ["vitest/no-conditional-expect", "vitest/expect-expect", "vitest/no-focused-tests", "no-empty",
      "preserve-caught-error"] | index($key))) | {rule: $id, binding: .}' || echo "not read"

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
