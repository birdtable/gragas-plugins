#!/usr/bin/env bash
# A trial that is never merged: a made project on the rulebook's React sample, with an ESLint config of about
# 89 KB that takes in 11 files of about 104 KB, checked by gragas with the eslint plugin of this commit. It writes
# the time and the most memory of every large plugin call, and is red past 15 s or 128 MiB.
# It approves plugins, so it refuses any machine but a GitHub-hosted runner.
if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
	echo "weight: refused: this approves plugins, so it runs on a GitHub-hosted runner alone" >&2
	exit 2
fi
set -euo pipefail
: "${RULEBOOK_COMMIT:?}" "${GRAGAS_COMMIT:?}" "${GITHUB_SHA:?}"

root=$PWD
here=$root/trial/weight
log=$root/.weight/real.log
mkdir -p "$root/.weight"
work=$(mktemp -d "${RUNNER_TEMP:?}/weight.XXXXXX")
git clone -q --no-checkout https://github.com/birdtable/rulebook "$work/rulebook"
git -C "$work/rulebook" checkout -q --detach "$RULEBOOK_COMMIT"

# The plugin of this commit takes the place of the locked one, by gragas itself, so that the lock, the folder
# and the pin name one digest. The upgrade writes who made the change, so the runner's settings name git.
GOBIN=$work/bin go install "github.com/birdtable/gragas/cmd/gragas@$GRAGAS_COMMIT"
mkdir -p "$HOME/.config/gragas"
jq -n --arg git "$(command -v git)" '{version: 1, programs: {git: $git}}' >"$HOME/.config/gragas/settings.json"
(umask 022 && cd "$work/rulebook" && "$work/bin/gragas" plugin upgrade "$root/plugins" eslint@5.2.2 --apply)
digest=$(jq -r '.plugins[] | select(.name == "eslint") | .digest' "$work/rulebook/plugins/lock.json")
[[ $digest =~ ^sha256:[0-9a-f]{64}$ ]] || { echo "::error::no one digest of the plugin: $digest"; exit 1; }

sed -i -E "s#^gragas: \{commit: [0-9a-f]{40}\}\$#gragas: {commit: $GRAGAS_COMMIT}#" "$work/rulebook/tools.yaml"
sed -i -E "s#^  eslint@5\.2\.0: \{.*\}\$#  eslint@5.2.2: {tag: eslint/v5.2.2, object: untagged, commit: $GITHUB_SHA, digest: \"$digest\"}#" "$work/rulebook/tools.yaml"
grep -F "gragas: {commit: $GRAGAS_COMMIT}" "$work/rulebook/tools.yaml"
grep -F "eslint@5.2.2: " "$work/rulebook/tools.yaml"
# The rulebook's own self-test names the version and the sum of its two files.
two=sha256:e51a12de3f913bb2e0d75569432b08003bea69eaa8d6213d519aaa326d8777bd
sed -i -E "s#^eslint@5\.2\.0 sha256:[0-9a-f]{64}\$#eslint@5.2.2 $two#" "$work/rulebook/.github/ci/release-checks-test.sh"
grep -F "eslint@5.2.2 $two" "$work/rulebook/.github/ci/release-checks-test.sh"

cat >"$work/rulebook/.github/ci/trial-weight.sh" <<'TRIAL'
set -euo pipefail
. .github/ci/gragas-tries-lib.sh
guard trial-weight.sh
. .github/ci/gragas-project.sh
. .github/ci/samples-lib.sh
work=$(mktemp -d "${RUNNER_TEMP:?}/samples.XXXXXX")
root=$PWD
: >"$work/steps"
: >"$work/got"
. .github/ci/pins.sh
pinned_node "$work"
samples_setup
every_place=1
locked="$locked dependency-cruiser spectral html-validate stylelint"
more_programs

sample project-a ts agents,arch,code,docs,gates,react,supply,tests,ts,web web-app react-web
# The made project names layers, so it installs the resolver by the ESLint page's own line.
layers=$(bash .github/ci/eslint-page.sh layers npm)
(cd "$work/project-a" && $layers --ignore-scripts --no-audit --no-fund)
node "$TRIAL/made-config.mjs" "$work/project-a" 0
node "$TRIAL/parts.mjs" "$work/project-a"
committed "$work/project-a" project-a
judged "$work/project-a" golangci-lint
echo "=== check ended $code in ${took} ms"
sed -n -E "s#^(entries-(parts|call|twice): )#\1#p" "$work/check.err" | tee -a "$MEASURED"
jq -c '.not_checked[] | select(.tool == "eslint")' "$work/check.json" | sed "s#^#eslint-not-checked: #" | tee -a "$MEASURED"
echo judged >>"$MEASURED"
TRIAL

# The rulebook's release script refuses a tree with open changes; this commit stays on the runner.
git -C "$work/rulebook" add -f plugins tools.yaml .github/ci/trial-weight.sh .github/ci/release-checks-test.sh
git -C "$work/rulebook" -c user.name=trial -c user.email=trial@invalid commit -q -m 'trial: on the runner alone'

export TRIAL=$here MEASURED=$work/measured
: >"$MEASURED"
code=0
(cd "$work/rulebook" && timeout 45m bash .github/ci/trial-weight.sh) >"$log" 2>&1 || code=$?
cat "$log"
echo "================ the trial ended $code"
cat "$MEASURED"

grep -q '^judged$' "$MEASURED" || { echo "::error::the project was not checked"; exit 1; }
if grep -q '^eslint-not-checked: ' "$MEASURED"; then
	echo "::error::eslint did not check the project"
	code=1
fi
# An entries request has a line of its parts, with its size; every other large call is of the plan or the rest.
# Other tools send large entries requests too, so the one that has to be there is the one of this config: its
# first config is the made one and what it has holds the 11 files. Its size is said beside the cap of a request.
awk '
	/^entries-parts: / {
		split($2, r, "="); config = 0; have = 0
		for (i = 3; i <= NF; i++) {
			split($i, f, "=")
			if (f[1] == "config[0]") config = f[2]
			if (f[1] == "have") have = f[2]
		}
		entries[r[2]] = 1
		if (config >= 89000 && have >= 104390) ours[r[2]] = 1
	}
	/^entries-call: / {
		split($2, r, "="); split($3, m, "="); split($4, p, "="); split($5, f, "=")
		n++; size[n] = r[2]; ms[n] = m[2]; peak[n] = p[2]; refused[n] = f[2]
	}
	END {
		for (i = 1; i <= n; i++) {
			kind = size[i] in ours ? "eslint" : size[i] in entries ? "entries" : "other"
			if (kind == "eslint") printf "eslint-entries: request=%d cap=458752\n", size[i]
			printf "%-8s request=%d ms=%d peak=%.1fMiB refused=%d\n", kind, size[i], ms[i], peak[i] / 1048576, refused[i]
			count[kind]++
			if (ms[i] > 15000 || peak[i] > 134217728 || refused[i] > 0) over++
		}
		printf "calls: eslint=%d entries=%d other=%d over=%d\n", count["eslint"], count["entries"], count["other"], over
		exit !(count["eslint"] >= 1 && count["other"] >= 3 && over == 0)
	}
' "$MEASURED" || { echo "::error::a call is over 15 s or 128 MiB, or a round or the entries call of this config is missing"; code=1; }
exit "$code"
