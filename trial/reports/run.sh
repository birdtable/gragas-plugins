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

# start <case> <policy>: a fresh project holding the built files, in git.
start() {
	name=$1
	mkdir -p "$work/$name/.gragas/presets/conftest" "$work/$name/reports"
	cd "$work/$name" || exit 1
	cp "$built/$2"/* .gragas/presets/conftest/
	echo '{}' >package.json
	printf 'node_modules\ntest-results\nreports\n' >.gitignore
	git init -q
}

# gate <green|red> [words the output holds]
gate() {
	git add -A
	sh -c "$line" >"$logs/line.log" 2>&1
	echo "the line ended $?"
	sh .gragas/presets/conftest/run.sh >"$logs/gate.log" 2>&1
	code=$?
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

exit "$bad"
