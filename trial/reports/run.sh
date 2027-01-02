# A trial, never merged: each example policy's built script over a report a real runner wrote.
set -u
root=$PWD
# Windows' own temporary folder is named with a short "RUNNER~1", and Playwright then loads itself twice.
tmp=${RUNNER_TEMP:-/tmp}
command -v cygpath >/dev/null && tmp=$(cygpath -u "$tmp")
work=$(mktemp -d "$tmp/words.XXXXXX")
built=$(mktemp -d)
# Outside the projects: a log written there would be a file newer than the report.
logs=$(mktemp -d)
out=$built
command -v cygpath >/dev/null && out=$(cygpath -m "$built")
(cd plugins/conftest && TRIAL_OUT="$out" GOWORK=off go test -count=1 -v -run '^TestTrialWritesTheReportPolicies$' .) || exit 1
(cd "$work" && npm install --no-audit --no-fund vitest@5.1.2 @playwright/test@1.66.1 >/dev/null) || exit 1
PATH=$work/node_modules/.bin:$PATH
node --version
lychee --version
bad=0

# A case whose setting up failed says so, and doesn't pass by saying nothing.
name= judged=1
unjudged() {
	[ "$judged" = 1 ] || { echo "TRIAL $name NOT: never judged"; bad=1; }
}

# start <case> <policy>: a fresh project holding the built files, in git.
start() {
	unjudged
	judged=0
	name=$1
	mkdir -p "$work/$name/.gragas/presets/conftest" "$work/$name/reports"
	cd "$work/$name" || exit 1
	cp "$built/$2"/* .gragas/presets/conftest/
	echo '{}' >package.json
	printf 'node_modules\ntest-results\nreports\n' >.gitignore
	git init -q
}

# sums: the names and sums of the project's own files, git's and pnpm's folders apart.
sums() {
	find . \( -name .git -o -name node_modules \) -prune -o -print | LC_ALL=C sort | while IFS= read -r p; do
		if [ -f "$p" ]; then printf '%s %s\n' "$(cksum <"$p")" "$p"; else printf 'entry %s\n' "$p"; fi
	done
}

# gate <green|red> [words the output holds]
gate() {
	judged=1
	git add -A
	sh -c "$line" >"$logs/line.log" 2>&1
	echo "the line ended $?"
	before=$(sums)
	sh .gragas/presets/conftest/run.sh >"$logs/gate.log" 2>&1
	code=$?
	if [ "$before" != "$(sums)" ]; then
		echo "TRIAL $name NOT: the run changed the project's files"
		diff <(echo "$before") <(sums)
		bad=1
	fi
	got=green
	[ "$code" = 0 ] || got=red
	if [ "$got" = "$1" ] && grep -q -F -- "${2:-}" "$logs/gate.log"; then
		echo "TRIAL $name ok: $got"
	else
		echo "TRIAL $name NOT: $got ($code), wanted $1 ${2:-}"
		cat "$logs/line.log"
		cat reports/* 2>/dev/null
		bad=1
	fi
	# Why a Playwright case is red has to be read from its report: the policy's words are one for every cause.
	[ ! -f reports/playwright.json ] || grep -E '"(message|expected|skipped|unexpected|flaky)":' reports/playwright.json
	cat "$logs/gate.log"
	cd "$root" || exit 1
}

gotest() {
	printf 'module trial\n\ngo 1.27\n' >go.mod
	printf 'package trial\n\nimport "testing"\n\nfunc TestA(t *testing.T) {%s}\n' "$1" >a_test.go
}
line='go test -json ./... >reports/go.json'
start go-good tests_go && gotest '' && gate green
start go-skip tests_go && gotest ' t.Skip("no server") ' && gate red 'skipped: trial TestA'
start go-fail tests_go && gotest ' t.Fail() ' && gate red 'failed: trial TestA'
line='go test -json -run NoSuch ./... >reports/go.json'
start go-none tests_go && gotest '' && gate red 'no test ran'

line='vitest run --reporter=json --outputFile=reports/vitest.json'
vt() { printf "import { describe, expect, test } from 'vitest'\ntest('a', () => { expect(1).toBe(1) })\n%s\n" "$1" >a.test.js; }
start vitest-good tests_vitest && vt '' && gate green
start vitest-skip tests_vitest && vt "test.skip('b', () => {})" && gate red 'skipped'
start vitest-todo-suite tests_vitest && vt "describe.todo('later')" && gate red 'Vitest'

line='playwright test --reporter=json >reports/playwright.json'
pw() { printf "const { expect, test } = require('@playwright/test')\ntest('a', () => { expect(1).toBe(1) })\n%s\n" "$1" >a.spec.js; }
start playwright-good tests_playwright && pw '' && gate green
start playwright-skip tests_playwright && pw "test.skip('b', () => {})" && gate red 'Playwright'
line='playwright test --reporter=json --workers=1 --global-timeout=3000 >reports/playwright.json'
start playwright-timeout tests_playwright && pw "test('slow', async () => { await new Promise((r) => setTimeout(r, 20000)) })
test('after', () => {})" && gate red 'Playwright'

line='node --test --test-reporter=junit --test-reporter-destination=reports/node.xml'
nt() { printf "const { describe, test } = require('node:test')\n%s\n" "$1" >a.test.js; }
start node-good tests_node && nt "describe('d', () => { test('a', () => {}) })
test('b', () => {})" && gate green
start node-skip tests_node && nt "test('a', () => {})
test.skip('b', () => {})" && gate red 'skipped'
start node-todo tests_node && nt "test('a', () => {})
test.todo('b')" && gate red 'skipped'
start node-no-test tests_node && nt "test('a', () => {})" && echo '' >b.test.js && gate red 'reported no test'
start node-exits tests_node && nt "process.exit(0)
test('a', () => { throw new Error('x') })" && gate red 'reported no test'

line='lychee --offline --format json --output reports/lychee.json .'
start lychee-good links_lychee && echo '[a](b.md)' >a.md && echo b >b.md && gate green
start lychee-none links_lychee && echo 'no link' >a.md && gate red 'no link was looked at'
start lychee-broken links_lychee && echo '[a](gone.md)' >a.md && gate red 'a link failed'

line=true
start date-open exemption_dates && echo '[{"rule":"r","until":"2999-12-31"}]' >exemptions.json && gate green
start date-past exemption_dates && echo '[{"rule":"r","until":"2000-02-29"}]' >exemptions.json && gate red 'ended on 2000-02-29'
start date-past-no-rule exemption_dates && echo '[{"until":"2000-02-29"}]' >exemptions.json && gate red 'the exemption of ? ended on 2000-02-29'
start date-none exemption_dates && echo '[{"rule":"r","until":"2999-02-31"}]' >exemptions.json && gate red 'has no day'
start date-short-day exemption_dates && echo '[{"rule":"r","until":"2027-1-5"}]' >exemptions.json && gate red 'has no day'
start date-empty exemption_dates && echo '[{"rule":"r","until":""}]' >exemptions.json && gate red 'has no day'

# The last day of an exemption: today's holds, yesterday's has ended.
today=$(date -u +%Y-%m-%d)
yesterday=$(date -u -d yesterday +%Y-%m-%d 2>/dev/null || date -u -v-1d +%Y-%m-%d)
start date-last-day exemption_dates && echo "[{\"rule\":\"r\",\"until\":\"$today\"}]" >exemptions.json && gate green
start date-day-after exemption_dates && echo "[{\"rule\":\"r\",\"until\":\"$yesterday\"}]" >exemptions.json && gate red "ended on $yesterday"

# The script writes today's file itself, so what the policy says of no file, two and a wrong one is asked of Conftest.
dates() { # dates <name> <green|red> <today file>...
	name=$1 want=$2
	shift 2
	code=0
	said=$(conftest test --policy "$built/exemption_dates/exemption_dates.rego" --all-namespaces --combine "$work/dates/exemptions.json" "$@" 2>&1) || code=$?
	got=green
	[ "$code" = 0 ] || got=red
	words=
	[ "$want" = green ] || words="today's date is not there exactly once"
	if [ "$got" = "$want" ] && grep -q -F -- "$words" <<<"$said"; then
		echo "TRIAL $name ok: $got"
	else
		echo "TRIAL $name NOT: $got ($code), wanted $want"
		echo "$said"
		bad=1
	fi
}
mkdir -p "$work/dates/one" "$work/dates/two" "$work/dates/text"
echo '[{"rule":"r","until":"2999-12-31"}]' >"$work/dates/exemptions.json"
printf '{"today":"%s"}\n' "$today" >"$work/dates/one/today.json"
cp "$work/dates/one/today.json" "$work/dates/two/today.json"
echo '{"today":"tomorrow"}' >"$work/dates/text/today.json"
dates today-once green "$work/dates/one/today.json"
dates today-no-file red
dates today-two-files red "$work/dates/one/today.json" "$work/dates/two/today.json"
dates today-no-date red "$work/dates/text/today.json"

# A report cut off: by bytes, and for Go at a line's end.
cutoff() { echo "&& head -c 40 $1 >reports/part && mv reports/part $1"; }
line="go test -json ./... >reports/go.json && head -n 2 reports/go.json >reports/part && mv reports/part reports/go.json"
start go-cut-at-a-line tests_go && gotest '' && gate red 'the report is cut off'
line="vitest run --reporter=json --outputFile=reports/vitest.json $(cutoff reports/vitest.json)"
start vitest-cut tests_vitest && vt '' && gate red 'report-vitest.json'
line="playwright test --reporter=json >reports/playwright.json $(cutoff reports/playwright.json)"
start playwright-cut tests_playwright && pw '' && gate red 'report-playwright.json'
line="lychee --offline --format json --output reports/lychee.json . $(cutoff reports/lychee.json)"
start lychee-cut links_lychee && echo '[a](b.md)' >a.md && echo b >b.md && gate red 'report-lychee.json'

# A missing policy file, and a file with an exception added beside the rulebook's: both over a failing test.
line='go test -json ./... >reports/go.json'
start policy-missing tests_go && gotest ' t.Fail() ' && rm .gragas/presets/conftest/tests_go.rego && gate red 'tests_go.rego'
except() {
	printf 'package gragas.tests_go\n\nimport rego.v1\n\nexception contains rules if {\n\trules := [""]\n}\n' >.gragas/presets/conftest/zz_exception.rego
}
start policy-added-exception tests_go && gotest ' t.Fail() ' && except && gate red 'failed: trial TestA'
# The control: named to Conftest, the same file does silence the rule.
start exception-control tests_go && gotest ' t.Fail() ' && except &&
	sed 's,--policy \.gragas/presets/conftest/tests_go\.rego,& --policy .gragas/presets/conftest/zz_exception.rego,' .gragas/presets/conftest/run.sh >"$logs/control.sh" &&
	cp "$logs/control.sh" .gragas/presets/conftest/run.sh && grep -q zz_exception .gragas/presets/conftest/run.sh && gate green

# A project's own conftest.toml that would switch the rule off changes nothing.
switches() { printf 'no-fail = true\nnamespace = ["nothing"]\npolicy = "nowhere"\nignore = ".*"\n' >conftest.toml; }
start own-conftest-toml tests_go && gotest ' t.Fail() ' && switches && gate red 'failed: trial TestA'
# The control: Conftest alone reads that file, and ends green over a failure.
start own-conftest-toml-control tests_go && {
	bare() { conftest test --policy .gragas/presets/conftest/tests_go.rego --all-namespaces --combine package.json >/dev/null 2>&1; echo $?; }
	without=$(bare)
	# Conftest ends 1 over a named file that ignore matches, before no-fail is looked at: left out of the control.
	switches && grep -v '^ignore' conftest.toml >"$logs/control.toml" && cp "$logs/control.toml" conftest.toml
	with=$(bare)
	judged=1
	if [ "$without" = 1 ] && [ "$with" = 0 ]; then echo "TRIAL $name ok: 1 without the file, 0 with it"; else
		echo "TRIAL $name NOT: $without without the file, $with with it"
		bad=1
	fi
	cd "$root" || exit 1
}

# A project's own policy with an exception, in the folder Conftest reads by itself and named by its conftest.toml.
own() {
	mkdir -p policy
	printf 'package gragas.tests_go\n\nimport rego.v1\n\nexception contains rules if {\n\trules := [""]\n}\n' >policy/exception.rego
	printf 'policy = "policy"\n' >conftest.toml
}
start own-rego-exception tests_go && gotest ' t.Fail() ' && own && gate red 'failed: trial TestA'

# Variables that would switch the rule off. The control shows that Conftest reads them.
variables() {
	export CONFTEST_NO_FAIL=true CONFTEST_NAMESPACE=nothing CONFTEST_ALL_NAMESPACES=false CONFTEST_POLICY=nowhere CONFTEST_IGNORE='.*'
}
no_variables() { unset CONFTEST_NO_FAIL CONFTEST_NAMESPACE CONFTEST_ALL_NAMESPACES CONFTEST_POLICY CONFTEST_IGNORE; }
start own-variables tests_go && gotest ' t.Fail() ' && variables && gate red 'failed: trial TestA'
no_variables
start own-variables-control tests_go && {
	bare() { conftest test --policy .gragas/presets/conftest/tests_go.rego --all-namespaces --combine package.json >/dev/null 2>&1; echo $?; }
	without=$(bare)
	variables
	unset CONFTEST_IGNORE
	with=$(bare)
	no_variables
	judged=1
	if [ "$without" = 1 ] && [ "$with" = 0 ]; then echo "TRIAL $name ok: 1 without the variables, 0 with them"; else
		echo "TRIAL $name NOT: $without without the variables, $with with them"
		bad=1
	fi
	cd "$root" || exit 1
}

unjudged
exit "$bad"
