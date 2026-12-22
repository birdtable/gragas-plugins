#!/bin/sh
# sh gate/secrets.sh <staged|range|push> <folder> <config> <private-key config> (tasks secrets-staged, secrets-push
# and secrets, with HATCH set to the pinned hatch command): the secret scan, hatch secrets over the stage or over the commits past origin/main, and the
# only place its command line is written. push is range under the private-key config alone: the push tier's leak member
# reads the other config over the pushed commits (hatch leak --secrets-config). What a tree could do to turn the scan off is closed in three places:
#   - gate/secrets-refuse.sh, run first: a gitleaks config or ignore file, or a path holding gitleaks.toml, anywhere in the
#     index or in the range. hatch secrets refuses most of these where a scanned commit touches them, and passes one the
#     base already holds and a root .gitleaks.toml a push adds;
#   - hatch secrets: a gitleaks:allow comment, a .gitattributes, a textconv and a git config of the clone hide nothing, a
#     config inside the scanned tree is read from the base's copy, and the commits git counts are the commits scanned;
#   - the two configs, one pass each: gate/leaks-plugins.toml, then gate/gitleaks-private-key.toml (the private-key rule
#     alone, extending nothing), because gitleaks appends the default config's global allow-list (.bin, .pdf, images,
#     fonts, go.sum, go.work, vendor/, any gitleaks.toml path) to every config that extends the defaults.
# --max-target-megabytes 0 is no size cap: hatch's own default, 10, leaves a larger file unread and stays green.
# gitleaks is built from tools/gitleaks.mod and its sum, as hatch leak builds it (gate/gitleaks-pair.sh holds that file to
# gate/pins.conf). On a finding gitleaks prints the commit's Author and Email; those two lines are a person's, not a
# finding's, and are dropped.
set -eu
mode="${1:?usage: sh gate/secrets.sh <staged|range|push> <folder> <config> <private-key config>}"
dir="${2:?folder}"
config="${3:?config}"
private="${4:?the private-key config}"
for f in "$config" "$private"; do
	case "$f" in /*) ;; *) echo "secrets: the config $f is not an absolute path" >&2; exit 2 ;; esac
	[ -f "$f" ] || { echo "secrets: the config $f is not a file" >&2; exit 2; }
done
[ -n "${HATCH:-}" ] || { echo "secrets: HATCH is not set: run it as a task member" >&2; exit 2; }

# With no origin/main there is no base, so the whole history of HEAD is read.
range=""
case "$mode" in
staged) set -- --staged ;;
range | push)
	if git -C "$dir" rev-parse -q --verify refs/remotes/origin/main >/dev/null; then
		range=origin/main..HEAD
		set -- --range "$range"
	else
		range=HEAD
		set -- --ref "$range"
	fi
	;;
*) echo "secrets: the mode is staged, range or push, not $mode" >&2; exit 2 ;;
esac
sh gate/secrets-refuse.sh "$dir" "$range"

tmp="$(mktemp -d "${TMPDIR:-/tmp}/gragas-plugins-secrets.XXXXXX")"
trap 'rm -f "$tmp/go.mod" "$tmp/out"; rmdir "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
# go refuses -modfile in workspace mode and wants a go.mod to find a module root: a one-line one, in the temporary folder.
printf 'module tools\n' > "$tmp/go.mod"
go_pin="$(sh gate/read-pins.sh GOTOOLCHAIN)"
gitleaks="$(env GOTOOLCHAIN="$go_pin" GOWORK=off GOFLAGS=-mod=readonly go -C "$tmp" tool -modfile="$(pwd -P)/tools/gitleaks.mod" -n gitleaks)"
[ -x "$gitleaks" ] || { echo "secrets: go tool named no gitleaks program from tools/gitleaks.mod" >&2; exit 1; }

if [ "$mode" = push ]; then
	set -- "$@" --config "$private"
else
	set -- "$@" --config "$config" --config "$private"
fi

rc=0
$HATCH secrets "$@" --max-target-megabytes 0 --gitleaks "$gitleaks" --dir "$dir" >"$tmp/out" 2>&1 || rc=$?
grep -v -E '^(Author|Email):' "$tmp/out" || true
exit "$rc"
