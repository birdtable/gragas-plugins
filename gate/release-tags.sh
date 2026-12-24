#!/bin/sh
# The release's tags, made for birdtable/ci's tag-push.yml (task release-tags), run from the root of a clone
# at the commit the release is of, with origin readable and no write token:
#
#   sh gate/release-tags.sh <name>[,<name>...] [<expect>]
#   sh gate/release-tags.sh --plan-only [<name>[,<name>...]]
#
# --plan-only (gate/plan.sh) prints each plan and stops there: no tag, no ledger line. With no name it plans
# every plugin's, and a red
# plan does not stop it: it goes on, names each red one and ends red. <expect>, when it is not empty, is <name>/v<version>@<64 hex> for every bundle planned, a comma between them: a plan that prints
# another digest, a bundle with no entry or an entry with no bundle is red before any tag is made.
#
# The bundles to release are those a person has landed on main and the ledger has no line for: every
# plugins/<name>/<version>/ folder whose tag <name>/v<version> is neither a line of RELEASES nor a tag origin
# holds (one pushed whose line has not landed yet is not released again). A folder that holds no plugin.json
# and whose name does not begin with a digit is no version (a plugin's test packages, as eslint's _pnpm) and is
# passed by; a version folder without its plugin.json still reaches the plan, which is red. Only the folders of the
# plugins named (the PLUGIN of the release, a comma between names, since tag-push.yml takes no space in a
# variable) are looked at: no name, an empty one, one that is no folder under plugins/ and one named twice are
# refused. A re-run after a run made some tags and not others names the same plugins again. For each bundle, in
# order, gate/release.sh
# plan builds the bundle twice and prints its digest line; one red plan stops the run before any tag is made
# (--plan-only goes on).
# Then each tag is made, annotated, on HEAD with the message release.sh wants ("<name> v<version>", then the
# digest line), and its ledger line, <tag> <tag object> <commit> sha256:<digest>, is appended to RELEASES,
# which tag-push.yml carries to a pull request. It pushes nothing: tag-push.yml takes the tags and pushes them
# together, never moving one, and `task ledger` holds each line to origin's tag when that pull request runs.
#
# Each refusal is one line on stderr that begins "release-tags:" and exits 1.
set -eu
GIT_NO_REPLACE_OBJECTS=1
export GIT_NO_REPLACE_OBJECTS
red() { echo "release-tags: $*" >&2; exit 1; }
plan_only=""
if [ "${1:-}" = --plan-only ]; then
  plan_only=yes
  shift
  [ $# -le 1 ] || red "usage: sh gate/release-tags.sh --plan-only [<name>[,<name>...]]"
fi
[ $# -le 2 ] || red "usage: sh gate/release-tags.sh <name>[,<name>...] [<expect>]"
only="${1:-}"
expect="${2:-}"
names=" "
every=""
case "$only" in
  "")
    [ -n "$plan_only" ] || red "no plugin named: a release names its plugins, each by its folder name under plugins/"
    every=yes
    ;;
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

plans="$(mktemp)"
trap 'rm -f "$plans"' EXIT HUP INT TERM
reds=""
# red_plan <tag> <what>: a release stops here; --plan-only notes the tag and plans the rest.
red_plan() {
  [ -n "$plan_only" ] || red "$2"
  echo "release-tags: $2" >&2
  reds="$reds $1"
}
for dir in plugins/*/*/; do
  [ -d "$dir" ] || continue
  dir="${dir%/}"
  version="${dir##*/}"; name="${dir#plugins/}"; name="${name%/*}"
  [ -n "$every" ] || case "$names" in *" $name "*) ;; *) continue ;; esac
  case "$version" in
    [0-9]*) ;;
    *) [ -f "$dir/plugin.json" ] || continue ;;
  esac
  tag="$name/v$version"
  if awk -v t="$tag" '$1 == t { found = 1 } END { exit !found }' RELEASES; then continue; fi
  seen="$(git ls-remote origin "refs/tags/$tag" </dev/null)" || red "origin could not be read"
  [ -z "$seen" ] || continue
  said="$(sh gate/release.sh plan "$tag")" || { red_plan "$tag" "the plan of $tag is red"; continue; }
  echo "$said"
  line="$(printf '%s\n' "$said" | sed -n -E 's/^release: plan: [^ ]+ at [0-9a-f]+: bundle: (sha256:[0-9a-f]{64})$/\1/p')"
  [ -n "$line" ] || { red_plan "$tag" "the plan of $tag printed no bundle line"; continue; }
  printf '%s %s\n' "$tag" "$line" >> "$plans"
done
[ -z "$reds" ] || red "red plans:$reds"
[ -s "$plans" ] || red "no bundle to release: every version folder of ${only:-every plugin} has a RELEASES line or a tag on origin"

if [ -n "$expect" ]; then
  want="$(printf '%s\n' "$expect" | tr ',' '\n' | LC_ALL=C sort)"
  got="$(sed -e 's/ sha256:/@/' "$plans" | LC_ALL=C sort)"
  [ "$want" = "$got" ] || red "the plans are not the expected digests: planned $(echo $got), expected $(printf '%s' "$expect" | tr ',' ' ')"
elif [ -z "$plan_only" ]; then
  echo "release-tags: no digest was expected: the plans were held to none"
fi
if [ -n "$plan_only" ]; then
  echo "release-tags: planned only: no tag made, no line recorded"
  exit 0
fi

commit="$(git rev-parse --verify 'HEAD^{commit}')"
git config user.name "github-actions[bot]"
git config user.email "41898282+github-actions[bot]@users.noreply.github.com"
while read -r tag digest; do
  git tag -a "$tag" -m "${tag%%/*} v${tag#*/v}" -m "bundle: $digest"
  printf '%s %s %s %s\n' "$tag" "$(git rev-parse "refs/tags/$tag")" "$commit" "$digest" >> RELEASES
  echo "release-tags: made $tag"
done < "$plans"
