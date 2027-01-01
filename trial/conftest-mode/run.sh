#!/usr/bin/env bash
# Shows what one run of Conftest with --parser ignore --combine gives: whether a file's text comes back whole, what a
# file that is not text gives, which files a folder and a list of names take, the time on many files, and that a
# policy which names a function left out does not run.
set -u
here="$(cd "$(dirname "$0")" && pwd)"
work="$(mktemp -d)"
flags=(--config-file "$here/empty.toml" --capabilities "$here/capabilities.json" --parser ignore --combine
	--all-namespaces --show-builtin-errors --no-fail=false --suppress-exceptions=false --quiet=false --ignore= --no-color)

cd "$work" || exit 1
printf 'a: 1\nb:\n  - two\n' >plain.yml
printf 'a: 1\r\nb: 2\r\n' >crlf.yml
printf 'no newline at the end' >bare.txt
printf '\n\n  leading and trailing   \n\t\n# hash\n!bang\nback\\slash\\\\\n\n' >odd.md
printf '\xef\xbb\xbfbom: true\n' >bom.yml
printf 'h\xc3\xa9 \xe2\x86\x92\n' >unicode.ts
: >empty.go
printf 'a\000b\377\376c\n' >binary.bin
printf '{"k": [1, 2]}\n' >data.json

echo "== named files"
conftest test "${flags[@]}" --policy "$here/whole" --output json ./* >out.json
echo "exit $?"
python3 -I - out.json <<'PY'
import hashlib, json, os, sys
results = json.load(open(sys.argv[1]))
got = {}
for r in results:
    print("result:", r["filename"], r["namespace"], "successes", r.get("successes"))
    for m in r.get("failures", []):
        digest, path = m["msg"].split(" ", 1)
        got[os.path.basename(path)] = digest
    for m in r.get("warnings", []):
        print(m["msg"][:200])
for name in sorted(os.listdir(".")):
    if name == "out.json":
        continue
    want = hashlib.sha256(open(name, "rb").read()).hexdigest()
    print(name, "not taken" if name not in got else "whole" if got[name] == want else "changed")
PY

echo "== the folder"
rm out.json
conftest test "${flags[@]}" --policy "$here/whole" --output json . >../folder.json
echo "exit $?"
python3 -I -c 'import json; print(sorted(m["msg"].split(" ",1)[1] for r in json.load(open("../folder.json")) for m in r.get("failures",[])))'

for size in 2000 20000; do
	echo "== $size files of 4 KiB"
	mkdir "$work/many$size" && cd "$work/many$size" || exit 1
	python3 -I -c 'import sys
for i in range(int(sys.argv[1])):
    open("file-%05d.md" % i, "w").write(("line %d of some text in a file\n" % i) * 140)' "$size"
	/usr/bin/time -v conftest test "${flags[@]}" --policy "$here/whole" ./* >../out$size.txt 2>../time$size.txt
	echo "exit $?"
	grep -E 'Elapsed|Maximum resident|Argument list' "../time$size.txt"
	tail -n 1 "../out$size.txt" | cut -c1-200
done
echo "== the most the arguments may be: $(getconf ARG_MAX)"

cd "$work" || exit 1
for banned in http runtime file; do
	echo "== banned-$banned"
	conftest test "${flags[@]}" --policy "$here/banned-$banned" plain.yml 2>&1 | head -n 5
	echo "exit ${PIPESTATUS[0]}"
done
