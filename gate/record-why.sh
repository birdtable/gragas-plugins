#!/bin/sh
# sh gate/record-why.sh, on a trial branch alone and never landed: why does ESLint's config print fail in
# the record job? It builds the gragas of gate/pins.conf, installs ESLint from tools/eslint's lock, and
# records case 100 behind gragas's sandbox: with node alone, with no OpenSSL config on the machine, as
# the plugin asks it, with the exit traced, and the same command line outside the sandbox. A step runs
# when the one before failed. Only the log comes out of it. It is for a runner that is thrown away
# after: it moves /etc/ssl/openssl.cnf.
set -u
root="$(pwd -P)"
tmp="$(mktemp -d)" || exit 1
tmp="$(cd "$tmp" && pwd -P)"
bin="$tmp/bin" work="$tmp/work" state="$tmp/state"
tool="$bin/npm" bundle="$root/plugins/eslint/3.0.0"
script="$tool/node_modules/eslint/bin/eslint.js"

die() { echo "record-why: setup: $*" >&2; exit 1; }
# strace before the umask below, so the system's own files keep their modes.
sudo apt-get update -qq && sudo apt-get install -y -qq strace > /dev/null || die "strace could not be installed"

umask 077
mkdir -p "$bin/node" "$tool" "$work" "$state" || exit 1
lock() {
  cp "$root/tools/eslint/package.json" "$root/tools/eslint/package-lock.json" "$1/" || die "no lock"
  (cd "$1" && npm ci --ignore-scripts --no-audit --no-fund --registry=https://registry.npmjs.org/) || die "npm ci in $1"
}
lock "$tool"
cp "$(readlink -f "$(command -v node)")" "$bin/node/node" || die "no node"
chmod 700 "$bin/node/node"
PATH="$bin/node:$PATH"
export PATH

cp "$bundle/testdata/record/eslint.config.mjs" "$work/" || die "no config"
(cd "$work" && git init -q) || die "git init"
lock "$work"

echo "=== versions"
command -v node
node --version
node "$script" --version
uname -r
ls -l /etc/ssl/openssl.cnf

commit="$(sh gate/read-pins.sh GRAGAS_PIN)" || die "no pin"
env GOWORK=off GOFLAGS=-mod=mod GOPRIVATE=github.com/birdtable GOBIN="$bin" go install "github.com/birdtable/gragas/cmd/gragas@$commit" || die "gragas build"
git_path="$(readlink -f "$(command -v git)")"
printf 'version: 1\nprograms:\n  git: "%s"\nsandbox: netblock\ntool-paths:\n  "%s":\n    "eslint@10.16.0": "%s"\n' \
  "$git_path" "$work" "$tool/node_modules/.bin/eslint" > "$work/settings.yaml"
export GRAGAS_CONFIG="$work/settings.yaml" XDG_STATE_HOME="$state"
export GIT_AUTHOR_NAME=plugin-record GIT_AUTHOR_EMAIL=plugin-record@users.noreply.github.com
export GIT_COMMITTER_NAME=plugin-record GIT_COMMITTER_EMAIL=plugin-record@users.noreply.github.com
cd "$work" || exit 1
"$bin/gragas" plugin add "$bundle" --apply || die "plugin add"
"$bin/gragas" plugin approve eslint@3.0.0 > "$tmp/shown" 2>&1
digest="$(sed -n -E 's/.*--digest (sha256:[0-9a-f]{64}) --apply.*/\1/p' "$tmp/shown" | head -n 1)"
[ -n "$digest" ] || die "no digest"
"$bin/gragas" plugin approve eslint@3.0.0 --digest "$digest" --apply || die "plugin approve"

# traced <trace>: the record under strace.
traced() {
  strace -f -v -s 65536 -e trace=%file,%network,%process,write,writev -o "$1" \
    "$bin/gragas" plugin record "$bundle" --op entries --case 100 --config eslint.config.mjs --apply
  echo "record-why: the record: exit $?"
}
read_trace() { node "$root/gate/record-why.mjs" "$1" "$2" "$work" "$bundle/testdata/record/eslint.config.mjs"; }
cp "$script" "$tmp/eslint.js" || die "no eslint"

echo "=== a: behind the sandbox, node with no ESLint in it (the same line, the script only prints 1)"
printf '#!/usr/bin/env node\nconsole.log(1);\n' > "$script"
traced "$tmp/trace-a"
read_trace behind "$tmp/trace-a"

# gragas builds the run's environment itself, so no OPENSSL_CONF can be added from here: the file is moved
# aside, which leaves node's built-in default naming a file that is not there.
echo "=== b: behind the sandbox, node alone and then ESLint, with no OpenSSL config on the machine"
sudo mv /etc/ssl/openssl.cnf /etc/ssl/openssl.cnf.aside
traced "$tmp/trace-b1"
read_trace behind "$tmp/trace-b1"
cp "$tmp/eslint.js" "$script"
traced "$tmp/trace-b2"
read_trace behind "$tmp/trace-b2"
read_trace denied "$tmp/trace-b2"
sudo mv /etc/ssl/openssl.cnf.aside /etc/ssl/openssl.cnf

echo "=== 1 and 3: as the plugin asks it: the command line, and the print behind the sandbox"
traced "$tmp/trace"
read_trace behind "$tmp/trace"
echo "=== 2: the same line outside the sandbox"
read_trace replay "$tmp/trace"
echo "=== 4: behind the sandbox, the calls that failed"
read_trace denied "$tmp/trace"

echo "=== 5: behind the sandbox, warnings and the exit traced"
# gragas gives node no option, so the script itself does what --trace-warnings and --trace-exit do.
{
  head -n 1 "$tmp/eslint.js"
  echo 'process.traceProcessWarnings = true;'
  echo 'process.on("exit", (c) => require("fs").writeSync(2, "record-why: exit " + c + "\\n" + new Error().stack + "\\n"));'
  echo 'const stop = process.exit.bind(process); process.exit = (c) => { require("fs").writeSync(2, "record-why: process.exit(" + c + ")\\n" + new Error().stack + "\\n"); stop(c); };'
  tail -n +2 "$tmp/eslint.js"
} > "$script"
traced "$tmp/trace5"
read_trace behind "$tmp/trace5"

echo "=== the record without strace, since strace itself can change what the sandbox does"
cp "$tmp/eslint.js" "$script"
"$bin/gragas" plugin record "$bundle" --op entries --case 100 --config eslint.config.mjs --apply
echo "record-why: the record: exit $?"
