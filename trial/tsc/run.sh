#!/usr/bin/env bash
# The runs the tsc plugin plans, with the arguments of its stored answers, on the pinned TypeScript. Each output is
# printed as one line, "REC <name> <exit> <the output as a JSON string>". The job is red if a part is not as wanted.
set -euo pipefail
if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
	echo "trial: refused: this runs on a GitHub-hosted runner alone" >&2
	exit 2
fi

cases=${GITHUB_WORKSPACE:?}/plugins/tsc/5.0.3/testdata/cases
fixtures=${GITHUB_WORKSPACE:?}/plugins/tsc/5.0.3/testdata/fixtures
work=$(mktemp -d "${RUNNER_TEMP:?}/tsc.XXXXXX")
v=${TYPESCRIPT_VERSION:?}

faults=()
fault() {
	echo "::error::$*"
	faults+=("$*")
}

# No install script runs, and no package under 7 days old is taken.
mkdir -p "$work/tool"
printf '{"name": "tools", "private": true}\n' >"$work/tool/package.json"
before=$(date -u -d '7 days ago' +%Y-%m-%dT%H:%M:%SZ)
npm install --prefix "$work/tool" --save-exact --ignore-scripts --before="$before" --no-audit --no-fund \
	--registry=https://registry.npmjs.org/ "typescript@$v"
tsc=$work/tool/node_modules/.bin/tsc
"$tsc" --version

# tsc_in <folder> <argument>...: runs tsc in the folder; sets out (the scratch folder written /scratch, and no line of
# an installed package) and code.
tsc_in() {
	local dir=$1
	shift
	code=0
	out=$(cd "$dir" && "$tsc" "$@") || code=$?
	out=${out//"$dir"//scratch}
	out=$(grep -v /node_modules/ <<<"$out" || true)
}

rec() {
	printf 'REC %s-%s %s %s\n' "$v" "$1" "$code" "$(jq -Rsc . <<<"$out")"
}

# argv <folder> <case> <step>: the arguments of that step of the case's stored answer, into args.
argv() {
	mapfile -t args < <(jq -r --arg s "$1" ".ok.steps[$3].run.argv[] | gsub(\"[{]scratch[}]\"; \$s)" "$cases/$2/response.json")
	((${#args[@]})) || fault "case $2 has no step $3"
}

# placed <folder>: the files the first step of the plan places.
placed() {
	local name
	for name in gragas-showconfig.json gragas-showconfig.ts; do
		jq -j --arg n "$name" '.ok.steps[0].run.place[] | select(.path == $n) | .data.text' \
			"$cases/38-plan-of-7/response.json" >"$1/$name"
	done
}

# read_config <name> <folder>: both runs of the config read.
read_config() {
	local step
	for step in 0 1; do
		argv "$2" 38-plan-of-7 "$step"
		tsc_in "$2" "${args[@]}"
		rec "$1-$step"
	done
}

# The config of case 39 with its base.
s=$work/good
mkdir -p "$s"
jq -j '.body.config[0].data.text' "$cases/39-entries-of-7/request.json" >"$s/tsconfig.json"
jq -j '.body.have[0].files[0].data.text' "$cases/39-entries-of-7/request.json" >"$s/base.json"
placed "$s"
read_config good "$s"

# The config of case 40, whose base is gone.
s=$work/gone
mkdir -p "$s"
jq -j '.body.config[0].data.text' "$cases/40-entries-of-7-refused/request.json" >"$s/tsconfig.json"
placed "$s"
read_config gone "$s"

# The findings run over the fixture that holds one finding, by the arguments of case 2's plan.
s=$work/findings
mkdir -p "$s"
cp -R "$fixtures/bad" "$s/bad"
argv "$s" 2-plan 0
tsc_in "$s" "${args[@]}"
rec findings
[[ $out == *TS2322* ]] || fault "the findings run says no TS2322"

# A config, and a base, whose generateTrace leads out of the scratch folder: no run may write there. At 7 the check
# run without the flag does write there, which shows that this part can fail.
for where in own base; do
	p=$work/trace-$where
	s=$p/scratch
	mkdir -p "$s/src" "$s/bad/src"
	printf 'export const a = 1;\n' >"$s/src/a.ts"
	printf 'export const a = 1;\n' >"$s/bad/src/a.ts"
	for dir in "$s" "$s/bad"; do
		out_of=../outside
		[ "$dir" = "$s" ] || out_of=../../outside
		if [ "$where" = own ]; then
			printf '{"compilerOptions": {"generateTrace": "%s"}, "include": ["src"]}\n' "$out_of" >"$dir/tsconfig.json"
		else
			printf '{"compilerOptions": {"generateTrace": "%s"}}\n' "$out_of" >"$dir/base.json"
			printf '{"extends": "./base.json", "include": ["src"]}\n' >"$dir/tsconfig.json"
		fi
	done
	placed "$s"
	read_config "trace-$where" "$s"
	argv "$s" 2-plan 0
	tsc_in "$s" "${args[@]}"
	rec "trace-$where-findings"
	if [ -e "$p/outside" ]; then
		fault "a planned run wrote the trace of the $where config"
	else
		echo "TRIAL $v: no file outside after the planned runs ($where)"
	fi
	if [[ $v == 7.* ]]; then
		argv "$s" 38-plan-of-7 1
		tsc_in "$s" "${args[@]:0:${#args[@]}-2}"
		if [ -e "$p/outside" ]; then
			echo "TRIAL $v: without --generateTrace null the check writes outside ($where)"
		else
			fault "the check without --generateTrace null wrote nothing, so this part shows nothing ($where)"
		fi
	fi
done

# Each value build refuses at 7 is one tsc 7 fails on.
s=$work/values
mkdir -p "$s"
printf 'export {}\n' >"$s/a.ts"
for pair in '"target": "es3"' '"target": "ES5"' '"module": "none"' '"module": "amd"' '"module": "system"' '"module": "umd"' \
	'"moduleResolution": "classic"' '"moduleResolution": "node"' '"moduleResolution": "node10"' '"alwaysStrict": false' \
	'"esModuleInterop": false' '"allowSyntheticDefaultImports": false'; do
	printf '{"compilerOptions": {%s}, "files": ["a.ts"]}\n' "$pair" >"$s/tsconfig.json"
	tsc_in "$s" -p . --noEmit --pretty false
	echo "TRIAL $v value {$pair}: exit $code, $(head -n 1 <<<"$out")"
	if [[ $v == 7.* ]] && ((code == 0)); then
		fault "tsc $v takes {$pair}"
	fi
done

if ((${#faults[@]})); then
	printf 'TRIAL fault: %s\n' "${faults[@]}"
	exit 1
fi
echo "TRIAL no fault"
