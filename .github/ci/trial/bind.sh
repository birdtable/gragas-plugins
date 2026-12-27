#!/usr/bin/env bash
# A trial on the branch trial/bind, never merged: a new rule with its check and pair goes into a throwaway copy of the
# public rulebook with gragas rule new and gragas bind, no file edited by hand, and gragas prove judges the pair. gragas
# 0.7.0 as released, the plugins of rulebook 4.0.0 as released, the rulebook's source at a fixed commit.
#
# APPROVES those plugins, at the digest the run prints, so it refuses any machine but a GitHub-hosted runner, which is
# thrown away. Nothing is pushed from the copy. It runs to its end and says what it saw; it is red only where a step
# could not run at all.
if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
  echo "bind: refused: this approves plugins, so it runs on a GitHub-hosted runner alone" >&2
  exit 2
fi
set -euo pipefail

GRAGAS_ARCHIVE_SHA256=781525f18c83d09e82673b3b9605fa97524dff07bfaf3678cb5fb619efef0378
RULEBOOK_VERSION=4.0.0
RULEBOOK_SOURCE=838ae942003eb7a5b3346365f10f6e89045de50e
source_url=https://github.com/birdtable/rulebook.git
work=$(mktemp -d "${RUNNER_TEMP:?}/trial.XXXXXX")
export GIT_AUTHOR_NAME=trial GIT_AUTHOR_EMAIL=trial@example.invalid
export GIT_COMMITTER_NAME=trial GIT_COMMITTER_EMAIL=trial@example.invalid

# The released binary, held to its digest.
curl -fsSL -o "$work/gragas.tar.gz" \
  https://github.com/birdtable/gragas/releases/download/v0.7.0/gragas_0.7.0_linux_amd64.tar.gz
echo "$GRAGAS_ARCHIVE_SHA256  $work/gragas.tar.gz" | sha256sum -c -
mkdir "$work/release" "$work/bin"
tar -xzf "$work/gragas.tar.gz" -C "$work/release"
gragas=$(find "$work/release" -type f -name gragas)
"$gragas" version

# The release for its plugins, and the source for the copy that is written to.
git clone -q --depth 1 --branch "v$RULEBOOK_VERSION" "$source_url" "$work/tag"
git clone -q "$source_url" "$work/main"
git -C "$work/main" checkout -q "$RULEBOOK_SOURCE"
sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0
here=$PWD
cd "$work/main"
# shellcheck source=/dev/null
. .github/ci/pins.sh
pinned_node "$work"
cd "$here"
install -m 755 "$(node -p process.execPath)" "$work/bin/node"
export PATH="$work/bin:$PATH"

# The tools at the versions their released plugins name.
declare -A plugin
for name in eslint golangci-lint ast-grep; do
  plugin[$name]=$(find "$work/tag/plugins/$name" -mindepth 1 -maxdepth 1 -type d | sort -V | tail -n 1)
  echo "plugin $name: ${plugin[$name]#"$work/tag/"}"
done
words() { jq -r '.wiring.install // [] | .[]' "${plugin[$1]}/plugin.json"; }
packages=()
for name in eslint ast-grep; do
  for word in $(words "$name"); do
    [[ $word =~ [^-]@[0-9]+\.[0-9]+\.[0-9]+$ ]] && packages+=("$word")
  done
done
version_of() {
  local word
  for word in "${packages[@]}"; do
    [ "${word%@*}" != "$1" ] || { echo "${word##*@}"; return 0; }
  done
  echo "::error::no version of $1" >&2
  return 1
}
eslint_version=$(version_of eslint)
astgrep_version=$(version_of @ast-grep/cli)
npm install --silent --ignore-scripts --no-audit --no-fund --legacy-peer-deps -g --prefix "$work/npm" "${packages[@]}"
binary=$(find "$(npm root -g --prefix "$work/npm")/@ast-grep" -path '*cli-linux-x64-gnu/ast-grep' -type f)
install -m 755 "$binary" "$work/bin/ast-grep"
golangci_module=$(words golangci-lint | grep -E '@v[0-9]+\.[0-9]+\.[0-9]+$')
golangci_version=${golangci_module##*@v}
GOTOOLCHAIN=go1.27.5 GOBIN="$work/bin" go install "$golangci_module"
goroot=$(GOTOOLCHAIN=go1.27.5 go env GOROOT)
export PATH="$work/bin:$goroot/bin:$PATH"

# The throwaway copy: the rulebook's folder alone, in a repository of its own.
book=$work/copy/rulebook home=$work/home
mkdir -p "$work/copy" "$home/.config/gragas"
cp -R "$work/main/rulebook" "$book"
git -C "$work/copy" init -q -b main
committed() {
  git -C "$work/copy" add -A
  git -C "$work/copy" commit -q --allow-empty -m "$1"
}
# gragas asks git who is writing, and gg runs it with this home.
printf '[user]\n\tname = trial\n\temail = trial@example.invalid\n' >"$home/.gitconfig"
committed "the rulebook as it is"
git -C "$work/copy" branch base
(umask 022 && {
  printf 'version: 1\nsandbox: netblock\ntool-paths:\n  %s:\n' "$book"
  printf '    eslint@%s: %s\n' "$eslint_version" "$work/npm/bin/eslint"
  printf '    golangci-lint@%s: %s\n' "$golangci_version" "$work/bin/golangci-lint"
  printf '    ast-grep@%s: %s\n' "$astgrep_version" "$work/bin/ast-grep"
} >"$home/.config/gragas/settings.yaml")

# gg <gragas arguments>: gragas in the copy with an emptied environment.
gg() {
  (cd "$book" && env -i HOME="$home" PATH="$PATH" GRAGAS_GIT="$(command -v git)" GRAGAS_BASE_REF=base \
    COLUMNS=10000 "$gragas" "$@" </dev/null)
}
# shown <title> <command>...: the whole output and the exit code, kept in $work/last.out and in $code.
shown() {
  echo "================ $1"
  shift
  code=0
  "$@" >"$work/last.out" 2>&1 || code=$?
  cat "$work/last.out"
  echo "---------------- ended $code"
}

for name in eslint golangci-lint ast-grep; do
  shown "plugin add $name" gg plugin add "${plugin[$name]}" --apply
  [ "$code" = 0 ] || continue
  shown "what the approval of $name covers" gg plugin approve "$name"
  digest=$(tr -s '[:space:]' ' ' <"$work/last.out" | grep -oE -e '--digest sha256:[0-9a-f]{64} --apply' |
    tail -n 1 | grep -oE 'sha256:[0-9a-f]{64}') || { echo "::error::no digest to approve"; exit 1; }
  shown "the approval of $name, on this runner alone" gg plugin approve "$name" --digest "$digest" --apply
done
committed "the plugins"

# The pairs, outside the copy: bind copies them in.
pairs=$work/pairs
mkdir -p "$pairs"/{eslint,golangci-lint,ast-grep}/{bad,good}/src
printf 'export function stop(): void {\n  debugger;\n}\n' >"$pairs/eslint/bad/src/stop.ts"
printf 'export function stop(): void {\n  return;\n}\n' >"$pairs/eslint/good/src/stop.ts"
cp "$pairs/eslint/bad/src/stop.ts" "$pairs/ast-grep/bad/src/stop.ts"
cp "$pairs/eslint/good/src/stop.ts" "$pairs/ast-grep/good/src/stop.ts"
for side in bad good; do
  printf 'module example.invalid/trial\n\ngo 1.27\n' >"$pairs/golangci-lint/$side/go.mod"
done
printf 'package src\n\nimport "os"\n\n// Drop removes a file.\nfunc Drop(name string) {\n\tos.Remove(name)\n}\n' \
  >"$pairs/golangci-lint/bad/src/drop.go"
printf 'package src\n\nimport "os"\n\n// Drop removes a file.\nfunc Drop(name string) error {\n\treturn os.Remove(name)\n}\n' \
  >"$pairs/golangci-lint/good/src/drop.go"

summary=()
# attempt <label> <tool> <entry> <concern> <statement> <bind option>...
attempt() {
  local label=$1 tool=$2 entry=$3 concern=$4 statement=$5 id made planned bound proved=-
  shift 5
  echo "################ $label"
  shown "$label: rule new" gg rule new --concern "$concern" --statement "$statement" --strength must --apply
  made=$code
  id=$(git -C "$work/copy" diff -U0 -- '*/rules/*.jsonl' | sed -n 's/^+{/{/p' | jq -r '.id // empty' | tail -n 1)
  if [ "$made" != 0 ] || [ -z "$id" ]; then
    summary+=("$label: rule new ended $made, no rule")
    git -C "$work/copy" checkout -q -- . && git -C "$work/copy" clean -qfd
    return 0
  fi
  committed "$label: the rule"
  local words=(bind "$id" "$tool" "$entry" --rung 1 --run-point commit
    --bad "$pairs/$tool/bad" --good "$pairs/$tool/good" "$@")
  shown "$label: bind, plan" gg "${words[@]}"
  planned=$code
  shown "$label: bind --apply" gg "${words[@]}" --apply
  bound=$code
  echo "---------------- what bind changed, no file edited by hand"
  git -C "$work/copy" status --porcelain --untracked-files=all
  grep -h "\"id\":\"$id\"" "$book"/*/*/rules/*.jsonl || true
  if [ "$bound" = 0 ]; then
    committed "$label: bound"
    shown "$label: prove, the pair judged" gg prove "$id" --apply
    proved=$code
  fi
  committed "$label: done"
  summary+=("$label: $id: rule new $made, bind plan $planned, bind apply $bound, prove $proved")
}

attempt eslint eslint no-debugger ts.errors "Leave no debugger statement in the source."
attempt golangci-lint golangci-lint errcheck go.errors "Check the error of every call that returns one."
# A rule of ast-grep's own has a body, and the rulebook's lines hold it as the binding's value. bind has no flag for a
# value, so both ways a user would try are run.
attempt "ast-grep, the entry alone" ast-grep trial-no-debugger ts.errors "Keep debugger out of the source."
attempt "ast-grep, the body as options" ast-grep trial-no-debugger-2 ts.errors "Keep every debugger out of the source." \
  --option language=TypeScript --option 'rule={"pattern":"debugger"}'

echo "================ summary"
printf '%s\n' "${summary[@]}"
