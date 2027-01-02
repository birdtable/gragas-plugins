#!/usr/bin/env bash
# The script and config the plugin places, run in made-up projects with the real Prettier. Every case is run and
# judged, and the job is red if one is not as wanted.
set -euo pipefail
. "${GITHUB_WORKSPACE:?}/trial/prettier/common.sh"

cases=$root/plugins/prettier/4.0.0/testdata/cases
at=.gragas/presets/prettier
line=(node "$at/run.mjs" --config "$at/prettier.json")

install_prettier "$work/tool"
node --version
node "$work/tool/node_modules/prettier/bin/prettier.cjs" --version

# put <path> <text>...: a file of the project, one line per argument after the path.
put() {
	mkdir -p "$(dirname "$p/$1")"
	local f=$p/$1
	shift
	printf '%s\n' "$@" >"$f"
}

# project <name> <build case>: an npm project with the placed files of that stored build answer, Prettier installed.
project() {
	p=$work/$1
	mkdir -p "$p/$at"
	local name
	for name in run.mjs prettier.json; do
		jq -j --arg n "$name" '.ok.files[] | select(.path == $n) | .text' "$cases/$2/response.json" >"$p/$at/$name"
		[ -s "$p/$at/$name" ] || fail "the stored build answer $2 holds no $name"
	done
	cp -R "$work/tool/node_modules" "$p/node_modules"
	put .gitignore node_modules
	put package.json '{' '  "name": "made-up",' '  "private": true' '}'
}

# run <case> <green|red> <words the output holds or ""> [command]...: the command, by default the run line.
run() {
	local name=$1 want=$2 words=$3 code=0 got=green
	shift 3
	[ $# -gt 0 ] || set -- "${line[@]}"
	(cd "$p" && "$@") >"$work/$name.log" 2>&1 || code=$?
	[ "$code" = 0 ] || got=red
	echo "== $name: exit $code"
	cat "$work/$name.log"
	[ "$got" = "$want" ] || fault "$name: $got, wanted $want"
	[ -z "$words" ] || grep -qF -- "$words" "$work/$name.log" || fault "$name: the output does not say: $words"
}

# The project's tabWidth 4, with the files gragas places beside it, which Prettier would not write so.
project good 31-build
put src/add.ts 'export function add(first: number, second: number): number {' '    return first + second;' '}'
put data.json '{' '  "a": 1' '}'
put .gragas/presets/other/made.json '{"written":"by gragas",   "not":"by prettier"}'
run good green "All matched files use Prettier code style!"
# The case is vacuous unless Prettier itself would call gragas's files.
run good-guard red ".gragas/presets/other/made.json" \
	node node_modules/prettier/bin/prettier.cjs --check --config "$at/prettier.json" .gragas/presets/other/made.json

put src/bad.ts 'export const  bad = 1'
run bad red "src/bad.ts"
run bad-perf-repeat red "src/bad.ts" env PRETTIER_PERF_REPEAT=1 "${line[@]}"
run bad-experimental-cli red "src/bad.ts" env PRETTIER_EXPERIMENTAL_CLI=1 "${line[@]}"
put .prettierignore src/bad.ts
run bad-prettierignore red "src/bad.ts"

refused="the words are --config and the prettier.json beside this script"
run no-word red "$refused" node "$at/run.mjs"
run another-word red "$refused" node "$at/run.mjs" --check "$at/prettier.json"
run third-word red "$refused" "${line[@]}" --write
run another-path red "$refused" node "$at/run.mjs" --config package.json

project unparsed 31-build
put src/broken.ts 'export const = '
run unparsed red "src/broken.ts"

project uninstalled 31-build
rm -rf "$p/node_modules"
put src/a.ts 'export const a = 1;'
run uninstalled red "prettier is not installed"

# What git ignores is not looked at. A tracked file .gitignore names is not either: a known gap.
project ignored 31-build
put .gitignore node_modules dist kept.ts
put dist/out.ts 'export const  out = 1'
put kept.ts 'export const  kept = 1'
git -C "$p" init -q
git -C "$p" add -f kept.ts
run ignored green ""

# The options most projects share, moved into project.json with the slashes gone: what the old config wrote is
# green under the placed one. The sample is made up.
project moved 33-build
put prettier.config.js 'export default {' '    tabWidth: 4,' '    printWidth: 100,' '    semi: false,' \
	"    singleQuote: true," '    overrides: [' "        { files: '**/*.json', options: { tabWidth: 2 } }," \
	"        { files: ['**/*.yml', '**/*.yaml'], options: { tabWidth: 2 } }," '    ],' '}'
put src/deep/handler.ts 'export async function handler(event: { id: string; names: string[] }): Promise<{ statusCode: number; body: string }> {' \
	'  const found = event.names.filter((name) => name.startsWith("a")).map((name) => { return { name, id: event.id }; });' \
	'  return { statusCode: 200, body: JSON.stringify(found) };' '}'
put conf/deep/settings.json '{"first":{"second":["one","two","three"]},"third":true,"fourth":"a rather long value that will not fit on one line of one hundred"}'
put conf/deep/jobs.yml 'jobs:' '      build:' '            steps: [one,   two]'
put conf/other.yaml 'a:' '        b: "c"'
put README.md '# Made up' '' '*   one' '*   two'
run moved-unwritten red "src/deep/handler.ts"
run moved-write green "" node node_modules/prettier/bin/prettier.cjs --write . '!.gragas'
rm "$p/prettier.config.js"
run moved green "All matched files use Prettier code style!"

finish
