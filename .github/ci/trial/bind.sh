#!/usr/bin/env bash
# A trial on the branch trial/bind-two-tools, never merged: a new rule with its check and pair goes into a
# throwaway checkout of the public rulebook's source with gragas rule new and gragas bind, and gragas prove judges
# the pair. One tool a job. gragas is built from one commit of its public repository, and the book's plugins and
# tools are those its source pins. One line is edited by hand: the new
# rule gets its source, which gragas rule promote asks for and no gragas command adds.
#
# APPROVES the plugins the book locks, so it refuses any machine but a GitHub-hosted runner, which is thrown away.
# Nothing is pushed from the copy.
#
# usage: bash .github/ci/trial/bind.sh eslint|golangci-lint|ast-grep
if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
  echo "bind: refused: this approves plugins, so it runs on a GitHub-hosted runner alone" >&2
  exit 2
fi
set -euo pipefail

tool=${1:?eslint, golangci-lint or ast-grep}
GRAGAS_HEAD=b738b13872a483ce639eacf3e6e0c7c642b19aad
RULEBOOK_SOURCE=4e5f03b3e23339c64bc21b6f7b1a98880df547ed
work=$(mktemp -d "${RUNNER_TEMP:?}/trial.XXXXXX")
export GIT_AUTHOR_NAME=trial GIT_AUTHOR_EMAIL=trial@example.invalid
export GIT_COMMITTER_NAME=trial GIT_COMMITTER_EMAIL=trial@example.invalid

# stamp <words>: a step's name with the time of day, so that every step's time is in the log.
stamp() { echo "================ $(date -u +%H:%M:%S) $*"; }

sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0

stamp "the book's source"
book=$work/copy
git clone -q https://github.com/birdtable/rulebook.git "$book"
git -C "$book" checkout -q -b trial "$RULEBOOK_SOURCE"
git -C "$book" log -1 --format='%h %s'

stamp "gragas of $GRAGAS_HEAD, by the book's own build script"
build=$work/build
mkdir -p "$build/.github/ci"
cp "$book/.github/ci/pins.sh" "$book/.github/ci/gragas-build.sh" "$build/.github/ci/"
sed -E "s#^gragas: \{commit: [0-9a-f]{40}\}\$#gragas: {commit: $GRAGAS_HEAD}#" "$book/tools.yaml" >"$build/tools.yaml"
(cd "$build" && bash .github/ci/gragas-build.sh "$work/gragas")
gragas=$work/gragas/gragas

stamp "the tool"
home=$work/home
mkdir -p "$home/.config/gragas" "$work/bin"
cd "$book"
# shellcheck source=/dev/null
. .github/ci/pins.sh
pinned_node "$work"
install -m 755 "$(node -p process.execPath)" "$work/bin/node"
export PATH="$work/bin:$PATH"
plugin=plugins/$tool/$(jq -r --arg n "$tool" '.plugins[] | select(.name == $n) | .version' plugins/lock.json)
echo "plugin $plugin"
packages=()
while read -r word; do
  [[ $word =~ [^-]@[0-9]+\.[0-9]+\.[0-9]+$ ]] && packages+=("$word")
done < <(jq -r '.wiring.install // [] | .[]' "$plugin/plugin.json")
version_of() {
  local word
  for word in "${packages[@]}"; do
    [ "${word%@*}" != "$1" ] || { echo "${word##*@}"; return 0; }
  done
  echo "::error::no version of $1" >&2
  return 1
}
# The packages a project of this tool has beside its files.
beside_the_files() {
  printf '%s\n' node_modules package.json package-lock.json >>.git/info/exclude
  npm install --silent --save-exact --legacy-peer-deps --ignore-scripts --no-audit --no-fund "${packages[@]}"
}
# found <package> <version>: ends the job here, by name, where the tool's program does not run or its package is not
# below the copy's node_modules at the pinned version.
found() {
  local below
  below=$(node -p 'require(process.cwd() + "/node_modules/" + process.argv[1] + "/package.json").version' "$1") || below=none
  if [ "$below" != "$2" ] || ! "$program" --version; then
    echo "VERDICT $tool: red, $1 $2 is not found: below node_modules is $below, the program is $program"
    exit 1
  fi
}
case $tool in
eslint)
  npm install --silent --ignore-scripts --no-audit --no-fund --legacy-peer-deps -g --prefix "$work/npm" "${packages[@]}"
  version=$(version_of eslint) program=$work/npm/bin/eslint
  beside_the_files
  found eslint "$version"
  ;;
ast-grep)
  npm install --silent --ignore-scripts --no-audit --no-fund --legacy-peer-deps -g --prefix "$work/npm" "${packages[@]}"
  version=$(version_of @ast-grep/cli) program=$work/bin/ast-grep
  install -m 755 "$(find "$(npm root -g --prefix "$work/npm")/@ast-grep" -path '*cli-linux-x64-gnu/ast-grep' -type f)" "$program"
  beside_the_files
  found @ast-grep/cli "$version"
  ;;
golangci-lint)
  # shellcheck source=/dev/null
  . .github/ci/golangci-lint.sh
  golangci_lint "$work/bin"
  version=$lint_version program=$work/bin/golangci-lint
  goroot=$(GOTOOLCHAIN="go$(pin go)" go env GOROOT)
  export PATH="$goroot/bin:$PATH" GOTOOLCHAIN=local
  ;;
*)
  echo "::error::no such tool: $tool"
  exit 1
  ;;
esac
echo "$tool $version"
# gragas asks git who is writing, and gg runs it with this home.
printf '[user]\n\tname = trial\n\temail = trial@example.invalid\n' >"$home/.gitconfig"
(umask 022 && printf "version: 1\nsandbox: netblock\nprograms:\n  git: %s\ntool-paths:\n  '%s':\n    %s@%s: '%s'\n" \
  "$(command -v git)" "$book" "$tool" "$version" "$program" >"$home/.config/gragas/settings.yaml")

# gg <gragas arguments>: gragas in the copy with an emptied environment. A limit ends gragas itself with SIGQUIT, at
# which Go prints where every goroutine stands.
gg() {
  local run=("$gragas")
  [ -z "${limit:-}" ] || run=(timeout --signal=QUIT --kill-after=30 "$limit" "$gragas")
  env -i HOME="$home" PATH="$PATH" GRAGAS_BASE_REF=base GOTOOLCHAIN="${GOTOOLCHAIN:-auto}" \
    COLUMNS=10000 GOTRACEBACK=all "${run[@]}" "$@" </dev/null
}
# shown <title> <command>...: the whole output, the exit code in $code, and the time it took.
shown() {
  stamp "$1"
  shift
  local began=$SECONDS
  code=0
  "$@" 2>&1 || code=$?
  echo "---------------- ended $code after $((SECONDS - began)) s"
}
committed() {
  git add -A
  git commit -q --allow-empty -m "$1"
}

git branch base
while read -r name locked digest; do
  shown "the approval of $name@$locked, on this runner alone" gg plugin approve "$name@$locked" --digest "$digest" --apply
  [ "$code" = 0 ] || { echo "VERDICT $tool: red, $name@$locked is not approved"; exit 1; }
done < <(jq -r '.plugins[] | "\(.name) \(.version) \(.digest)"' plugins/lock.json)
committed "as approved"

# The pair, outside the copy: bind copies it in.
pairs=$work/pairs
mkdir -p "$pairs/bad/src" "$pairs/good/src"
case $tool in
golangci-lint)
  entry=errcheck concern=go.errors statement="Check the error of every call that returns one." extra=()
  printf 'package src\n\nimport "os"\n\n// Drop removes a file.\nfunc Drop(name string) {\n\tos.Remove(name)\n}\n' >"$pairs/bad.go"
  printf 'package src\n\nimport "os"\n\n// Drop removes a file.\nfunc Drop(name string) error {\n\treturn os.Remove(name)\n}\n' >"$pairs/good.go"
  bad=$pairs/bad.go good=$pairs/good.go
  ;;
eslint)
  entry=no-debugger concern=ts.errors statement="Leave no debugger statement in the source." extra=()
  printf 'export function stop(): void {\n  debugger;\n}\n' >"$pairs/bad.ts"
  printf 'export function stop(): void {\n  return;\n}\n' >"$pairs/good.ts"
  bad=$pairs/bad.ts good=$pairs/good.ts
  ;;
ast-grep)
  entry=trial-no-debugger concern=ts.errors statement="Keep debugger out of the source."
  extra=(--option language=typescript --option 'message=No debugger.' --value '{"kind":"debugger_statement"}')
  printf 'export function stop(): void {\n  debugger;\n}\n' >"$pairs/bad.ts"
  printf 'export function stop(): void {\n  return;\n}\n' >"$pairs/good.ts"
  printf 'export function stop(): void {\n  debugger;\n}\n' >"$pairs/bad/src/stop.ts"
  printf 'export function stop(): void {\n  return;\n}\n' >"$pairs/good/src/stop.ts"
  bad=$pairs/bad.ts good=$pairs/good.ts
  ;;
esac

shown "rule new" gg rule new --concern "$concern" --statement "$statement" --strength must --apply
id=$(git diff -U0 -- '*/rules/*.jsonl' | sed -n 's/^+{/{/p' | jq -r '.id // empty' | tail -n 1)
if [ "$code" != 0 ] || [ -z "$id" ]; then
  echo "VERDICT $tool: red, rule new made no rule"
  exit 1
fi
committed "the rule"

failed=0
if [ "$tool" = ast-grep ]; then
  shown "the one no: a pair of several files for ast-grep" gg bind "$id" "$tool" "$entry" --rung 1 --run-point commit \
    --bad "$pairs/bad" --good "$pairs/good" "${extra[@]}" --apply >"$work/no.out"
  cat "$work/no.out"
  left=$(git status --porcelain --untracked-files=all)
  if [ "$code" = 0 ] || [ -n "$left" ] || ! tr -s '[:space:]' ' ' <"$work/no.out" | grep -qF 'a folder is taken as several'; then
    echo "NOT REFUSED for the folders, or something was written: ended $code"
    echo "$left"
    failed=1
    git checkout -q -- . && git clean -qfd
  else
    echo "refused, and nothing is written"
  fi
fi

words=(bind "$id" "$tool" "$entry" --rung 1 --run-point commit --bad "$bad" --good "$good" "${extra[@]}")
shown "bind, plan" gg "${words[@]}"
# Without --apply bind ends 6, nothing written; either way its entry came from the plugin, behind the block.
if [ "$code" != 0 ] && [ "$code" != 6 ]; then
  echo "VERDICT $tool: red, the plan of bind could not be made, ended $code"
  exit 1
fi
shown "bind --apply" gg "${words[@]}" --apply
bound=$code
stamp "what bind wrote, no file edited by hand"
git status --porcelain --untracked-files=all
grep -h "\"id\":\"$id\"" rulebook/*/*/rules/*.jsonl || true
if [ "$bound" != 0 ]; then
  echo "VERDICT $tool: red, bind ended $bound"
  exit 1
fi
committed "bound"

# gragas's refusal of a rule with no source says: add its source to the rule's line.
file=$(grep -l -F "\"id\":\"$id\"" rulebook/*/*/rules/*.jsonl)
awk -v id="\"id\":\"$id\"" 'index($0, id) { sub(/^\{/, "{\"sources\":[{\"ref\":\"eslint-docs\",\"backs\":\"statement\"}],") } 1' \
  "$file" >"$work/rules.jsonl"
cp "$work/rules.jsonl" "$file"
decision=$(jq -r 'select(.decision_id | startswith("decide-promote-ts-")) | .decision_id' rulebook/decisions.jsonl | head -n 1)
if [ -z "$decision" ]; then
  echo "VERDICT $tool: red, the book holds no decision that moves a ts rule to trial"
  exit 1
fi
shown "promote, on $decision" gg rule promote "$id" --decision "$decision" --apply
if [ "$code" != 0 ]; then
  echo "VERDICT $tool: red, rule promote ended $code"
  exit 1
fi
committed "in trial"

# gragas prove runs every case of a tool when one rule is named. So this copy, thrown away with the job, is cut down
# after the bind and the promote: the other rules lose their bindings of this tool, and prove judges the new rule's.
shown "validate, before the cut" gg validate
stamp "the copy cut down: the other rules' bindings of $tool taken out"
cut=0
while read -r f; do
  jq -c --arg id "$id" --arg t "$tool" 'if .id != $id and any(.bindings[]?; .tool == $t)
    then .bindings |= map(select(.tool != $t)) | if .bindings == [] then del(.bindings) else . end
    else . end' "$f" >"$work/rules.jsonl"
  if ! cmp -s "$work/rules.jsonl" "$f"; then
    cp "$work/rules.jsonl" "$f"
    cut=$((cut + 1))
  fi
done < <(find rulebook -path '*/rules/*.jsonl')
echo "files cut: $cut"
committed "cut down for prove"
shown "validate, the cut copy" gg validate
if [ "$code" != 0 ]; then
  echo "VERDICT $tool: red, the cut copy does not validate, ended $code"
  exit 1
fi

limit=20m
shown "prove, the pair judged" gg prove "$id" --level isolated --apply
limit=
proved=$code
if [ "$proved" = 124 ] || [ "$proved" = 137 ]; then
  echo "VERDICT $tool: not shown, prove ended at its limit"
  exit 1
fi
# prove's exit says "findings" for any unproven binding the run covers, so the grid's cells of this rule decide.
stamp "the grid's cells of $id"
grid=rulebook/proof/grid.json
jq -c --arg p "$id#" --arg t "$tool" '.cells[] | select(.tool == $t and (.binding | startswith($p)))' "$grid"
if ! jq -e --arg p "$id#" --arg t "$tool" \
  '[.cells[] | select(.tool == $t and (.binding | startswith($p)))] | length > 0 and all(.result == "pass")' "$grid" >/dev/null; then
  echo "VERDICT $tool: red, the rule's cells do not all pass"
  exit 1
fi
# Another rule's fail counts, unless the book holds that rule as proposed: then no tool config holds it.
proposed=$(find rulebook -path '*/rules/*.jsonl' -exec cat {} + | jq -r 'select(.status == "proposed") | .id')
other=0
while read -r binding; do
  if grep -q -x -F "${binding%%#*}" <<<"$proposed"; then
    echo "fail of a proposed rule, not counted: ${binding%%#*}"
  else
    echo "FAIL of another rule: $binding"
    other=1
  fi
done < <(jq -r --arg t "$tool" --arg p "$id#" \
  '.cells[] | select(.tool == $t and .result == "fail" and (.binding | startswith($p) | not)) | .binding' "$grid")
if [ "$other" != 0 ]; then
  echo "VERDICT $tool: red, another rule's cell fails"
  exit 1
fi
if [ "$failed" != 0 ]; then
  echo "VERDICT $tool: red, the pair of several files was not refused"
  exit 1
fi
echo "VERDICT $tool: green"
