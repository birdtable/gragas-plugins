#!/usr/bin/env bash
# Shows what one run of Conftest over the tracked files, with --parser ignore --combine, gives: which file names are
# judged, which end the run and which pass in silence; whether a file or a variable of the project changes the run;
# whether a file's text comes back whole; where the line gets too long; the time and memory on a large project; and
# that a policy which names a function left out does not run.
set -u
here="$(cd "$(dirname "$0")" && pwd)"
work="$(mktemp -d)"
flags=(--config-file "$here/empty.toml" --capabilities "$here/capabilities.json" --parser ignore --combine
	--all-namespaces --show-builtin-errors --no-fail=false --fail-on-warn=false --suppress-exceptions=false
	--quiet=false --ignore= --data= --update= --output=stdout --rego-version=v1 --strict=false --trace=false
	--proto-file-dirs= --no-color)

# new makes a repository of its own, with one good file, and goes into it.
new() {
	mkdir "$work/$1" && cd "$work/$1" || exit 1
	git init -q . && printf 'fine\n' >ok.md
}

# line is the run line, as a project would have it, over the tracked files.
line() {
	# shellcheck disable=SC2046 # the words of the list are the line under trial
	conftest test "${flags[@]}" --policy "$here/bad" -- $(git ls-files) >../out.txt 2>&1
	echo "exit $?"
	head -n 4 ../out.txt | cut -c1-200
}

echo "== names: every file named here holds BAD, so a run that exits 0 passed it over"
n=0
for name in plain.md 'with space.md' 'é.md' 'a*b.md' 'a?b.md' '--no-fail' '-x.md'; do
	n=$((n + 1))
	echo "-- $name"
	new "name$n"
	printf 'BAD\n' >"./$name"
	git add -A && line
done
echo "-- [x].md beside a good x.md"
new brackets
printf 'BAD\n' >'[x].md' && printf 'fine\n' >x.md
git add -A && line
echo "-- deleted and not staged"
new gone
printf 'fine\n' >gone.md && git add -A && rm gone.md
line

echo "== without -- a file named --no-fail is a switch (this one is expected to exit 0)"
new noseparator
printf 'x\n' >./--no-fail && printf 'BAD\n' >bad.md && git add -A
# shellcheck disable=SC2046
conftest test "${flags[@]}" --policy "$here/bad" $(git ls-files) >../out.txt 2>&1
echo "exit $?"
echo "-- and with it"
line

echo "== a conftest.toml and every variable Conftest reads (the run must still exit 1)"
new settings
printf 'BAD\n' >bad.md
printf 'no-fail = true\nignore = ".*"\ndata = ["d.json"]\nnamespace = "none"\nparser = "yaml"\ncombine = false\n' >conftest.toml
printf '{"allowed": true}\n' >d.json
git add -A
for v in NO_FAIL=true 'IGNORE=.*' DATA=d.json FAIL_ON_WARN=true "UPDATE=$work/nowhere" CAPABILITIES=d.json POLICY=. PARSER=yaml \
	COMBINE=false NAMESPACE=none ALL_NAMESPACES=false OUTPUT=github QUIET=true REGO_VERSION=v0 STRICT=true TRACE=true \
	SUPPRESS_EXCEPTIONS=true PROTO_FILE_DIRS=. NO_COLOR=false SHOW_BUILTIN_ERRORS=false CONFIG_FILE=conftest.toml; do
	export "CONFTEST_$v"
done
line
unset "${!CONFTEST_@}"

echo "== is the text whole"
new whole
rm ok.md
printf 'a: 1\nb:\n  - two\n' >plain.yml
printf 'a: 1\r\nb: 2\r\n' >crlf.yml
printf 'no newline at the end' >bare.txt
printf '\n\n  leading and trailing   \n\t\n# hash\n!bang\nback\\slash\\\\\n\n' >odd.md
printf '\xef\xbb\xbfbom: true\n' >bom.yml
printf 'h\xc3\xa9 \xe2\x86\x92\n' >unicode.ts
: >empty.go
printf 'a\000b\377\376c\n' >binary.bin
git add -A
# shellcheck disable=SC2046
conftest test "${flags[@]}" --output=json --policy "$here/whole" -- $(git ls-files) >../whole.json
echo "exit $?"
python3 -I - ../whole.json <<'PY'
import hashlib, json, os, sys
results = json.load(open(sys.argv[1]))
got = {}
for r in results:
    print("result:", r["filename"], r["namespace"], "successes", r.get("successes"))
    for m in r.get("failures", []):
        digest, path = m["msg"].split(" ", 1)
        got[path] = digest
    for m in r.get("warnings", []):
        print(m["msg"][:200])
for name in sorted(os.listdir(".")):
    if name == ".git":
        continue
    want = hashlib.sha256(open(name, "rb").read()).hexdigest()
    print(name, "not taken" if name not in got else "whole" if got[name] == want else "changed")
PY

echo "== where the line gets too long: ARG_MAX $(getconf ARG_MAX)"
cd "$work" || exit 1
python3 -I - <<'PY'
import os, subprocess
def fits(n):
    names = ["src/components/folder-%03d/file-%06d.md" % (i % 1000, i) for i in range(n)]
    try:
        return subprocess.run(["/usr/bin/true"] + names).returncode == 0
    except OSError:
        return False
low, high = 1, 1_000_000
while low < high:
    mid = (low + high + 1) // 2
    low, high = (mid, high) if fits(mid) else (low, mid - 1)
print("names of 38 bytes that fit:", low, "with this environment of", sum(len(k) + len(v) + 2 for k, v in os.environ.items()), "bytes")
PY

timed=(-v)
[ "$(uname)" = Darwin ] && timed=(-l)
for size in 2000 12000; do
	echo "== $size files of 4 KiB, one in ten not text, and one of 8 MiB"
	new "many$size"
	python3 -I -c 'import os, sys
for i in range(int(sys.argv[1])):
    data = os.urandom(4096) if i % 10 == 0 else (("line %d of some text in a file\n" % i) * 140).encode()
    open("file-%05d.%s" % (i, "bin" if i % 10 == 0 else "md"), "wb").write(data)
open("large.bin", "wb").write(os.urandom(8 << 20))' "$size"
	git add -A
	# shellcheck disable=SC2046
	/usr/bin/time "${timed[@]}" conftest test "${flags[@]}" --policy "$here/bad" -- $(git ls-files) >../out.txt 2>../time.txt
	echo "exit $?"
	grep -iE 'elapsed|maximum resident| real |too long' ../time.txt
	tail -n 1 ../out.txt | cut -c1-200
done

echo "== the 12000 files again, with one minified file of 5 MB on a single line"
cd "$work/many12000" || exit 1
python3 -I -c 'open("min.js", "w").write("var a=1;" * (5 * (1 << 20) // 8))'
git add -A
# shellcheck disable=SC2046
/usr/bin/time "${timed[@]}" conftest test "${flags[@]}" --policy "$here/bad" -- $(git ls-files) >../out.txt 2>../time.txt
echo "exit $?"
grep -iE 'elapsed|maximum resident| real |too long' ../time.txt

new banned
for banned in http runtime file; do
	echo "== banned-$banned"
	conftest test "${flags[@]}" --policy "$here/banned-$banned" -- ok.md 2>&1 | head -n 5
	echo "exit ${PIPESTATUS[0]}"
done
