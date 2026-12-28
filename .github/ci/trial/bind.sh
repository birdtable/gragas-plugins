#!/usr/bin/env bash
# A trial on the branch trial/bind-3, never merged: a new rule with its check and pair goes into a throwaway whole
# checkout of the public rulebook's source for 4.1.0 with gragas rule new and gragas bind, and gragas prove judges the
# pair. gragas 0.7.0 as released, the plugins the checkout locks, the tools' packages installed as the rulebook's CI
# installs them. No file is edited by hand but the one case that says so.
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
RULEBOOK_VERSION=4.1.0
RULEBOOK_SOURCE=fe9312ece0d0120789d9ad06c4cf5202c130f85e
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

# The isolated level needs a user namespace of its own, which this runner's AppArmor refuses until told otherwise.
sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0

# The whole source, at the commit 4.1.0 was made from.
git clone -q "$source_url" "$work/copy"
git -C "$work/copy" checkout -q -b trial "$RULEBOOK_SOURCE"
echo "source $(git -C "$work/copy" log -1 --format='%h %s'), which the release $RULEBOOK_VERSION was made from"
sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0
here=$PWD
cd "$work/copy"
# shellcheck source=/dev/null
. .github/ci/pins.sh
pinned_node "$work"
cd "$here"
install -m 755 "$(node -p process.execPath)" "$work/bin/node"
export PATH="$work/bin:$PATH"

# The tools at the versions their released plugins name.
declare -A plugin
for name in eslint golangci-lint ast-grep; do
  plugin[$name]=$work/copy/plugins/$name/$(jq -r --arg n "$name" '.plugins[] | select(.name == $n) | .version' "$work/copy/plugins/lock.json")
  echo "plugin $name: ${plugin[$name]#"$work/copy/"}"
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

# The checkout, and the packages a project of these tools has beside its files.
book=$work/copy home=$work/home
mkdir -p "$home/.config/gragas"
# gragas asks git who is writing, and gg runs it with this home.
printf '[user]\n\tname = trial\n\temail = trial@example.invalid\n' >"$home/.gitconfig"
printf '%s\n' node_modules package.json package-lock.json >>"$book/.git/info/exclude"
(cd "$book" && npm install --silent --save-exact --legacy-peer-deps --ignore-scripts --no-audit --no-fund "${packages[@]}")
committed() {
  git -C "$book" add -A
  git -C "$book" commit -q --allow-empty -m "$1"
}
git -C "$book" branch base
(umask 022 && {
  printf 'version: 1\nsandbox: netblock\ntool-paths:\n  %s:\n' "$book"
  printf '    eslint@%s: %s\n' "$eslint_version" "$work/npm/bin/eslint"
  printf '    golangci-lint@%s: %s\n' "$golangci_version" "$work/bin/golangci-lint"
  printf '    ast-grep@%s: %s\n' "$astgrep_version" "$work/bin/ast-grep"
} >"$home/.config/gragas/settings.yaml")

# gg <gragas arguments>: gragas in the copy with an emptied environment.
# A limit ends gragas itself with SIGQUIT, at which Go prints where every goroutine stands.
gg() {
  local run=("$gragas")
  [ -z "${limit:-}" ] || run=(timeout --signal=QUIT --kill-after=30 "$limit" "$gragas")
  (cd "$book" && env -i HOME="$home" PATH="$PATH" GRAGAS_GIT="$(command -v git)" GRAGAS_BASE_REF=base \
    COLUMNS=10000 GOTRACEBACK=all "${run[@]}" "$@" </dev/null)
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

# Every locked plugin, since a command may load all of them.
for name in $(jq -r '.plugins[].name' "$book/plugins/lock.json"); do
  shown "what the approval of $name covers" gg plugin approve "$name"
  digest=$(tr -s '[:space:]' ' ' <"$work/last.out" | grep -oE -e '--digest sha256:[0-9a-f]{64} --apply' |
    tail -n 1 | grep -oE 'sha256:[0-9a-f]{64}') || { echo "::error::no digest to approve"; exit 1; }
  shown "the approval of $name, on this runner alone" gg plugin approve "$name" --digest "$digest" --apply
done
committed "as approved"
git -C "$book" branch approved

# The pairs, outside the copy: bind copies them in.
pairs=$work/pairs
mkdir -p "$pairs"/{eslint,golangci-lint,ast-grep}/{bad,good}/src
printf 'export function stop(): void {\n  debugger;\n}\n' >"$pairs/eslint/bad/src/stop.ts"
printf 'export function stop(): void {\n  return;\n}\n' >"$pairs/eslint/good/src/stop.ts"
cp "$pairs/eslint/bad/src/stop.ts" "$pairs/ast-grep/bad/src/stop.ts"
cp "$pairs/eslint/good/src/stop.ts" "$pairs/ast-grep/good/src/stop.ts"
# golangci-lint takes a pair of one file a side and no pair of several, so its two examples are one file each.
printf 'package src\n\nimport "os"\n\n// Drop removes a file.\nfunc Drop(name string) {\n\tos.Remove(name)\n}\n' \
  >"$pairs/golangci-lint/bad.go"
printf 'package src\n\nimport "os"\n\n// Drop removes a file.\nfunc Drop(name string) error {\n\treturn os.Remove(name)\n}\n' \
  >"$pairs/golangci-lint/good.go"

summary=()
# attempt <label> <tool> <entry> <concern> <statement> <bind option>...
attempt() {
  local label=$1 tool=$2 entry=$3 concern=$4 statement=$5 id made planned bound proved=-
  shift 5
  local ext=
  if [ "$tool" = golangci-lint ]; then ext=.go; fi
  ext=${one_file:-$ext}
  echo "################ $label"
  shown "$label: rule new" gg rule new --concern "$concern" --statement "$statement" --strength must --apply
  made=$code
  id=$(git -C "$book" diff -U0 -- '*/rules/*.jsonl' | sed -n 's/^+{/{/p' | jq -r '.id // empty' | tail -n 1)
  if [ "$made" != 0 ] || [ -z "$id" ]; then
    summary+=("$label: rule new ended $made, no rule")
    git -C "$book" checkout -q -- . && git -C "$book" clean -qfd
    return 0
  fi
  committed "$label: the rule"
  local words=(bind "$id" "$tool" "$entry" --rung 1 --run-point commit
    --bad "$pairs/$tool/bad$ext" --good "$pairs/$tool/good$ext" "$@")
  shown "$label: bind, plan" gg "${words[@]}"
  planned=$code
  shown "$label: bind --apply" gg "${words[@]}" --apply
  bound=$code
  echo "---------------- what bind changed, no file edited by hand"
  git -C "$book" status --porcelain --untracked-files=all
  grep -h "\"id\":\"$id\"" "$book"/rulebook/*/*/rules/*.jsonl || true
  if [ "$bound" = 0 ]; then
    if [ -n "${body:-}" ]; then
      echo "---------------- BY HAND: the rule's body as the binding's value, which bind has no flag for"
      local file
      file=$(grep -l "\"id\":\"$id\"" "$book"/rulebook/*/*/rules/*.jsonl)
      jq -c --arg id "$id" --argjson body "$body" 'if .id == $id then .bindings[0].value = $body else . end' \
        "$file" >"$work/edited.jsonl"
      cp "$work/edited.jsonl" "$file"
      git -C "$book" diff --stat
    fi
    committed "$label: bound"
    # The processes five seconds before the limit: whether a tool still runs, and whether it works or waits.
    (sleep $((seconds - 5)) >/dev/null 2>&1 && echo "---------------- processes at $((seconds - 5)) s of $label" &&
      ps -eo pid,ppid,stat,etime,time,args --forest) &
    local watcher=$! began=$SECONDS
    limit=$seconds
    shown "$label: prove, the pair judged" gg prove "$id" --level isolated --apply
    proved=$code
    limit=
    kill "$watcher" 2>/dev/null || true
    echo "---------------- prove took $((SECONDS - began)) s of $seconds allowed, ended $proved (124: the limit)"
  fi
  committed "$label: done"
  summary+=("$label: $id: rule new $made, bind plan $planned, bind apply $bound, prove $proved")
}

seconds=300
attempt golangci-lint golangci-lint errcheck go.errors "Check the error of every call that returns one."
# A rule of ast-grep's own has a body, and the rulebook's lines hold it as the binding's value.
attempt "ast-grep, the entry alone" ast-grep trial-no-debugger ts.errors "Keep debugger out of the source."
body='{"kind":"debugger_statement"}'
# From the state before the first attempt, which may have bound this entry.
git -C "$book" switch -q -c with-body approved
attempt "ast-grep, the body in the rule's line" ast-grep trial-no-debugger ts.errors "Keep every debugger out of the source." \
  --option language=typescript --option 'message=No debugger.'
body=

# ESLint last, so that the others have a verdict whatever it does: the folder pair, then the smallest pair.
seconds=240
git -C "$book" switch -q -c eslint-folder approved
attempt eslint eslint no-debugger ts.errors "Leave no debugger statement in the source."
git -C "$book" switch -q -c eslint-one-file approved
cp "$pairs/eslint/bad/src/stop.ts" "$pairs/eslint/bad.ts"
cp "$pairs/eslint/good/src/stop.ts" "$pairs/eslint/good.ts"
one_file=.ts
attempt "eslint, one file a side" eslint no-debugger ts.errors "Leave no debugger statement in the source."
one_file=

echo "================ summary"
printf '%s\n' "${summary[@]}"
