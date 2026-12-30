#!/bin/sh
# Plants for the refusal in hooks/pre-push: a made-up repository whose gate/export.sh only says it was reached.
# A push that passes the refusal reaches it; a refused one never does. Its export holds a stand-in gate/clean-env.sh,
# which prints what the hook hands the run.
set -eu
here="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d "${TMPDIR:-/tmp}/hooks-plants.XXXXXX")"
trap 'find "$tmp" -depth -delete' EXIT
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR GIT_CONFIG GIT_CONFIG_PARAMETERS GIT_CONFIG_COUNT \
  HATCH_ALLOW_HOOKS PREPUSH_HOOKS_SHA
g() { git -C "$tmp/r" -c user.name=a -c user.email=a@example.com -c commit.gpgsign=false -c core.hooksPath=/dev/null "$@"; }
commit() { g add --all; g commit -q -m "$1"; g rev-parse HEAD; }

git init -q "$tmp/r"
mkdir "$tmp/r/hooks" "$tmp/r/gate" "$tmp/r/tools"
cp "$here/hooks/pre-push" "$tmp/r/hooks/pre-push"
cat > "$tmp/r/gate/export.sh" <<'EOF'
mkdir -p "$2/gate"
echo 'echo stand-in' > "$2/gate/read-pins.sh"
echo 'echo "reached-export: $*" >&2; exit 1' > "$2/gate/clean-env.sh"
EOF
echo mod > "$tmp/r/tools/hatch.mod"
echo sum > "$tmp/r/tools/hatch.sum"
main="$(commit main)"
g update-ref refs/remotes/origin/main "$main"

zero=0000000000000000000000000000000000000000
failed=0
# ref <pushed commit> <remote ref>: one line of the hook's stdin.
ref() { printf 'refs/heads/x %s %s %s' "$1" "$2" "$zero"; }
# push <line>...: the hook's output for those lines, in $out.
push() {
  out="$(cd "$tmp/r" && printf '%s\n' "$@" | TMPDIR="$tmp" sh hooks/pre-push 2>&1)" || true
}
# has <name> <text> and lacks <name> <text> read the last push.
has() {
  case "$out" in
    *"$2"*) ;;
    *) echo "hooks-plants: $1: want '$2', got: $out" >&2; failed=1 ;;
  esac
}
lacks() {
  case "$out" in
    *"$2"*) echo "hooks-plants: $1: do not want '$2', got: $out" >&2; failed=1 ;;
  esac
}
# refused <name> <pushed commit> <remote ref>
refused() {
  push "$(ref "$2" "$3")"
  has "$1" "does not carry"
  lacks "$1" reached-export
}
# reaches <name> <pushed commit> <remote ref>
reaches() {
  push "$(ref "$2" "$3")"
  has "$1" reached-export
}
# plant <file> <line>: a commit on main with that line added to the file.
plant() {
  g checkout -q --detach "$main"
  echo "$2" >> "$tmp/r/$1"
  commit "$1"
}
line="$(plant one one)"
hook="$(plant hooks/pre-push '# planted')"
added="$(plant hooks/post-checkout 'exit 0')"
pin="$(plant tools/hatch.mod other)"
sum="$(plant tools/hatch.sum other)"
g checkout -q --detach "$main"

reaches "a clean one-line commit" "$line" refs/heads/b
reaches "a tag of main" "$main" refs/tags/v1
refused "a changed push hook" "$hook" refs/heads/b
refused "a hook main does not have" "$added" refs/heads/b
refused "another tools/hatch.mod" "$pin" refs/heads/b
refused "another tools/hatch.sum" "$sum" refs/heads/b
refused "a changed hook to a red/ branch" "$hook" refs/heads/red/b
refused "a tag of a commit that is not on main" "$pin" refs/tags/v2
g update-ref -d refs/remotes/origin/main
refused "no origin/main" "$line" refs/heads/b
g update-ref refs/remotes/origin/main "$main"

# The way through: the switch and the full sha of the one commit, together.
export HATCH_ALLOW_HOOKS=1
refused "the switch without a sha" "$pin" refs/heads/b
has "the switch without a sha" "lets nothing through"
export PREPUSH_HOOKS_SHA="$line"
refused "the switch with another sha" "$pin" refs/heads/b
PREPUSH_HOOKS_SHA="$(printf '%.12s' "$pin")"
refused "the switch with a short sha" "$pin" refs/heads/b
unset HATCH_ALLOW_HOOKS
PREPUSH_HOOKS_SHA="$pin"
refused "the sha without the switch" "$pin" refs/heads/b
export HATCH_ALLOW_HOOKS=1
reaches "the switch with the commit's sha" "$pin" refs/heads/b
has "the switch with the commit's sha" "lets $pin through, which differs from origin/main in: tools/hatch.mod"
has "the switch with the commit's sha" "HATCH_ALLOW_HOOKS=1 PREPUSH_HOOKS_SHA=$pin"
push "$(ref "$pin" refs/heads/b)" "$(ref "$hook" refs/heads/c)"
has "two changed tips, one named" "$hook does not carry"
lacks "two changed tips, one named" reached-export
reaches "the switch with a clean tip the sha does not name" "$line" refs/heads/b
lacks "the switch with a clean tip the sha does not name" HATCH_ALLOW_HOOKS
unset HATCH_ALLOW_HOOKS PREPUSH_HOOKS_SHA
push "$(ref "$line" refs/heads/b)" "$(ref "$pin" refs/heads/c)"
has "several refs, one of which differs" "$pin does not carry"
lacks "several refs, one of which differs" reached-export

# main moves its hook: a commit from before it is refused, and a tag of one still on main passes.
g checkout -q --detach "$main"
echo '# moved' >> "$tmp/r/hooks/pre-push"
moved="$(commit moved)"
g update-ref refs/remotes/origin/main "$moved"
refused "a commit older than main's hook" "$line" refs/heads/b
reaches "a tag of an older commit of main" "$main" refs/tags/v1

[ "$failed" = 0 ] || exit 1
