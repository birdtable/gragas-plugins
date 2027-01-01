#!/bin/sh
# go.work and the plugins that aren't moved yet. One workspace takes one SDK for all of its modules, so a plugin on
# contract 3 and a moved one can't both be in it. "Not moved" is read, never listed: a folder plugins/<name> whose
# go.mod requires the plugin SDK and whose bundles name contract 3 and none names 4. A module on contract 3 that requires
# no SDK stays in the workspace. Once no plugin is unmoved, every rule here is the old one: go.work holds every module.
#   sh gate/go-work.sh check <root>                   go.work holds every other module and no unmoved one, and no Go
#                                                     file, go.mod or go.sum of an unmoved one is changed
#   sh gate/go-work.sh unmoved <root>                 the unmoved folders, one a line
#   sh gate/go-work.sh gowork <root> <dir>            the GOWORK that go takes in <dir>: off (unmoved) or auto
#   sh gate/go-work.sh test <root> <go> <dir>:<pkg>...  go test of each package in its folder, under that GOWORK
# What the workspace's readers (the shared CI: race, lint, deps, the Windows leg) don't see of an unmoved plugin is why
# its Go code is held still. Its other files, the embedded ones too, are held by gate/plugins.sh, which is red on any
# change in the folder of a bundle on contract 3.
set -eu
command -v jq >/dev/null || { echo "go-work: jq is not on PATH" >&2; exit 1; }
mode="${1:?usage: gate/go-work.sh <check|unmoved|gowork|test> <root> ...}"
root="$(cd "${2:?no root}" && pwd -P)"

is_unmoved() { # <folder below the root>
  case "$1" in plugins/*/*) return 1 ;; plugins/?*) ;; *) return 1 ;; esac
  [ -f "$root/$1/go.mod" ] || return 1
  grep -Eq '^(require[[:space:]]+|[[:space:]]+)github\.com/birdtable/gragas-plugin-sdk[[:space:]]' "$root/$1/go.mod" || return 1
  three=0
  for pj in "$root/$1"/*/plugin.json; do
    [ -f "$pj" ] || continue
    c="$(jq -s -r 'if length == 1 then .[0].contract else empty end' "$pj" 2>/dev/null | tr -d '\r')" || c=unreadable
    case "$c" in 4) return 1 ;; 3) three=1 ;; esac
  done
  [ "$three" = 1 ]
}
unmoved() {
  for d in "$root"/plugins/*/; do
    d="${d%/}"; d="plugins/${d##*/}"
    if is_unmoved "$d"; then printf '%s\n' "$d"; fi
  done
}
gowork() { if is_unmoved "${1#./}"; then echo off; else echo auto; fi; }

# The commit a change is held against, as gate/plugins.sh takes it. Under `forms` gate/clean-env.sh drops the runner's
# event variables, so there it is the merge base with origin/main.
base_commit() {
  ref=""
  if [ "${GITHUB_EVENT_NAME:-}" = push ] && [ "${GITHUB_REF:-}" = refs/heads/main ]; then
    ref="$(jq -r '.before // ""' "${GITHUB_EVENT_PATH:-/dev/null}" 2>/dev/null)" || ref=""
  elif [ "${GITHUB_EVENT_NAME:-}" = merge_group ]; then
    ref="$(jq -r '.merge_group.base_sha // ""' "${GITHUB_EVENT_PATH:-/dev/null}" 2>/dev/null)" || ref=""
  else
    ref="$(git merge-base origin/main HEAD 2>/dev/null)" || ref=""
  fi
  case "$ref" in *[!0]*) ;; *) return 1 ;; esac
  git rev-parse -q --verify "$ref^{commit}" 2>/dev/null
}

check() {
  cd "$root"
  nested="$(git ls-files -- '**/go.work')"
  [ -z "$nested" ] || { echo "go-work-exact: a go.work below the root is taken by go for its folder and seen by no member: $nested" >&2; exit 1; }
  mods="$(git ls-files -- go.mod '**/go.mod' | sed 's|go\.mod$||;s|/$||;s|^$|.|;s|^[^.]|./&|' | LC_ALL=C sort)"
  if [ ! -f go.work ]; then
    [ -z "$mods" ] || { echo "go-work-exact: modules exist but go.work is missing: $mods" >&2; exit 1; }
    echo "go-work-exact: no go.work and no go.mod"; return 0
  fi
  git ls-files --error-unmatch go.work go.work.sum >/dev/null 2>&1 || { echo "go-work-exact: go.work and go.work.sum must both be committed" >&2; exit 1; }
  uses="$(awk '/^use[[:space:]]*\(/{b=1;next} b&&/^\)/{b=0} b{print $1;next} /^use[[:space:]]+[^(]/{print $2}' go.work | tr -d '\r' | sed 's|/$||' | LC_ALL=C sort)"
  out="$(unmoved)"
  bad=0
  for m in $mods; do
    if is_unmoved "${m#./}"; then continue; fi
    printf '%s\n' "$uses" | grep -qxF -- "$m" || { echo "go-work-exact: go.work does not use $m, which holds a go.mod and is not a plugin waiting to be moved" >&2; bad=1; }
  done
  for u in $uses; do
    if is_unmoved "${u#./}"; then
      echo "go-work-exact: go.work uses $u, a plugin not moved yet (contract 3, requires the SDK): leave it out" >&2; bad=1
    else
      printf '%s\n' "$mods" | grep -qxF -- "$u" || { echo "go-work-exact: go.work uses $u, which holds no go.mod" >&2; bad=1; }
    fi
  done
  n=0; names=""
  for d in $out; do n=$((n+1)); names="$names ${d#plugins/}"; done
  echo "go-work-exact: outside the workspace, plugin contract 3: $n:$names"
  if [ "$n" -gt 0 ]; then
    base="$(base_commit)" || { echo "go-work-exact: no base commit to hold the unmoved plugins against" >&2; exit 1; }
    # -z: git quotes an unusual name otherwise, and a quoted one would slip past the pattern.
    t="$(mktemp)"
    trap 'rm -f "$t"' EXIT
    git diff -z --name-only --no-renames "$base" -- plugins >"$t" || exit 1
    git ls-files -z --others --exclude-standard -- plugins >>"$t" || exit 1
    held="$(tr '\0' '\n' <"$t" | { grep -E '^plugins/[^/]+/(.*/)?([^/]*\.go|go\.mod|go\.sum)$' || true; })"
    while IFS= read -r f; do
      [ -n "$f" ] || continue
      p="${f#plugins/}"; p="plugins/${p%%/*}"
      if is_unmoved "$p"; then
        echo "go-work-exact: $f: $p is not moved yet, so race, lint, deps and the Windows leg don't read it: move it to contract 4 in this change" >&2; bad=1
      fi
    done <<EOF
$held
EOF
  fi
  [ "$bad" = 0 ] || exit 1
  echo "go-work-exact: go.work holds every module but those"
}

case "$mode" in
  check) check ;;
  unmoved) unmoved ;;
  gowork) gowork "${3:?no folder}" ;;
  test)
    go="${3:?no go command}"; shift 3
    [ "$#" -gt 0 ] || { echo "go-work: test names no <dir>:<package>" >&2; exit 1; }
    for s in "$@"; do
      d="${s%%:*}"
      w="$(gowork "$d")"
      echo "go-work: go test in $d, GOWORK=$w"
      # $go is a command with its arguments, so it is split.
      # shellcheck disable=SC2086
      env -u GOFLAGS GOWORK="$w" GOPRIVATE=github.com/birdtable $go -C "$root/$d" test -count=1 -v "${s#*:}" || exit 1
    done ;;
  *) echo "go-work: no mode $mode" >&2; exit 1 ;;
esac
