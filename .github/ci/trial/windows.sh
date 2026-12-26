#!/usr/bin/env bash
# One new TypeScript project on Windows: check ends 0, eslint and tsc are checked, nothing says a folder could not be
# released, and no scratch folder is left. The time is printed and not judged. Run from Git Bash.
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

gragas_and_book
from=$(cygpath -w "$from")
pinned_packages

# The programs, outside every project, each script named as itself and not by its shim.
tool_folder=$appdata/trial-tools
npm install --silent --ignore-scripts --no-audit --no-fund --legacy-peer-deps --prefix "$(cygpath -w "$tool_folder")" \
  "eslint@${eslint_version:?}" "typescript@${tsc_version:?}" "@ast-grep/cli@${astgrep_version:?}"
binary=$(find "$tool_folder/node_modules/@ast-grep" -path '*cli-win32-x64-msvc/ast-grep.exe' -type f)
cp "$binary" "$tool_folder/ast-grep.exe"

# machine <home> <project>: the settings of a Windows user. gragas has no network block on Windows, so sandbox is none.
machine() {
  mkdir -p "$appdata/gragas"
  printf 'version: 1\nsandbox: none\ntool-paths:\n  %s:\n    eslint@%s: %s\n    tsc@%s: %s\n    ast-grep@%s: %s\n' \
    "$(cygpath -w "$2")" \
    "$eslint_version" "$(cygpath -w "$tool_folder/node_modules/eslint/bin/eslint.js")" \
    "$tsc_version" "$(cygpath -w "$tool_folder/node_modules/typescript/bin/tsc")" \
    "$astgrep_version" "$(cygpath -w "$tool_folder/ast-grep.exe")" \
    >"$appdata/gragas/settings.yaml"
}

echo "node $(node --version); sandbox: none, since gragas's settings page gives Windows no network block"
echo "by that page a config that loads code, or that is read with node_modules linked, needs the block: ESLint's and tsc's"
project "$work/w1"
cat "$appdata/gragas/settings.yaml"

failed=()
code=0
began=$(date +%s%N)
gg "$work/w1" check >"$work/check.out" 2>&1 || code=$?
ms=$((($(date +%s%N) - began) / 1000000))
cat "$work/check.out"
echo "check: $ms ms, ended $code (the time is not judged)"
[ "$code" = 0 ] || failed+=("check ended $code")
not_checked "$work/w1" '["eslint","tsc"]' || failed+=("eslint or tsc was not checked, or what was not checked can't be read")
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

[ "${#failed[@]}" = 0 ] || { printf '::error::%s\n' "${failed[@]}"; exit 1; }
echo "windows: all held"
