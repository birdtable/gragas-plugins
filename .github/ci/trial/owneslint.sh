# shellcheck shell=bash
# Sourced by person.sh when its third argument is owneslint: a project that had an eslint.config.js of its own before
# init, with every line init printed in place. ESLint reads .js before .mjs. Either the rulebook's rule is in force,
# or check does not pass, and by a failing finding that is there because of that file. Red too where check leaves
# only a row because it could not read ESLint's config.
key=@eslint-community/eslint-comments/no-unlimited-disable
echo "---------------- the ESLint config files of the project"
git -C "$folder" ls-files 'eslint.config.*'
echo "---------------- eslint --print-config src/answer.ts, $key"
held=$(in_env "$folder" "$home" node_modules/.bin/eslint --print-config src/answer.ts |
  jq -c --arg k "$key" '.rules[$k]') || held=""
echo "${held:-not read}"

# read_own <name>: check as a person reads it, then check --json into $work/<name>.json. Sets ended.
read_own() {
  ended=0
  rm -f "$folder/.gragas/holds.json"
  echo "---------------- check, $1"
  gg "$folder" check || ended=$?
  echo "check ended $ended"
  rm -f "$folder/.gragas/holds.json"
  gg "$folder" check --json >"$work/$1.json" 2>"$work/$1.err" || true
  jq -e '(.findings | type) == "array"' "$work/$1.json" >/dev/null ||
    { cat "$work/$1.err"; fail "check, $1, gave no JSON to judge"; return 1; }
  jq -c '{word}' "$work/$1.json"
  jq -c '.findings[] | select(.fails)' "$work/$1.json"
}

if read_own with-own; then
  passed=$ended
  # A config that was not read leaves a row and no finding: red, whatever ESLint holds. The row that says that the
  # placed rules may not be in force, since ESLint may go by the other file, is the true word here and no such row.
  unread=$(jq -c '(.not_checked[]? | select(.tool == "eslint" or (.msg | test("eslint[.]config[.]js|^eslint:"))) |
      select(.msg | startswith("eslint: the rules placed for it may not be in force: eslint.config.js is a config") | not)),
    (.findings[] | select(.kind == "not-judged" and (.msg | test("eslint[.]config[.]js"))))' "$work/with-own.json")
  [ -z "$unread" ] || { printf '%s\n' "$unread"; fail "check did not read something of ESLint's, and left a row"; }
  if jq -e '.[0] == 2' <<<"${held:-null}" >/dev/null; then
    echo "in force: ESLint holds $key as an error"
  else
    echo "NOT in force: ESLint does not hold $key as an error"
    [ "$passed" != 0 ] || fail "the rulebook's ESLint rule is not in force, and check passes"
    # The control: the same project without its own file. What check says only with it there is said because of it.
    git -C "$folder" rm -q eslint.config.js
    if read_own without-own; then
      because=$(jq -c --slurpfile b "$work/without-own.json" '[.findings[] | select(.fails)] - $b[0].findings | .[]' \
        "$work/with-own.json")
      echo "---------------- failing findings that are there because of eslint.config.js"
      printf '%s\n' "$because"
      [ -n "$because" ] || fail "the rulebook's ESLint rule is not in force, and check has no failing finding for it"
    fi
  fi
fi

# For the reader: a failing finding nobody can explain is a fault, whatever else holds.
for name in with-own without-own; do
  [ -f "$work/$name.json" ] || continue
  echo "================ $name: closing word and every failing finding"
  jq -r '"word: \(.word)", (.findings[] | select(.fails) | "\(.kind) \(.rule // "") \(.entity): \(.msg)")' "$work/$name.json" || true
done

[ "$red" = 0 ] || { echo "::error::red: the errors above name each thing that failed"; exit 1; }
echo "proved: a project with its own eslint.config.js has the rule in force, or check fails because of that file"
