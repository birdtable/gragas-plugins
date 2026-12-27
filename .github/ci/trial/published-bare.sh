# shellcheck shell=bash
# The walk on a bare machine: git named by GRAGAS_GIT, as the release text says first; no settings file, no
# GRAGAS_BASE_REF, Ubuntu's user namespace setting as
# it is. Each gragas command is run as it stands, and its exit, time and whole words are kept. Where the words name a
# remedy, that one is applied and the command run again. Where they name none and something is still not checked, the
# walk says "a user stands here", sets what the trial knows and goes on. Sourced by person.sh, after published-lib.sh.

walk=$work/walk.txt
state=$work/state
mkdir -p "$state" "$work/gobin" "$work/home-person"
: >"$walk"
# Nothing ends the walk: each command after a stop is still run and its words kept.
set +e +u +o pipefail
: >"$state/git"
echo "GRAGAS_GIT is set from the start, as the release text says: tell gragas which git to run first" >>"$walk"
export PATH="$work/gobin:$(dirname "$gragas"):$PATH"
echo "Ubuntu's user namespace setting: $(sysctl -n kernel.apparmor_restrict_unprivileged_userns)" >>"$walk"
: >"$work/outside.log"
trap 'echo "---------------- the tools installed outside the project"; cat "$work/outside.log"
  echo "================ THE WALK"; cat "$walk"' EXIT

# in_env: as lib.sh has it, but GRAGAS_GIT is there only once a user has set it.
in_env() {
  local folder=$1 home=$2
  local -a set=()
  shift 2
  mkdir -p "$home"
  [ ! -e "$state/git" ] || set+=("GRAGAS_GIT=$(command -v git)")
  (cd "$folder" && env -i HOME="$home" PATH="$PATH" "${set[@]+"${set[@]}"}" "$@")
}

# settings_file: what the user has written there so far; no file until the words have asked for one.
settings_file() {
  local file=$work/home-person/.config/gragas/settings.yaml
  [ -e "$state/netblock" ] || [ -e "$state/tools" ] || return 0
  mkdir -p "${file%/*}"
  if [ -e "$state/tools" ]; then
    machine "$work/home-person" "$folder"
    [ -e "$state/netblock" ] || sed '/^sandbox:/d' "$file" >"$file.new"
    [ -e "$state/netblock" ] || mv "$file.new" "$file"
  else
    (umask 022 && printf 'version: 1\nsandbox: netblock\n' >"$file")
  fi
}

# What check says where a served tool did not run; the rows of tools no plugin serves are not it.
unready='is not ready on this machine|bindings not judged'

# mend <output file> <command>: one remedy, not yet applied, for what the output says. Ends 1 where there is none.
mend() {
  local out=$1
  if [ ! -e "$state/netblock" ] && grep -q -F 'sandbox: netblock' "$out"; then
    : >"$state/netblock"
    echo ">> the words name it: sandbox: netblock is written in the settings file" >>"$walk"
  elif [ ! -e "$state/tools" ] && grep -q -F 'tool-paths' "$out"; then
    outside_tools >>"$work/outside.log" 2>&1
    : >"$state/tools"
    echo ">> the words name it: each tool is installed outside the project and named under tool-paths" >>"$walk"
  elif [ ! -e "$state/base" ] && grep -q -F 'GRAGAS_BASE_REF' "$out"; then
    : >"$state/base"
    echo ">> the words name it: GRAGAS_BASE_REF is set to the branch base" >>"$walk"
  elif [ "$2" = check ] && [ ! -e "$state/netblock" ] && grep -q -E "$unready" "$out"; then
    : >"$state/netblock"
    echo ">> a user stands here: no words ask for sandbox: netblock; the trial writes it" >>"$walk"
  elif [ "$2" = check ] && [ ! -e "$state/tools" ] && grep -q -E "$unready" "$out"; then
    outside_tools >>"$work/outside.log" 2>&1
    : >"$state/tools"
    echo ">> a user stands here: no words ask for tool-paths; the trial names the tools" >>"$walk"
  elif [ "$2" = check ] && [ ! -e "$state/userns" ] && grep -q -E "$unready" "$out"; then
    sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0 >>"$walk"
    : >"$state/userns"
    echo ">> a user stands here, unless the words above name this: Ubuntu's user namespace setting is opened by sudo" \
      >>"$walk"
  else
    return 1
  fi
}

# gg: the command, mended and run again while its words give a reason to. Only the last run's words are its output.
gg() {
  local folder=$1 code start out=$work/gg.out
  shift
  while :; do
    code=0
    settings_file
    local -a base=()
    [ ! -e "$state/base" ] || base=(GRAGAS_BASE_REF=base)
    start=$(now_ms)
    in_env "$folder" "$work/home-person" env "${base[@]+"${base[@]}"}" COLUMNS=10000 "$gragas" "$@" </dev/null \
      >"$out" 2>&1 || code=$?
    { echo "---------------- \$ gragas $*"; cat "$out"; echo "exit $code, $(($(now_ms) - start)) ms"; } >>"$walk"
    # A command that ended 0 is not run again, but for check, which can end 0 with tools not checked.
    { [ "$code" != 0 ] || [ "$1" = check ]; } || break
    mend "$out" "$1" || break
  done
  cat "$out"
  return "$code"
}

# bare_set_up: the four lines of the rulebook's release text for a new project, in their order.
bare_set_up() {
  local -a line=(init --kind project --rulebook gragas-rules --from "$from" --version "$version_made"
    --parts "code,tests,go,ts,cli,gates,supply" --kinds cli)
  local plan shown hash digest code=0
  plan=$(gg "$folder" "${line[@]}") || true
  hash=$(grep -oE 't2:[0-9a-f]{64}' <<<"$plan" | tail -n 1) ||
    { echo "::error::init's plan names no content hash"; return 1; }
  local -a approve=(plugin approve --from "$from" --version "$version_made" --content-hash "$hash")
  shown=$(gg "$folder" "${approve[@]}") || true
  digest=$(tr -s '[:space:]' ' ' <<<"$shown" | grep -oE -e '--digest sha256:[0-9a-f]{64} --apply' | tail -n 1 |
    grep -oE 'sha256:[0-9a-f]{64}') || { echo "::error::no line with a digest to approve the release"; return 1; }
  gg "$folder" "${approve[@]}" --digest "$digest" --apply >/dev/null
  gg "$folder" "${line[@]}" --apply >"$work/init.out" || code=$?
  cat "$work/init.out"
  [ "$code" = 0 ] || { echo "::error::init --apply ended $code"; return 1; }
  gg "$folder" fetch --apply
}
