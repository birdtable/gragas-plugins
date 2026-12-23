#!/bin/sh
# A one-off reading: how each tool writes the path of a file one folder down in its raw report. Each line it
# prints is "<tool>: <path as the report holds it>". It loads no plugin and no bundle. From the repository's root,
# after `sh gate/ci-prepare.sh golangci-lint ast-grep`.
set -eu
# Git Bash rewrites an argument that looks like a path before a Windows program sees it.
export MSYS_NO_PATHCONV=1 MSYS2_ARG_CONV_EXCL='*'
root=$(pwd)
work=$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/finding-paths.XXXXXX")
failed=0

# say <tool> <exit> <paths>: the paths, or, where the report held none, the exit code and what the tool said.
say() {
	if [ -z "$3" ]; then
		echo "$1: no path read, exit $2"
		cat "$work/$1.err" "$work/$1.out" 2>/dev/null | head -20
		failed=1
		return
	fi
	printf '%s\n' "$3" | tr -d '\r' | sed "s/^/$1: /"
}

# npm_of <tool> <folder of the lock>: the locked packages, in a folder of their own that is the project.
npm_of() {
	mkdir -p "$work/$1/svc"
	cp "$root/tools/$2/package.json" "$root/tools/$2/package-lock.json" "$work/$1/"
	(cd "$work/$1" && npm ci --ignore-scripts --no-audit --no-fund >/dev/null)
}

mkdir -p "$work/golangci-lint/svc"
cd "$work/golangci-lint"
printf 'module example.test/p\n\ngo 1.22\n' >go.mod
printf 'version: "2"\nrun:\n  relative-path-mode: wd\n' >config.yml
printf 'package svc\n\nfunc unused() {}\n' >svc/a.go
code=0
"$root/.tools/bin/golangci-lint" run -c config.yml --show-stats=false --output.sarif.path stdout svc/a.go \
	>"$work/golangci-lint.out" 2>"$work/golangci-lint.err" || code=$?
say golangci-lint "$code" "$(jq -r '.runs[].results[].locations[].physicalLocation.artifactLocation.uri' "$work/golangci-lint.out" || true)"

mkdir -p "$work/ast-grep/svc"
cd "$work/ast-grep"
printf 'id: t\nlanguage: javascript\nseverity: warning\nmessage: t\nrule:\n  pattern: var $A = $B\n' >rule.yml
printf 'var a = 1;\n' >svc/a.js
code=0
"$root/.tools/bin/ast-grep" scan --json=compact --rule rule.yml svc/a.js \
	>"$work/ast-grep.out" 2>"$work/ast-grep.err" || code=$?
say ast-grep "$code" "$(jq -r '.[].file' "$work/ast-grep.out" || true)"

npm_of tsc eslint
cd "$work/tsc"
printf '{"compilerOptions":{"strict":true,"types":[]},"files":["svc/a.ts"]}\n' >tsconfig.json
printf 'const a: number = "a";\nexport { a };\n' >svc/a.ts
code=0
node node_modules/typescript/bin/tsc -p tsconfig.json --pretty false --noEmit \
	>"$work/tsc.out" 2>"$work/tsc.err" || code=$?
say tsc "$code" "$(sed -n 's/([0-9]*,[0-9]*): error TS.*$//p' "$work/tsc.out")"

npm_of markdownlint markdownlint-cli2
cd "$work/markdownlint"
printf '{"outputFormatters":[["markdownlint-cli2-formatter-json"]]}\n' >run.gragas.markdownlint-cli2.jsonc
printf '#a\n' >svc/a.md
here=$(pwd -W 2>/dev/null || pwd)
code=0
node node_modules/markdownlint-cli2/markdownlint-cli2-bin.mjs --config "$here/run.gragas.markdownlint-cli2.jsonc" \
	--no-globs :svc/a.md >"$work/markdownlint.out" 2>"$work/markdownlint.err" || code=$?
say markdownlint "$code" "$(jq -r '.[].fileName' markdownlint-cli2-results.json || true)"

exit "$failed"
