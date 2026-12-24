#!/bin/sh
# Rebuilds each tag a release pushed (task release-verify, run by tag-push.yml after the push, with a token
# that reads and nothing more), from a clone at the release's commit that holds the tags origin now has:
#
#   sh gate/release-verify.sh [<name>[,<name>...]]
#
# The tags are those gate/release-tags.sh made: every plugins/<name>/<version>/ folder whose tag
# <name>/v<version> is in the clone and has no line in this commit's RELEASES (with names, those plugins'
# folders alone). For each, gate/release.sh tagged checks the tag is annotated, is the object origin holds,
# is on origin's main, and rebuilds its bundle twice and holds it to the digest line of the tag's message; and
# the ledger line it prints, for a tag the ledger has none for yet, is the one release-tags appended to
# RELEASES in the pull request. It pushes nothing and changes no ref.
#
# Each refusal is one line on stderr that begins "release-verify:" and exits 1.
set -eu
GIT_NO_REPLACE_OBJECTS=1
export GIT_NO_REPLACE_OBJECTS
red() { echo "release-verify: $*" >&2; exit 1; }
[ $# -le 1 ] || red "usage: sh gate/release-verify.sh [<name>[,<name>...]]"
only="${1:-}"
names=" "
case "$only" in
  "") ;;
  ,*|*,|*,,*) red "the list '$only' holds an empty name" ;;
  *)
    set -f
    ifs="$IFS"; IFS=,
    for name in $only; do
      case "$name" in ""|*[!a-z0-9-]*|-*) red "the plugin '$name' is not a plugin's folder name" ;; esac
      [ -d "plugins/$name" ] || red "there is no plugins/$name folder"
      case "$names" in *" $name "*) red "the plugin '$name' is named twice" ;; esac
      names="$names$name "
    done
    IFS="$ifs"
    set +f
    ;;
esac

git fetch -q origin '+refs/heads/main:refs/remotes/origin/main' </dev/null || red "origin could not be read"
n=0
for dir in plugins/*/*/; do
  [ -d "$dir" ] || continue
  dir="${dir%/}"
  version="${dir##*/}"; name="${dir#plugins/}"; name="${name%/*}"
  [ -z "$only" ] || case "$names" in *" $name "*) ;; *) continue ;; esac
  tag="$name/v$version"
  if awk -v t="$tag" '$1 == t { found = 1 } END { exit !found }' RELEASES; then continue; fi
  git rev-parse --verify --quiet "refs/tags/$tag" >/dev/null || continue
  sh gate/release.sh tagged "$tag" || red "the rebuild of $tag is red"
  n=$((n + 1))
done
[ "$n" -gt 0 ] || red "no pushed tag to rebuild: no folder without a RELEASES line has a tag in the clone"
echo "release-verify: $n tags rebuilt from the tags origin holds"
