#!/usr/bin/env bash
# All five served tools, their plugins as PLUGIN_SHAS names them.
# One small project with a Go module and TypeScript on Windows, where gragas has no network block. golangci-lint and
# ast-grep are read without one, so they are checked. ESLint's, tsc's and markdownlint-cli2's configs are read only
# behind it, so the three are in not_checked, saying so: this proves nothing of them, and nothing tells their rules as held. No folder is left or said to be unreleased. The
# time is printed and not judged. Run from Git Bash.
#
# usage, from the repository's root: bash .github/ci/trial/windows.sh <full gragas sha> <full rulebook sha>
if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
  echo "windows: refused: this approves plugins, so it runs on a GitHub-hosted runner alone" >&2
  exit 2
fi
set -euo pipefail
GRAGAS_SHA=${1:?the full sha of gragas} RULEBOOK_SHA=${2:?the full sha of the rulebook}
# gragas trusts no folder another account can change, and the hosted image's D:, where RUNNER_TEMP is, is one:
# so the run works below the account's own profile.
RUNNER_TEMP=$(cygpath -u "${USERPROFILE:?}")/trial-run
mkdir -p "$RUNNER_TEMP"
exe=.exe
# jq writes CRLF here unless told not to.
jq() { command jq -b "$@"; }
. .github/ci/trial/lib.sh

git_exe=$(cygpath -w "$(command -v git).exe")
# in_env <folder> <home> <command>...: the runner's own environment, which Windows programs need; gragas keeps its
# files below LOCALAPPDATA, not below a home.
in_env() {
  local folder=$1
  shift 2
  (cd "$folder" && env GRAGAS_GIT="$git_exe" "$@")
}
appdata=$(cygpath -u "${LOCALAPPDATA:?}")

left_out=""
take_plugins
gragas_and_book
same_modules
# With forward slashes: a pin's source with backslashes is refused.
from=$(cygpath -m "$from")
pinned_packages

# The programs, outside every project, each script named as itself and not by its shim.
tool_folder=$appdata/trial-tools
npm install --silent --ignore-scripts --no-audit --no-fund --legacy-peer-deps --prefix "$(cygpath -w "$tool_folder")" \
  "eslint@${eslint_version:?}" "typescript@${tsc_version:?}" "@ast-grep/cli@${astgrep_version:?}" \
  "markdownlint-cli2@${markdownlint_version:?}"
markdownlint=$tool_folder/node_modules/markdownlint-cli2
markdownlint=$markdownlint/$(jq -er '.bin | if type == "string" then . else .["markdownlint-cli2"] end' "$markdownlint/package.json")
binary=$(find "$tool_folder/node_modules/@ast-grep" -path '*cli-win32-x64-msvc/ast-grep.exe' -type f)
cp "$binary" "$tool_folder/ast-grep.exe"
# golangci-lint, by the plugin's own install line.
lint=$(jq -er '.wiring.install[] | select(test("golangci-lint@v"))' "$work/bundles/golangci-lint"/*/plugin.json)
lint_version=${lint##*@v}
env GOBIN="$(cygpath -w "$tool_folder")" GOTOOLCHAIN="$go_pin" CGO_ENABLED=0 go install "$lint"

# machine <home> <project>: the settings of a Windows user. gragas has no network block on Windows, so sandbox is none.
machine() {
  mkdir -p "$appdata/gragas"
  printf 'version: 1\nsandbox: none\ntool-paths:\n  %s:\n    golangci-lint@%s: %s\n    eslint@%s: %s\n    tsc@%s: %s\n    ast-grep@%s: %s\n    markdownlint-cli2@%s: %s\n' \
    "$(cygpath -w "$2")" \
    "$lint_version" "$(cygpath -w "$tool_folder/golangci-lint.exe")" \
    "$eslint_version" "$(cygpath -w "$tool_folder/node_modules/eslint/bin/eslint.js")" \
    "$tsc_version" "$(cygpath -w "$tool_folder/node_modules/typescript/bin/tsc")" \
    "$astgrep_version" "$(cygpath -w "$tool_folder/ast-grep.exe")" \
    "$markdownlint_version" "$(cygpath -w "$markdownlint")" \
    >"$appdata/gragas/settings.yaml"
}

echo "node $(node --version); sandbox: none, since gragas's settings page gives Windows no network block"
echo "WHAT THIS LEG CAN'T SHOW: the reads behind the block (ESLint's, tsc's and markdownlint-cli2's configs), a tsconfig that extends a file among them"
with_go=1
project "$work/w1"
cat "$appdata/gragas/settings.yaml"

failed=()
code=0
began=$(now_ms)
gg "$work/w1" check >"$work/check.out" 2>&1 || code=$?
ms=$(($(now_ms) - began))
cat "$work/check.out"
echo "check: $ms ms, ended $code (the time is not judged)"
# docs/spec.md line 535: check ends 4 "where it is not ready, as when a tool that a rule of any strength is bound to
# could not be checked".
[ "$code" = 4 ] || failed+=("check ended $code, not 4")
not_checked "$work/w1" '["golangci-lint","ast-grep"]' ||
  failed+=("golangci-lint or ast-grep was not checked, or what was not checked can't be read")
for tool in eslint tsc markdownlint-cli2; do
  jq -e --arg tool "$tool" 'any(.not_checked[]; .tool == $tool and (.msg | test("network block|sandboxed")))' \
    "$work/check.json" >/dev/null || failed+=("$tool is not in not_checked with the missing block as its reason")
done
# holds.json says how far the rules are held: a rule of a tool that was not checked stands there as open, as one that
# could not be compared, and one of the two tools that were checked does not.
. .github/ci/trial/proof.sh
holds=$work/w1/.gragas/holds.json
if [ -f "$holds" ]; then
  jq -c '.holds | {held, half, reader, open: (.open | length), whys: ([.open[].why] | group_by(.) | map({(.[0]): length}) | add)}' "$holds" || true
  for tool in eslint tsc markdownlint-cli2; do
    tool_open "$holds" "$tool" "$work/w1/.gragas/pin.json" || failed+=("holds.json tells a rule of $tool as held, which was not checked")
  done
  for tool in golangci-lint ast-grep; do
    tool_judged "$holds" "$tool" "$work/w1/.gragas/pin.json" || failed+=("holds.json has no judged rule of $tool")
  done
else
  failed+=("holds.json is not there")
fi
! grep -q 'could not be released' "$work/preset.out" "$work/check.out" "$work/check.err" "$work/check.json" ||
  failed+=("a folder could not be released")

scratch=$appdata/gragas/Cache/scratch
if [ -d "$appdata/gragas/Cache" ]; then
  echo "below $scratch:"
  [ ! -d "$scratch" ] || find "$scratch" -mindepth 1 -maxdepth 2
  [ ! -d "$scratch" ] || [ -z "$(find "$scratch" -mindepth 1 -maxdepth 1 -type d)" ] || failed+=("a scratch folder is left")
else
  failed+=("gragas's cache is not where it was looked for, so no scratch folder was looked for")
fi

echo "not proved here: eslint, tsc and markdownlint-cli2, which are not checked on Windows"
[ "${#failed[@]}" = 0 ] || { printf '::error::%s\n' "${failed[@]}"; echo "windows: red; check took $ms ms"; exit 1; }
echo "windows: all held; check took $ms ms"
