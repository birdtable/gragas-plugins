#!/bin/sh
# sh gate/secrets-plants.sh (task secrets-plants, with TASK_CMD set): the secret members over a staged change and over
# commits past origin/main, and on a tree that brings its own gitleaks files. Each case runs in a throwaway repository
# with a bare origin of its own, in a temporary folder; this clone's git is not touched.
#   - plant: a file holding a throwaway private key is staged on a detached HEAD at the base. secrets-staged must be red
#     and name the file; secrets, the range, is green over it, since it reads commits and none is past origin/main;
#   - clean: the same stage with no key. secrets-staged and secrets are both green;
#   - committed: the key is committed past origin/main and nothing is staged. secrets is red and names the file;
#   - root-config: the change adds a root .gitleaks.toml (title "none") and a key; secrets-staged is red and names
#     the config, and so is the committed form in secrets (the config does not turn the scan off);
#   - ignore: the change adds a .gitleaksignore and a key; red, naming the ignore file, staged and committed;
#   - held: the base already holds a docs/gitleaks.toml and the change does not touch it; red, naming it, staged and
#     committed (gate/secrets-refuse.sh reads the whole index, and hatch secrets the whole tree);
#   - upper: the change adds docs/GitLeaks.TOML and no key; red, naming it, staged and committed. hatch secrets reads the
#     exact letters alone, so gate/secrets-refuse.sh is all that holds this one;
#   - big: a key at the end of a file of 12 MB, past the size hatch leaves unread by default; red, staged and committed;
#   - what a tree can do to hide a key, each red staged and committed and naming the file: a gitleaks:allow
#     comment, a .gitattributes marking the file -diff, a key in a path holding gitleaks.toml, and a private key in
#     a .bin, a .pdf, go.sum and vendor/ (the paths the default allow-list skips; the second pass reads them);
#   - the allowlist (gate/leaks-plugins.toml): a lowercase linter name in a testdata/cases JSON file is green (the
#     control); a mixed-case token there, the same lowercase value at another path, the private key at that path
#     (another rule) and a lowercase value with a digit are each red; exhaustruct_v5 is green at its own path and
#     red anywhere else; a rule name of the ast-grep fixture of untouched rules is green at its own path, and it at
#     another file, or another value with digits at that path, is red;
#   - the push tier (task pre-push: secrets-push and leak), whose two members read one config each: a key only
#     gate/leaks-plugins.toml finds is red in leak, a key only the private-key config finds is red in secrets-push, the
#     other member green over each, and a clean commit is green. leak runs under a names list the plant makes;
#   - in every case the output holds no address of the commit's author, and no line that begins Author: or Email:.
# The cases run at once, a few at a time, each in a repository of its own.
# The members are the Taskfile's own, run by task with SECRETS_DIR named: no case holds a copy of their command
# lines. The key is made here from random bytes, written only in the temporary folder, and gitleaks redacts it.
set -eu
here="$(pwd -P)"
raw="$(mktemp -d)"; tmp="$(cd "$raw" && pwd -P)"
trap 'rm -rf "$tmp"' EXIT
fail() { echo "secrets-plants: $*" >&2; exit 1; }
[ -n "${TASK_CMD:-}" ] || fail "TASK_CMD is not set: run it as task secrets-plants"

GIT_CONFIG_GLOBAL=/dev/null
GIT_CONFIG_NOSYSTEM=1
GIT_AUTHOR_NAME=secrets-plants GIT_AUTHOR_EMAIL=secrets-plants@example.invalid
GIT_COMMITTER_NAME=secrets-plants GIT_COMMITTER_EMAIL=secrets-plants@example.invalid
GIT_AUTHOR_DATE='2026-01-01T00:00:00Z' GIT_COMMITTER_DATE='2026-01-01T00:00:00Z'
export GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM GIT_AUTHOR_NAME GIT_AUTHOR_EMAIL GIT_COMMITTER_NAME GIT_COMMITTER_EMAIL GIT_AUTHOR_DATE GIT_COMMITTER_DATE
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_OBJECT_DIRECTORY GIT_COMMON_DIR GIT_CONFIG GIT_CONFIG_PARAMETERS GIT_CONFIG_COUNT

# The header and footer are spelled in two parts so this file holds no key of its own.
head='-----BEGIN PRIVATE'' KEY-----'
foot='-----END PRIVATE'' KEY-----'
# The key's body is letters alone: hatch leak's public-text step reads random digits between + or / as a
# milestone id now and then, and is then red before the step a plant names.
key() { mkdir -p "$(dirname "$1")"; { echo "$head"; head -c 1200 /dev/urandom | base64 | tr -d '\n0-9+/' | fold -w 64; echo; echo "$foot"; } > "$1"; }
put() { mkdir -p "$(dirname "$1")"; printf '%s\n' "$2" > "$1"; }

cases=plugins/golangci-lint/2.0.0/testdata/cases/1-entries
other=plugins/golangci-lint/2.0.0/testdata/cases/2-other

# member <name> <dir>: a member of the Taskfile over a repository, its output in $out and its status in $rc.
member() {
	rc=0
	out="$(cd "$here" && $TASK_CMD --taskfile "$here/Taskfile.yml" "$1" SECRETS_DIR="$2" 2>&1)" || rc=$?
}

# A repository of one commit on main, pushed to its bare origin, with a branch "pr" that runs $2 (a function that
# writes the files). $3 is staged (a detached HEAD at the base, the branch's change squashed and staged) or commit (the
# branch's commit is on main, past origin/main, and nothing is staged). $4, when named, writes files of the base commit.
make() {
	d="$tmp/$1"
	git init -q --bare "$d.git"
	git init -q "$d"
	(
		cd "$d"
		git remote add origin "$d.git"
		echo "a clean file" > README
		if [ -n "${4:-}" ]; then "$4"; fi
		git add -A && git commit -q -m base && git branch -M main && git push -q origin main
		git fetch -q origin
		git switch -q -c pr
		"$2"
		git add -A && git commit -q -m pr
		if [ "$3" = commit ]; then
			git switch -q main
			git merge -q --ff-only pr
		else
			git switch -q --detach origin/main
			git merge -q --squash pr
		fi
	)
}

# expect <label> <member> <red|green> <dir> [<file the output must name>]
expect() {
	member "$2" "$4"
	if [ "$3" = red ]; then
		[ "$rc" -ne 0 ] || fail "$1: $2 is green, want red"
		[ -z "${5:-}" ] || printf '%s\n' "$out" | grep -F -q -- "$5" || fail "$1: $2 is red, but does not name $5: $out"
	else
		[ "$rc" -eq 0 ] || fail "$1: $2 is red, want green: $out"
	fi
	if printf '%s\n' "$out" | grep -F -q -- "$GIT_AUTHOR_EMAIL"; then fail "$1: $2 prints the address of the commit's author"; fi
	# task's prefixed output style, which a caller's TASK_OUTPUT can set, puts "[<member>] " before each line.
	if printf '%s\n' "$out" | grep -E -q '(^|] )(Author|Email):'; then fail "$1: $2 prints a line that begins Author: or Email:"; fi
}

# A throwaway AWS access key id: AKIA and 16 random characters of base32.
akia() { printf 'AKIA%s' "$(LC_ALL=C tr -dc 'A-Z2-7' < /dev/urandom | head -c 16)"; }
w_akia() { printf 'aws_access_key_id = %s\n' "$(akia)" > k.txt; }
w_allow() { printf 'aws_access_key_id = %s # gitleaks:''allow\n' "$(akia)" > k.txt; }
w_attr() { printf 'k.txt -diff\n' > .gitattributes; key k.txt; }
w_name() { key docs/gitleaks.toml; }
w_name2() { key k.gitleaks.toml.txt; }
# The default config's global allow-list skips these paths; the second pass, the private-key rule alone, does not.
w_bin() { key k.bin; }
w_pdf() { key docs/k.pdf; }
w_gosum() { key go.sum; }
w_vendor() { key vendor/k.txt; }
w_plant() { key k.txt; }
w_clean() { echo "a clean file" > k.txt; }
w_root_config() { put .gitleaks.toml 'title = "none"'; key k.txt; }
w_ignore() { put .gitleaksignore 'k.txt:private-key:1'; key k.txt; }
w_upper() { put docs/GitLeaks.TOML 'title = "none"'; }
b_held() { put docs/gitleaks.toml 'title = "none"'; }
w_held() { w_clean; }
w_big() { yes "a clean line of text" | head -c 12000000 > big.txt; echo >> big.txt; key k.tmp; cat k.tmp >> big.txt; rm k.tmp; }
# The control and the lowercase value at another path are an entries list of the golangci-lint plugin: gitleaks reads its
# linter names as a generic-api-key only in the list's context, and only the allow-list lets it through at its path.
# The list is written here, name for name as the removed 2.0.0 bundle recorded it, so it needs no bundle in the tree.
# The two long names are spelled in two parts, so this file holds no value of its own that gitleaks would read.
names="arangolint asasalint asciicheck bidichk bodyclose canonicalheader clickhouselint containedctx contextcheck copyloopvar cyclop decorder depguard dogsled dupl dupword durationcheck embeddedstruct""fieldcheck err113 errcheck errchkjson errname errorlint exhaustive exhaustruct exhaustruct""_v5 exptostd fatcontext forbidigo forcetypeassert funcorder funlen ginkgolinter gocheckcompiler""directives gochecknoglobals gochecknoinits gochecksumtype gocognit goconst gocritic gocyclo godoclint godot godox goheader gomoddirectives gomodguard gomodguard""_v2 goprintffuncname gosec gosmopolitan govet grouper iface importas inamedparam ineffassign interfacebloat intrange iotamixing ireturn lll loggercheck maintidx makezero mirror misspell mnd modernize musttag nakedret nestif nilerr nilnesserr nilnil nlreturn noctx noinlineerr nolintlint nonamedreturns nosprintfhostport paralleltest perfsprint prealloc predeclared promlinter protogetter reassign recvcheck revive rowserrcheck sloglint spancheck sqlclosecheck staticcheck tagalign tagliatelle testableexamples testifylint testpackage thelper tparallel unconvert unparam unqueryvet unused usestdlibvars usetesting varnamelen wastedassign whitespace wrapcheck wsl wsl""_v5 zerologlint"
entries() {
	set -- $names
	printf '{"ok":{"entries":['
	sep=
	for n in "$@"; do
		on=false
		case "$n" in errcheck | gocritic | govet | ineffassign | staticcheck | unused) on=true ;; esac
		printf '%s{"key":"%s","on":%s}' "$sep" "$n" "$on"
		sep=,
	done
	printf "]}}"
}
w_control() { mkdir -p "$cases" && entries > "$cases/response.json"; }
# The name is spelled in two parts, so this file holds no value of its own that gitleaks would read.
v5=exhaustruct'_v5'
w_exhaust() { put "$cases/response.json" "{\"key\":\"$v5\"}"; }
w_exhaust_elsewhere() { put "$other/response.json" "{\"key\":\"$v5\"}"; }
# The next bundle's own case: the allow-list names each bundle's path.
w_exhaust_next() { put plugins/golangci-lint/1.0.0/testdata/cases/1-entries/response.json "{\"key\":\"$v5\"}"; }
w_mixed() { put "$cases/response.json" '{"key":"Xk9vQ2mZpL''4nR8tYw3bH"}'; }
w_elsewhere() { mkdir -p docs && entries > docs/response.json; }
w_other_rule() { key "$cases/response.json"; }
w_digit() { put "$cases/response.json" '{"key":"xkqzvbnmlh''gfdsapwrt7"}'; }
# The twelve names' allowance. One name, spelled in two parts, at its own path, the same name in another file, and a
# value that is none of the twelve at the own path.
fixture=plugins/ast-grep/1.0.0/testdata/untouched
rule=tests-admission-5'-conditional'
w_named() { put "$fixture/request.json" "{\"key\":\"$rule\"}"; }
w_named_elsewhere() { put "$fixture/response.json" "{\"key\":\"$rule\"}"; }
w_unnamed() { put "$fixture/request.json" '{"key":"xkqzvbnmlh''gfdsapwrt7"}'; }

# The base of a push tier case: what leak reads from origin/main, the first config and the gitleaks pin.
b_push() { mkdir -p gate tools && cp "$here/gate/leaks-plugins.toml" gate/ && cp "$here/tools/gitleaks.mod" "$here/tools/gitleaks.sum" tools/; }
# push_case <name> <first|second|none>: a committed case, run through pre-push and through each of its members.
push_case() {
	printf '%s\n' quenthorbla > "$tmp/$1.names"
	GRAGAS_NAMES_FILE="$tmp/$1.names"
	export GRAGAS_NAMES_FILE
	unset HATCH_HOOK_REFS
	case "$2" in first) w=w_akia ;; second) w=w_bin ;; none) w=w_clean ;; esac
	make "$1" "$w" commit b_push
	case "$2" in
	first)
		expect "$1" secrets-push green "$tmp/$1"
		expect "$1" leak red "$tmp/$1" "hatch leak: secrets refused"
		expect "$1" pre-push red "$tmp/$1" "hatch leak: secrets refused"
		;;
	second)
		expect "$1" secrets-push red "$tmp/$1" k.bin
		expect "$1" leak green "$tmp/$1"
		expect "$1" pre-push red "$tmp/$1" k.bin
		;;
	none)
		expect "$1" pre-push green "$tmp/$1"
		;;
	esac
}

# A key added only in a merge's own resolution: git log -p prints no patch for a merge, so the scan reads the
# merge against its first parent (--diff-merges=first-parent). The merge is committed past origin/main; neither
# parent holds the key. The control is the same merge with no key (green).
make_merge() {
	d="$tmp/$1"
	git init -q --bare "$d.git"
	git init -q "$d"
	(
		cd "$d"
		git remote add origin "$d.git"
		echo "a clean file" > README
		git add -A && git commit -q -m base && git branch -M main && git push -q origin main
		git fetch -q origin
		git switch -q -c side
		echo side > side.txt
		git add -A && git commit -q -m side
		git switch -q main
		echo pr > pr.txt
		git add -A && git commit -q -m pr
		git merge -q --no-commit --no-ff side
		if [ "$2" = key ]; then key k.txt; else echo "a clean file" > k.txt; fi
		git add -A && git commit -q -m merge
	)
}

# both <name> <file> [<base function>]: the case is red, staged and committed, and names the file.
both() {
	make "$1" "w_$1" staged "${3:-}"
	expect "$1" secrets-staged red "$tmp/$1" "$2"
	make "$1-c" "w_$1" commit "${3:-}"
	expect "$1-c" secrets red "$tmp/$1-c" "$2"
}
c_plant() {
	make plant w_plant staged
	expect plant secrets green "$tmp/plant"
	expect plant secrets-staged red "$tmp/plant" k.txt
}
c_clean() {
	make clean w_clean staged
	expect clean secrets green "$tmp/clean"
	expect clean secrets-staged green "$tmp/clean"
	make clean-c w_clean commit
	expect clean-c secrets green "$tmp/clean-c"
}
c_committed() {
	make committed w_plant commit
	expect committed secrets red "$tmp/committed" k.txt
}
c_merge_clean() {
	make_merge merge-clean clean
	expect merge-clean secrets green "$tmp/merge-clean"
}
c_merge_key() {
	make_merge merge-key key
	expect merge-key secrets red "$tmp/merge-key" k.txt
	printf '%s\n' "$out" | grep -F -q private-key || fail "merge-key: secrets is red, but does not name the rule private-key: $out"
}
allowed() { make "$1" "w_$1" staged; expect "$1" secrets-staged green "$tmp/$1"; }
refused() { make "$1" "w_$1" staged; expect "$1" secrets-staged red "$tmp/$1" ".json"; }

# start <label> <function> [<argument>...]: one case in the background, its output in a file. The case writes its ok file
# as its last step, so a case that stops anywhere, or never runs, is red below. set -e holds in it: it is no part of a
# condition. Six run at a time.
labels=""
running=0
start() {
	label="$1"; shift
	labels="$labels $label"
	( "$@"; : > "$tmp/$label.ok" ) > "$tmp/$label.log" 2>&1 &
	running=$((running + 1))
	if [ "$running" -ge 6 ]; then wait; running=0; fi
}
start push-first push_case push-first first
start push-second push_case push-second second
start push-clean push_case push-clean none
start plant c_plant
start clean c_clean
start committed c_committed
start merge-clean c_merge_clean
start merge-key c_merge_key
start big both big big.txt
# A tree's own gitleaks file is refused, and names the file.
start root-config both root_config .gitleaks.toml
start ignore both ignore .gitleaksignore
start held both held docs/gitleaks.toml b_held
start upper both upper docs/GitLeaks.TOML
# What a tree can do to hide a key (planted by the review). akia is the control: a key with nothing hiding it.
for c in akia:k.txt allow:k.txt attr:k.txt name:docs/gitleaks.toml name2:k.gitleaks.toml.txt bin:k.bin pdf:docs/k.pdf gosum:go.sum vendor:vendor/k.txt; do
	start "${c%%:*}" both "${c%%:*}" "${c#*:}"
done
# The allowlist: the controls are green, and each way past it is red.
for c in control exhaust exhaust_next named; do start "$c" allowed "$c"; done
for c in mixed elsewhere other_rule digit exhaust_elsewhere named_elsewhere unnamed; do start "$c" refused "$c"; done
wait
bad=0
for l in $labels; do
	if [ -f "$tmp/$l.ok" ]; then
		echo "secrets-plants: $l: as it should be"
	else
		echo "secrets-plants: $l: RED" >&2
		cat "$tmp/$l.log" >&2
		bad=1
	fi
done
[ "$bad" -eq 0 ] || fail "a case is not as it should be"
echo "secrets-plants: every planted key and gitleaks file is red with its file named, and every control is green"
