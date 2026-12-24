#!/bin/sh
# One read of the secrets in the bytes of the bundles about to be tagged, for a run on a
# hosted runner that is thrown away. Each bundle is copied into a new repository that holds nothing
# else, and hatch secrets reads its history, a binary file as text.
#
#   sh gate/bundle-secrets.sh none     the bundles as they are: green, nothing found
#   sh gate/bundle-secrets.sh planted  for each of the two passes, a new copy with a made-up secret in
#                                      each file: a token for the default rules, a key block for the
#                                      private-key rule. Exactly those are found
#
# A plant is made at run time and lives in the runner alone. Nothing gitleaks prints is shown: a line
# of a bundle may stand in it. Only hatch's own lines are, which name a rule and a place.
set -eu
mode="${1:?usage: sh gate/bundle-secrets.sh <none|planted>}"
case "$mode" in none | planted) ;; *) echo "bundle-secrets: the mode is none or planted, not $mode" >&2; exit 2 ;; esac
bundles="ast-grep/4.0.0 conftest/3.0.4 eslint/4.0.1 golangci-lint/6.0.0 markdownlint/3.0.1 tsc/4.0.0"
root="$(pwd -P)"
tmp="$(mktemp -d)"
go_pin="$(sh gate/read-pins.sh GOTOOLCHAIN)"
hatch="$(sh gate/hatch-staged.sh)"
printf 'module tools\n' >"$tmp/go.mod"
gitleaks="$(env GOTOOLCHAIN="$go_pin" GOWORK=off GOFLAGS=-mod=readonly go -C "$tmp" tool -modfile="$root/tools/gitleaks.mod" -n gitleaks)"
[ -x "$gitleaks" ] || { echo "bundle-secrets: go tool named no gitleaks program" >&2; exit 1; }

# copy_of <dir> <none|token|key>: a new repository of the bundles alone, in one commit.
copy_of() {
	git init -q "$1"
	want=0
	for b in $bundles; do
		mkdir -p "$1/$b"
		cp "plugins/$b/plugin.wasm" "$1/$b/plugin.wasm"
		want=$((want + 1))
		# Ties this read to the bytes that get tagged.
		[ "$2" != none ] || sha256sum "plugins/$b/plugin.wasm"
		case "$2" in
		token)
			printf '\n%s%s\n' 'gh' "p_$(LC_ALL=C tr -dc 'A-Za-z0-9' </dev/urandom | head -c 36)" >>"$1/$b/plugin.wasm"
			;;
		key)
			# The marker words are put together here, so that this script is no finding itself.
			mark='PRIVATE'' KEY'
			{
				printf '\n-----BEGIN %s-----\n' "$mark"
				LC_ALL=C tr -dc 'A-Za-z' </dev/urandom | head -c 640 | fold -w 64
				printf '\n-----END %s-----\n' "$mark"
			} >>"$1/$b/plugin.wasm"
			;;
		esac
		echo "bundle-secrets: $2: $b, $(wc -c <"$1/$b/plugin.wasm") bytes"
	done
	git -C "$1" add .
	git -C "$1" -c user.name=bundle-secrets -c user.email=bundle-secrets@localhost -c commit.gpgsign=false commit -q -m bundles
}

# scan <dir> <config>...: hatch's verdict in rc, its own lines shown, all it wrote kept in $tmp.
scan() {
	at="$1"
	shift
	rc=0
	# hatch is a command line of several words.
	# shellcheck disable=SC2086
	$hatch secrets --ref HEAD --dir "$at" --max-target-megabytes 0 --gitleaks "$gitleaks" "$@" >"$tmp/out" 2>"$tmp/err" || rc=$?
	grep -h '^hatch secrets' "$tmp/out" "$tmp/err" || true
}

first="$root/gate/leaks-plugins.toml"
second="$root/gate/gitleaks-private-key.toml"

if [ "$mode" = none ]; then
	copy_of "$tmp/none" none
	scan "$tmp/none" --config "$first" --config "$second"
	if [ "$rc" != 0 ] || ! grep -q '^hatch secrets: green, 1 commits scanned by each of 2 configs' "$tmp/out"; then
		echo "bundle-secrets: without the plants: not green (exit $rc)" >&2
		exit 1
	fi
	echo "bundle-secrets: without the plants: nothing found in $want bundles by either pass"
	exit 0
fi

# planted <kind> <rule> <config>: that pass finds the plant of each bundle by that rule, and nothing else.
planted() {
	copy_of "$tmp/$1" "$1"
	scan "$tmp/$1" --config "$3"
	[ "$rc" != 0 ] || { echo "bundle-secrets: $1 plants: green, though each file holds one" >&2; exit 1; }
	missing=0
	for b in $bundles; do
		if ! grep -q -F "rule $2 at $b/plugin.wasm:" "$tmp/err"; then
			echo "bundle-secrets: $1 plants: the plant of $b was not found" >&2
			missing=1
		fi
	done
	[ "$missing" = 0 ] || exit 1
	grep -q -F "it found a secret: $want finding(s)," "$tmp/err" || { echo "bundle-secrets: $1 plants: more was found than the $want plants" >&2; exit 1; }
	echo "bundle-secrets: $1 plants: the $want made-up ones found by rule $2 and nothing else"
}

planted token github-pat "$first"
planted key private-key "$second"
