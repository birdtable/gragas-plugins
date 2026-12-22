#!/bin/sh
# sh gate/record-stderr.sh <eslint|tsc|dependency-cruiser>, on a trial branch alone and never landed: one
# recording of a node tool with a config behind gragas's sandbox, with everything the tool writes to
# stderr in the log, which gragas's own refusal leaves out. On Linux the stderr is read from a trace and
# the tool is as installed; elsewhere a few lines at the head of the tool's script copy it to a file. No
# recording is kept: it is for a runner that is thrown away after.
set -u
name="${1:?usage: record-stderr.sh <tool>}"
root="$(pwd -P)"
tmp="$(mktemp -d)" || exit 1
tmp="$(cd "$tmp" && pwd -P)"
bin="$tmp/bin" work="$tmp/work" state="$tmp/state" tool="$tmp/bin/npm"
bundle="$root/plugins/$name/3.0.0"

die() { echo "record-stderr: setup: $*" >&2; exit 1; }
# strace before the umask below, so the system's own files keep their modes.
if [ "$(uname -s)" = Linux ]; then
  { sudo apt-get update -qq && sudo apt-get install -y -qq strace > /dev/null; } || die "strace could not be installed"
fi
umask 077
mkdir -p "$bin/node" "$tool" "$work" "$state" || exit 1
cp "$(readlink -f "$(command -v node)")" "$bin/node/node" || die "no node"
chmod 700 "$bin/node/node"
PATH="$bin/node:$PATH"
export PATH

# add <folder>: the tool's packages in it, with no script run. ESLint has a lock; the other two have
# none yet, so their version is exact and no package newer than the date is taken.
add() {
  case "$name" in
    eslint)
      cp "$root/tools/eslint/package.json" "$root/tools/eslint/package-lock.json" "$1/" || die "no lock"
      (cd "$1" && npm ci --ignore-scripts --no-audit --no-fund --registry=https://registry.npmjs.org/) || die "npm ci in $1"
      ;;
    *)
      printf '{"name":"trial","version":"0.0.0","private":true}\n' > "$1/package.json"
      (cd "$1" && npm install --ignore-scripts --no-audit --no-fund --save-exact --before=2026-12-15 --registry=https://registry.npmjs.org/ "$package@$version") || die "npm install in $1"
      ;;
  esac
}
case "$name" in
  eslint)
    version=10.16.0 config=eslint.config.mjs fixture=""
    cp "$bundle/testdata/record/eslint.config.mjs" "$work/" || die "no config"
    ;;
  tsc)
    package=typescript version=6.0.3 config=tsconfig.json fixture=a.ts
    printf '{"compilerOptions":{"strict":true,"noEmit":true},"files":["a.ts"]}\n' > "$work/$config"
    printf 'export const a: number = 1;\n' > "$work/$fixture"
    ;;
  dependency-cruiser)
    package=dependency-cruiser version=18.9.0 config=.dependency-cruiser.json fixture=a.js
    printf '{"forbidden":[{"name":"no-circular","severity":"error","from":{},"to":{"circular":true}}]}\n' > "$work/$config"
    printf 'export const a = 1;\n' > "$work/$fixture"
    ;;
  *) die "no such tool: $name" ;;
esac
add "$tool"
program="$tool/node_modules/.bin/$name"
[ -e "$program" ] || die "no program $program"
(cd "$work" && git init -q) || die "git init"
add "$work"

log="$tmp/tool-stderr.log"
: > "$log"
if [ "$(uname -s)" != Linux ]; then
  script="$(readlink -f "$program")"
  cp "$script" "$tmp/script" || die "no script"
  {
    head -n 1 "$tmp/script"
    printf 'const __fs = process.getBuiltinModule("fs");\n'
    printf 'const __keep = (t) => { try { __fs.appendFileSync("%s", t); } catch {} };\n' "$log"
    printf 'const __write = process.stderr.write.bind(process.stderr);\n'
    printf 'process.stderr.write = (c, ...rest) => { __keep(c); return __write(c, ...rest); };\n'
    printf 'process.on("uncaughtExceptionMonitor", (e) => __keep(String(e && e.stack) + "\\n"));\n'
    printf 'process.on("exit", (c) => __keep("record-stderr: the tool exited " + c + ", argv " + JSON.stringify(process.argv.slice(2)) + "\\n"));\n'
    tail -n +2 "$tmp/script"
  } > "$script"
fi

commit="$(sh gate/read-pins.sh GRAGAS_PIN)" || die "no pin"
env GOWORK=off GOFLAGS=-mod=mod GOPRIVATE=github.com/birdtable GOBIN="$bin" go install "github.com/birdtable/gragas/cmd/gragas@$commit" || die "gragas build"
git_path="$(readlink -f "$(command -v git)")"
printf 'version: 1\nprograms:\n  git: "%s"\nsandbox: netblock\ntool-paths:\n  "%s":\n    "%s@%s": "%s"\n' \
  "$git_path" "$work" "$name" "$version" "$program" > "$work/settings.yaml"
export GRAGAS_CONFIG="$work/settings.yaml" XDG_STATE_HOME="$state"
export GIT_AUTHOR_NAME=plugin-record GIT_AUTHOR_EMAIL=plugin-record@users.noreply.github.com
export GIT_COMMITTER_NAME=plugin-record GIT_COMMITTER_EMAIL=plugin-record@users.noreply.github.com
cd "$work" || exit 1
env XDG_STATE_HOME="$state" "$bin/gragas" plugin add "$bundle" --apply || die "plugin add"
env XDG_STATE_HOME="$state" "$bin/gragas" plugin approve "$name@3.0.0" > "$tmp/shown" 2>&1
digest="$(sed -n -E 's/.*--digest (sha256:[0-9a-f]{64}) --apply.*/\1/p' "$tmp/shown" | head -n 1)"
[ -n "$digest" ] || die "no digest"
env XDG_STATE_HOME="$state" "$bin/gragas" plugin approve "$name@3.0.0" --digest "$digest" --apply || die "plugin approve"

set -- plugin record "$bundle" --op entries --case 100 --config "$config"
[ -z "$fixture" ] || set -- "$@" --fixture "$fixture"
if [ "$(uname -s)" = Linux ]; then
  strace -f -s 4000 -e trace=execve,write,writev -o "$tmp/trace" env XDG_STATE_HOME="$state" "$bin/gragas" "$@" --apply
  rc=$?
  # The writes to stderr of every process that was started as node, gragas's own refusal aside.
  awk -v log="$log" '
    / execve\("[^"]*\/node"/ { node[$1] = 1; print > log; next }
    node[$1] && /(write|writev)\(2,/ { print > log }
  ' "$tmp/trace"
else
  env XDG_STATE_HOME="$state" "$bin/gragas" "$@" --apply
  rc=$?
fi
echo "record-stderr: $name: the record: exit $rc"
echo "record-stderr: $name: what the tool wrote to stderr:"
head -c 20000 "$log"
exit "$rc"
