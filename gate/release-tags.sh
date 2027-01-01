#!/bin/sh
# The release's tags, made for birdtable/ci's tag-push.yml (task release-tags), run from the root of a clone
# at the commit the release is of, with origin readable and no write token:
#
#   sh gate/release-tags.sh <name>[,<name>...] <name>/v<version>@<64 hex>[,<name>/v<version>@<64 hex>...]
#   sh gate/release-tags.sh --plan-only <name>[,<name>...]
#
# --plan-only runs the plans and stops: it takes no digests, makes no tag and writes nothing. It is how the
# digests are printed on the runners (gate/release-plan-job.sh).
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
# plan builds the bundle twice and prints its digest line; one red plan stops the run before any tag is made.
# The second argument is the digest the releaser expects of each bundle (release.yml's input expect, the
# EXPECT of the task): the tags planned with their digests and the list are the same set, or the run is red
# before any tag, so a wrong digest, a bundle with none and a digest for no bundle each stop it. A re-run
# after some tags were made and landed leaves those out of the list. Then each tag is made, annotated, on HEAD with the message release.sh wants ("<name> v<version>", then the
# digest line), and its ledger line, <tag> <tag object> <commit> sha256:<digest>, is appended to RELEASES,
# which tag-push.yml carries to a pull request. It pushes nothing: tag-push.yml takes the tags and pushes them
# together, never moving one, and `task ledger` holds each line to origin's tag when that pull request runs.
#
# Each refusal is one line on stderr that begins "release-tags:" and exits 1.
set -eu
GIT_NO_REPLACE_OBJECTS=1
export GIT_NO_REPLACE_OBJECTS
red() { echo "release-tags: $*" >&2; exit 1; }
usage="usage: sh gate/release-tags.sh <name>[,<name>...] <name>/v<version>@<64 hex>[,...] | --plan-only <name>[,<name>...]"
plan_only=""
if [ "${1:-}" = --plan-only ]; then
  plan_only=yes
  shift
  [ $# -le 1 ] || red "$usage"
fi
[ $# -le 2 ] || red "$usage"
only="${1:-}"
expect="${2:-}"
names=" "
case "$only" in
  "") red "no plugin named: a release names its plugins, each by its folder name under plugins/" ;;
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

# The list's form, before any plan. The characters first, so a newline cannot hand grep a second line to match.
[ -n "$plan_only" ] || case "$expect" in
  "") red "no digest is expected: a release names each bundle's, <name>/v<version>@<64 hex>, a comma between them" ;;
  *[!a-z0-9./@,-]*) red "the list of expected digests holds a character no tag or digest has" ;;
  ,*|*,|*,,*) red "the list of expected digests holds an empty entry" ;;
esac

plans="$(mktemp)"
wanted="$(mktemp)"
trap 'rm -f "$plans" "$wanted"' EXIT HUP INT TERM
ifs="$IFS"; IFS=,
for entry in $expect; do
  printf '%s\n' "$entry" | grep -q -x -E '[a-z0-9][a-z0-9-]*/v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)@[0-9a-f]{64}' ||
    red "the expected digest '$entry' is not <name>/v<version>@<64 hex>"
  case "$names" in *" ${entry%%/*} "*) ;; *) red "the expected digest '$entry' is of a plugin the release does not name" ;; esac
  if awk -v t="${entry%@*}" '$1 == t { named = 1 } END { exit !named }' "$wanted"; then red "${entry%@*} is expected twice"; fi
  printf '%s sha256:%s\n' "${entry%@*}" "${entry#*@}" >> "$wanted"
done
IFS="$ifs"
for dir in plugins/*/*/; do
  [ -d "$dir" ] || continue
  dir="${dir%/}"
  version="${dir##*/}"; name="${dir#plugins/}"; name="${name%/*}"
  case "$names" in *" $name "*) ;; *) continue ;; esac
  case "$version" in
    [0-9]*) ;;
    *) [ -f "$dir/plugin.json" ] || continue ;;
  esac
  tag="$name/v$version"
  if awk -v t="$tag" '$1 == t { found = 1 } END { exit !found }' RELEASES; then continue; fi
  seen="$(git ls-remote origin "refs/tags/$tag" </dev/null)" || red "origin could not be read"
  [ -z "$seen" ] || continue
  said="$(sh gate/release.sh plan "$tag")" || red "the plan of $tag is red"
  echo "$said"
  line="$(printf '%s\n' "$said" | sed -n -E 's/^release: plan: [^ ]+ at [0-9a-f]+: bundle: (sha256:[0-9a-f]{64})$/\1/p')"
  [ -n "$line" ] || red "the plan of $tag printed no bundle line"
  printf '%s %s\n' "$tag" "$line" >> "$plans"
done
[ -s "$plans" ] || red "no bundle to release: every version folder of $only has a RELEASES line or a tag on origin"

[ -z "$plan_only" ] || exit 0

# The whole set, before the first tag.
differs="$(awk '
  NR == FNR { want[$1] = $2; next }
  !($1 in want) { print $1 " planned and not expected"; next }
  want[$1] != $2 { print $1 " planned " $2 ", expected " want[$1] }
  { delete want[$1] }
  END { for (tag in want) print tag " expected and not planned" }
' "$wanted" "$plans")"
[ -z "$differs" ] || red "no tag is made, the bundles planned are not the digests expected: $(printf '%s' "$differs" | tr '\n' ';')"

commit="$(git rev-parse --verify 'HEAD^{commit}')"
git config user.name "github-actions[bot]"
git config user.email "41898282+github-actions[bot]@users.noreply.github.com"
while read -r tag digest; do
  git tag -a "$tag" -m "${tag%%/*} v${tag#*/v}" -m "bundle: $digest"
  printf '%s %s %s %s\n' "$tag" "$(git rev-parse "refs/tags/$tag")" "$commit" "$digest" >> RELEASES
  echo "release-tags: made $tag"
done < "$plans"
