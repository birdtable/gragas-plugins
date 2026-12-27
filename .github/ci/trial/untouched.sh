# shellcheck shell=bash
# Sourced by person.sh after every line init printed is in the project: the untouched project, held to one end. A CI
# step check prints is added as printed, once, and check is asked again; any other line check alone prints is not
# added, and is red. Then check leaves none of the served tools unchecked, says of nothing of theirs that it is not
# judged, misses no line, lists nothing that gragas's own files cause but one row known by name, has judged for each a
# rule that tool alone checks, and ends on done with 0. Last, a person's own commit and push go
# through the printed hooks.

# The Taskfile is written from what check and the rulebook say, and from nothing else.
taskfile "$go_at"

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
# Staged, not committed: check judges the files git tracks, and the commit is the last step.
git -C "$folder" add -A || fail "the workflow could not be staged"

. .github/ci/trial/proof.sh
served_json=$(printf '%s\n' "${served[@]}" | jq -R . | jq -sc .)
# read_check <name>: check --json into $work/<name>.json, and how it ended into $ended.
read_check() {
  rm -f "$folder/.gragas/holds.json"
  ended=0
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

if [ "$go_at" = . ] && [ -f "$work/first.json" ]; then
  # shellcheck source=goroot.sh
  . .github/ci/trial/goroot.sh
fi

if read_check base; then
  # No row says that CI was not looked at but for the two tools no plugin of this release serves, and, where no Go
  # module lies at the root, below it or not at all, one row that says so of golangci-lint.
  ci_rows=$(jq -c '.not_checked[] | select((.msg | startswith("whether CI runs ")) and
    (.msg | (startswith("whether CI runs changie,") or startswith("whether CI runs goreleaser,")) | not))' "$work/base.json")
  case $go_at in
  .) ;;
  *)
    below='was not checked: no go.mod lies in this folder or above it, and gragas takes golangci-lint, a source checker installed with go install, to need one'
    known=$(jq -c --arg below "$below" 'select((.msg | startswith("whether CI runs golangci-lint, which holds ")) and
      (.msg | contains($below)))' <<<"$ci_rows")
    [ "$(grep -c . <<<"$known")" = 1 ] || fail "not one row says that CI was not looked at for golangci-lint, the Go module at: $go_at"
    ci_rows=$(jq -c --arg below "$below" 'select(.msg | contains($below) | not)' <<<"$ci_rows")
    # Its must rules stay counted: the number is above what the two tools without a plugin explain alone.
    jq -e '([.not_checked[].msg | select(startswith("whether CI runs changie,") or startswith("whether CI runs goreleaser,")) |
      scan("[a-z]+[.][a-z-]+[.][0-9]+")] | unique | length) as $others | (.must_rules_not_known_in_ci // 0) > $others' \
      "$work/base.json" >/dev/null ||
      fail "golangci-lint's must rules are not counted among those not known to run in CI: $(jq -c .must_rules_not_known_in_ci "$work/base.json")"
    ;;
  esac
  [ -z "$ci_rows" ] || { printf '%s\n' "$ci_rows"; fail "check did not look whether CI runs a tool"; }
  rows_left=$(jq -c --argjson served "$served_json" '.not_checked[] | select((.tool // "") as $tool | .msg as $msg |
    $served | any(. as $t | $tool == $t or ($msg | startswith($t + ":") or startswith("the own lines of " + $t + " were not held"))))' \
    "$work/base.json")
  [ -z "$rows_left" ] || { printf '%s\n' "$rows_left"; fail "check left a tool not checked"; }
  unjudged=$(jq -c --argjson served "$served_json" '.findings[] | select((.msg | contains("is not judged")) and
    (.entity as $entity | .msg as $msg | $served | any(. as $t |
    ($entity | startswith($t + " ")) or ($msg | contains("the plugin of " + $t + " ")))))' "$work/base.json")
  [ -z "$unjudged" ] || { printf '%s\n' "$unjudged"; fail "check did not judge something of a tool"; }
  missing=$(jq -c '.findings[] | select(.kind == "wiring-missing")' "$work/base.json")
  [ -z "$missing" ] || { printf '%s\n' "$missing"; fail "check misses a line"; }
  # The untouched project has no finding that fails the check and none that was not judged, but for the two rows known by
  # name below, which do not fail it, and check ends on done, with 0.
  known_rows=('(eslint no-cond-assign)' '(eslint import-x/consistent-type-specifier-style)')
  others=$(jq -c '.findings[] | select(.fails or (.kind == "not-judged" and
    (.msg | (contains("(eslint no-cond-assign)") or contains("(eslint import-x/consistent-type-specifier-style)")) | not)))' \
    "$work/base.json")
  [ -z "$others" ] || { printf '%s\n' "$others"; fail "the untouched project has a failing or a not-judged row"; }
  word=$(jq -r '.word' "$work/base.json")
  { [ "$word" = "done" ] && [ "$ended" = 0 ]; } || fail "check of the untouched project ends on '$word' with $ended, not on done with 0"
  # What check only lists is printed by tool and reason. Of the five tools, whose configs are all gragas's own here, two
  # rows are known by name, one each: ESLint's no-cond-assign and import-x/consistent-type-specifier-style.
  echo "---------------- the listed rows of the untouched project, by tool and reason"
  jq -r '[.findings[] | select(.fails | not) |
      ((.msg | capture("^[^(]*\\((?<tool>[a-z0-9-]+) [^)]*\\): (?<reason>.*)$")) //
       {tool: (.entity | split(" ")[0]), reason: (.msg | sub(" for [a-z0-9.-]+ in .*$"; ""))}) |
      "\(.tool): \(.reason)"] | group_by(.) | .[] | "\(length) \(.[0])"' "$work/base.json"
  listed=$(jq -c --argjson served "$served_json" '.findings[] | select(.fails | not) | select(.entity as $entity | .msg as $msg |
    $served | any(. as $t | ($entity | startswith($t + " ")) or ($msg | contains("(" + $t + " ") or contains(" " + $t + " "))))' \
    "$work/base.json")
  unknown=$listed
  for row in "${known_rows[@]}"; do
    known=$(grep -c -F "$row" <<<"$listed") || true
    [ "$known" -le 1 ] || fail "$known rows name $row, where one is known"
    unknown=$(grep -v -F "$row" <<<"$unknown") || true
  done
  [ -z "$unknown" ] || { printf '%s\n' "$unknown"; fail "check lists a row that gragas's own files cause"; }
  for tool in "${served[@]}"; do
    tool_judged "$folder/.gragas/holds.json" "$tool" "$folder/.gragas/pin.json" || fail "check judged no rule of $tool"
  done
fi

# The first commit a person makes, through the hooks as printed: refused is red.
rm -f "$folder/.gragas/holds.json"
echo "---------------- the first commit, through the printed hooks"
in_env "$folder" "$home" env GIT_AUTHOR_NAME=trial GIT_AUTHOR_EMAIL=trial@example.invalid GIT_COMMITTER_NAME=trial \
  GIT_COMMITTER_EMAIL=trial@example.invalid git commit --allow-empty -m "the first commit" ||
  fail "the first commit is refused by the printed hooks"
echo "---------------- the first push, through the printed hooks"
git init -q --bare "$work/remote.git"
rm -f "$folder/.gragas/holds.json"
in_env "$folder" "$home" git push "$work/remote.git" HEAD:refs/heads/main || fail "the first push is refused by the printed hooks"
if [ "$go_at" = . ]; then
  grep -qx 'pre-push' "$work/task.calls" 2>/dev/null || fail "the push did not run the hook's call of task pre-push"
fi
