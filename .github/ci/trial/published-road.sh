#!/usr/bin/env bash
# What a new project meets with what is published today: a released gragas and the rulebook's releases.
#   a: init with no --version in an empty project, then check: which release, which words, which exit.
#   b: init --version 2.0.0, then check. Red where it does not judge.
#   d: in a copy of b's project, whether init --agents writes files for a harness plugin, or refuses.
#   c: how the project a leaves gets back to 2.0.0 with that gragas's own commands, if at all.
# Each part runs whatever the others do. A line that starts with "$ gragas" is the command as typed.
#   published-road.sh <gragas release>
set -euo pipefail

if [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
  echo "published-road.sh runs on a hosted runner only" >&2
  exit 2
fi
today=$1
work=$(cd "$(mktemp -d)" && pwd -P)
export GIT_AUTHOR_NAME=trial GIT_AUTHOR_EMAIL=trial@example.invalid
export GIT_COMMITTER_NAME=trial GIT_COMMITTER_EMAIL=trial@example.invalid

archive=gragas_${today#v}_linux_amd64.tar.gz
mkdir -p "$work/bin"
for file in "$archive" checksums.txt; do
  curl -fsSL -o "$work/bin/$file" "https://github.com/birdtable/gragas/releases/download/$today/$file"
done
(cd "$work/bin" && grep -F " $archive" checksums.txt | sha256sum -c - && tar -xzf "$archive" --strip-components=1)
export PATH=$work/bin:$PATH

# Without the released gragas, nothing below would be its answer.
if ! said=$("$work/bin/gragas" --version 2>&1) || [[ $said != *"${today#v}"* ]]; then
  echo "published-road.sh: gragas $today was not installed: $said" >&2
  exit 1
fi

# gragas runs only the git it is told of, as a person would have to name it.
GRAGAS_GIT=$(command -v git)
export GRAGAS_GIT
echo "GRAGAS_GIT=$GRAGAS_GIT"
if ! "$GRAGAS_GIT" --version; then
  echo "published-road.sh: the named git does not answer" >&2
  exit 1
fi

from=https://github.com/birdtable/rulebook
parts=code,docs,gates,tests
ended=0

# in_project <name> <command...>: run it in that project, with a home of its own.
in_project() {
  local name=$1
  shift
  (cd "$work/$name" && env -u XDG_CONFIG_HOME -u XDG_STATE_HOME -u XDG_CACHE_HOME -u XDG_DATA_HOME \
    HOME="$work/home-$name" "$@" </dev/null)
}

# typed <name> <gragas arguments...>: print the command, run it, keep its words and its exit.
typed() {
  local name=$1
  shift
  echo
  echo "\$ gragas $*"
  ended=0
  in_project "$name" gragas "$@" >"$work/said.out" 2>&1 || ended=$?
  cat "$work/said.out"
  echo "[exit $ended]"
}

# changed <name>: what differs in the tree from the last commit, then commit it.
changed() {
  echo "--- the tree of $1 against its last commit:"
  git -C "$work/$1" status --porcelain --untracked-files=all
  if [ -f "$work/$1/.gragas/pin.json" ]; then cat "$work/$1/.gragas/pin.json"; else echo "no .gragas/pin.json"; fi
  git -C "$work/$1" add --all
  git -C "$work/$1" commit -q --allow-empty -m "after a command"
}

empty_project() {
  mkdir -p "$work/$1" "$work/home-$1"
  git -C "$work/$1" init -q -b main
  printf '# Orchard\n' >"$work/$1/README.md"
  git -C "$work/$1" add --all
  git -C "$work/$1" commit -q -m "an empty project"
}

# set_up <name> [--version <v>]: the plan without parts, the plan with them, then --apply.
set_up() {
  local name=$1
  shift
  local -a init=(init --kind project --rulebook gragas-rules --from "$from" "$@")
  typed "$name" "${init[@]}"
  typed "$name" "${init[@]}" --parts "$parts" --kinds cli
  typed "$name" "${init[@]}" --parts "$parts" --kinds cli --apply
  changed "$name"
}

# checked <name>: check as a person runs it. Where it asks for a fetch or a plugin's approval, that line is
# run once, on this hosted machine, and check is run again.
checked() {
  local name=$1 line
  local -a argv asked
  typed "$name" check
  mapfile -t asked < <(tr -s '[:space:]' ' ' <"$work/said.out" |
    grep -oE 'gragas (fetch|plugin approve)( --[a-z-]+( [^- ][^ ,;]*)?)*' |
    sed -E 's/(--apply).*/\1/; s/[.]+$//' | awk '!seen[$0]++' || true)
  [ "${#asked[@]}" != 0 ] || return 0
  for line in "${asked[@]}"; do
    read -r -a argv <<<"${line#gragas }"
    typed "$name" "${argv[@]}"
  done
  changed "$name"
  typed "$name" check
}

part_a() {
  empty_project a
  set_up a
  checked a
}

part_b() {
  empty_project b
  set_up b --version 2.0.0
  jq -e '.version == "2.0.0"' "$work/b/.gragas/pin.json" >/dev/null || {
    echo "::error::b: init --version 2.0.0 left no project pinned to 2.0.0"
    return 1
  }
  checked b
  local of_check=$ended
  typed b check --json
  [[ $of_check = 0 || $of_check = 1 ]] || {
    echo "::error::b: check ended $of_check, so it did not judge"
    return 1
  }
  jq -e '[.. | objects | select(has("not_checked"))]
    | length > 0 and all(.[]; [.not_checked[]? | select(.cause)] | length == 0)' "$work/said.out" >/dev/null || {
    echo "::error::b: check --json holds no judged result, or a row that ended the run early"
    return 1
  }
}

part_c() {
  if [ ! -d "$work/a" ]; then
    echo "a made no folder"
    return 0
  fi
  cp -R "$work/a" "$work/c"
  cp -R "$work/home-a" "$work/home-c"
  typed c help
  typed c upgrade --help
  typed c init --help
  if [ -f "$work/c/.gragas/pin.json" ]; then
    typed c upgrade --to 2.0.0
    changed c
    typed c upgrade --to 2.0.0 --apply
    changed c
    checked c
  else
    echo "a left no project: there is nothing pinned to 3.0.0 to go back from"
  fi
  # What a person would try next, in a fresh copy of what a left.
  rm -r "$work/c" "$work/home-c"
  cp -R "$work/a" "$work/c"
  cp -R "$work/home-a" "$work/home-c"
  typed c init --kind project --rulebook gragas-rules --from "$from" --version 2.0.0 --parts "$parts" --kinds cli --apply
  changed c
  checked c
}

# The harness plugin claude-code 1.0.0, built, as the public plugins repository holds it on the contract of
# the released gragas.
harness_sha=85fbead8ef01ea9d9f8ce7a017903ab821a399c4

# d: whether that gragas can write files for agents at all, in a copy of the project b leaves.
part_d() {
  if [ ! -f "$work/b/.gragas/pin.json" ]; then
    echo "b left no project: files for agents were not tried"
    return 1
  fi
  cp -R "$work/b" "$work/d"
  cp -R "$work/home-b" "$work/home-d"
  git init -q "$work/gp"
  git -C "$work/gp" fetch -q --depth 1 https://github.com/birdtable/gragas-plugins "$harness_sha"
  git -C "$work/gp" checkout -q FETCH_HEAD
  typed d plugin add "$work/gp/plugins/claude-code/1.0.0" --apply
  typed d plugin approve --from-lock --apply
  changed d
  typed d init --agents claude-code
  # Where it asks for git to be named, it is named as its words say and the plan is asked again.
  if grep -qF 'the settings name no git' "$work/said.out"; then
    GRAGAS_GIT=$(command -v git)
    export GRAGAS_GIT
    echo "\$ export GRAGAS_GIT=$GRAGAS_GIT"
    typed d init --agents claude-code
  fi
  typed d init --agents claude-code --apply
  local answer=$ended
  echo "--- files under .claude, AGENTS.md and CLAUDE.md after it:"
  (cd "$work/d" && find . -path ./.git -prune -o -type f \( -path './.claude/*' -o -name AGENTS.md -o -name CLAUDE.md \) -print)
  changed d
  echo "d: init --agents claude-code --apply ended $answer"
}

red=0
for part in a b d c; do
  echo
  echo "================ part $part"
  # Not after || or in an if: there the shell would drop -e inside the part.
  set +e
  (
    set -e
    "part_$part"
  )
  code=$?
  set -e
  if [ "$code" != 0 ]; then
    echo "part $part ended $code"
    # c and d ask a question: whatever they find is an answer.
    [[ $part = c || $part = d ]] || red=1
    [ "$part" != a ] || echo "::warning::a did not run to its end; its words are above"
  fi
done
[ "$red" = 0 ] || exit 1
echo "a new project pinned to 2.0.0 is judged by gragas $today"
