#!/bin/sh
# sh gate/go-work-plants.sh: gate/go-work.sh on throwaway repos. The control holds a gate module, a moved plugin, an
# unmoved one and a contract 3 module that requires no SDK; each case of the rule is then planted and must be red with
# its words. Run from the gate's root.
set -eu
here="$(pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
fail() { echo "go-work-plants: $*" >&2; exit 1; }
# The runner's own event must not choose the base of a throwaway repo.
unset GITHUB_EVENT_NAME GITHUB_REF GITHUB_EVENT_PATH
g() { HOME="$tmp" XDG_CONFIG_HOME="$tmp" git -C "$tmp/r" -c user.name=plant -c user.email=plant@example.invalid -c commit.gpgsign=false "$@"; }
plugin() { # plugin <name> <contract> <sdk|none>
  mkdir -p "$tmp/r/plugins/$1/1.0.0"
  printf 'module example.com/%s\n\ngo 1.24\n' "$1" > "$tmp/r/plugins/$1/go.mod"
  [ "$3" = none ] || printf '\nrequire github.com/birdtable/gragas-plugin-sdk v0.1.0\n' >> "$tmp/r/plugins/$1/go.mod"
  printf '{"contract": %s}\n' "$2" > "$tmp/r/plugins/$1/1.0.0/plugin.json"
  printf 'package main\n' > "$tmp/r/plugins/$1/main.go"
}
work() { { echo 'go 1.24'; echo; echo 'use ('; for u in "$@"; do echo "	$u"; done; echo ')'; } > "$tmp/r/go.work"; }
repo() { # a fresh repo of the control, committed, with origin/main at it
  rm -rf "$tmp/r"; mkdir -p "$tmp/r/gate/a"
  printf 'module example.com/a\n\ngo 1.24\n' > "$tmp/r/gate/a/go.mod"
  plugin moved 4 sdk; plugin old 3 sdk; plugin bare 3 none
  work ./gate/a ./plugins/bare ./plugins/moved
  : > "$tmp/r/go.work.sum"
  g init -q . && g add -A && g commit -qm control && g update-ref refs/remotes/origin/main HEAD
}
check() { g add -A; HOME="$tmp" XDG_CONFIG_HOME="$tmp" sh "$here/gate/go-work.sh" check "$tmp/r" > "$tmp/out" 2>&1 && rc=0 || rc=$?; }
green() { check; [ "$rc" = 0 ] || fail "$1: is red: $(cat "$tmp/out")"; echo "go-work-plants: $1: green"; }
red() { # red <case> <words>
  check
  [ "$rc" = 1 ] || fail "$1: is not red (exit $rc): $(cat "$tmp/out")"
  grep -qF -- "$2" "$tmp/out" || fail "$1: red without \"$2\": $(cat "$tmp/out")"
  echo "go-work-plants: $1: red: $2"
}

repo; green "control"
grep -qxF "go-work-exact: outside the workspace, plugin contract 3: 1: old" "$tmp/out" || fail "control: the unmoved list is not printed: $(cat "$tmp/out")"
repo; work ./gate/a ./plugins/bare; red "a moved plugin left out" "does not use ./plugins/moved"
repo; work ./plugins/bare ./plugins/moved; red "a gate module left out" "does not use ./gate/a"
repo; work ./gate/a ./plugins/moved; red "a contract 3 module without the SDK left out" "does not use ./plugins/bare"
repo; work ./gate/a ./plugins/bare ./plugins/moved ./plugins/old; red "an unmoved plugin in it" "uses ./plugins/old, a plugin not moved yet"
repo; work ./gate/a ./plugins/bare ./plugins/moved ./gone; red "a folder with no module" "uses ./gone, which holds no go.mod"
for f in main.go go.mod go.sum new.go sub/deep.go; do
  repo; mkdir -p "$tmp/r/plugins/old/sub"; echo '// changed' >> "$tmp/r/plugins/old/$f"
  red "a changed $f of an unmoved plugin" "plugins/old/$f: plugins/old is not moved yet"
  grep -qF "move it to contract 4 in this change" "$tmp/out" || fail "a changed $f: red without what to do: $(cat "$tmp/out")"
done
repo; echo 'package main' > "$tmp/r/plugins/old/a\"b.go"
red "a new Go file of an unmoved plugin with a quote in its name" "move it to contract 4 in this change"
repo; rm "$tmp/r/plugins/old/main.go"; red "a removed Go file of an unmoved plugin" "move it to contract 4 in this change"
repo; echo '// changed' >> "$tmp/r/plugins/old/main.go"; g commit -qam change; red "a committed change of an unmoved plugin" "move it to contract 4 in this change"
repo; echo 'words' >> "$tmp/r/plugins/old/README.md"; green "a changed README of an unmoved plugin"
repo; echo '// changed' >> "$tmp/r/plugins/bare/main.go"; green "a changed Go file of a module without the SDK"
repo; plugin old 4 sdk; echo '// changed' >> "$tmp/r/plugins/old/main.go"; work ./gate/a ./plugins/bare ./plugins/moved ./plugins/old
green "a plugin moved and changed in one change"
grep -qxF "go-work-exact: outside the workspace, plugin contract 3: 0:" "$tmp/out" || fail "none unmoved: the list is not empty: $(cat "$tmp/out")"
repo; plugin old 4 sdk; red "none unmoved and one left out" "does not use ./plugins/old"
repo; [ "$(sh "$here/gate/go-work.sh" gowork "$tmp/r" plugins/old)" = off ] || fail "gowork of an unmoved plugin is not off"
[ "$(sh "$here/gate/go-work.sh" gowork "$tmp/r" plugins/moved)" = auto ] || fail "gowork of a moved plugin is not auto"
echo "go-work-plants: every plant is red with its words and every control is green"
