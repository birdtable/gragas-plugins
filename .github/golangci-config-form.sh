#!/bin/sh
# A one-off reading: does golangci-lint take revive's argument-limit with a whole number from a .json config, and
# from the same bytes named .yml? It loads no plugin. From the repository's root, after
# `sh gate/ci-prepare.sh golangci-lint`.
set -eu
root=$(pwd)
work=$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/config-form.XXXXXX")
cd "$work"
mkdir p
printf 'module example.test/p\n\ngo 1.22\n' >go.mod
printf 'package p\n\n// Six takes six arguments.\nfunc Six(a, b, c, d, e, f int) int { return a + b + c + d + e + f }\n\n// Seven takes seven arguments.\nfunc Seven(a, b, c, d, e, f, g int) int { return a + b + c + d + e + f + g }\n' >p/a.go
printf '{"version":"2","linters":{"default":"none","enable":["revive"],"settings":{"revive":{"rules":[{"name":"argument-limit","arguments":[6]}]}}}}\n' >config.json
cp config.json config.yml

failed=0
for config in config.json config.yml; do
	code=0
	# A cache each: the two hold the same settings, and a run whose linter did not start may still write one.
	GOLANGCI_LINT_CACHE="$work/cache-$config" \
		"$root/.tools/bin/golangci-lint" run -c "$config" --show-stats=false p/a.go >out 2>&1 || code=$?
	echo "$config: exit $code"
	head -20 out
	case "$config:$code" in
	config.json:7) grep -q 'invalid value passed as argument number' out || failed=1 ;;
	# One finding, on the seven and not on the six.
	config.yml:1)
		grep -q 'max 6 but got 7' out || failed=1
		[ "$(grep -c 'argument-limit:' out)" -eq 1 ] || failed=1
		;;
	*) failed=1 ;;
	esac
done
exit "$failed"
