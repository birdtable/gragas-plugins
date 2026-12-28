#!/bin/sh
# sh gate/plugins.sh <root>: the `plugins` member. <root> holds a plugins/ folder; each plugin is
# plugins/<name>/, a Go module whose main package builds for wasip1, and each bundle is
# plugins/<name>/<version>/, holding plugin.json and testdata/ (the layout `gragas plugin test` reads).
# For each bundle it copies the folder to a temporary one, builds plugin.wasm into the copy with the
# pinned Go from the module's main package, and runs `gragas plugin test` on the copy with the
# pinned gragas. A committed plugin.wasm is replaced by that build, so the bytes tested are the ones
# the pinned tools make from the source, and it is red when its bytes are not that build's (C3 holds
# the build to the manifest's digest, so a stale committed one would pass it). With no plugin folder it passes and says so.
# A plugin folder with no bundle passes ("no bundle yet") only while RELEASES names no release of it (a tag
# <name>/v*); once RELEASES names one, a plugin that holds no bundle is red, so a released plugin keeps its bundle.
# This rule is permanent. A plugin's version does not say which plugin contract it speaks: plugin.json does.
# `plugin test` is asked for its document, and each check that did not pass is printed on its own line: its number,
# whether it failed, was not run or was not asked, its name, and why, in `plugin test`'s own words. Not ready (exit
# 4: a check that applies did not run) is red for a bundle whose version folder the base commit (below) does not
# hold, and RELEASES does not record. A folder the base holds, and a released one, stays green. A check not asked,
# for an operation the manifest does not provide, is named and is not red.
# The plugin contract, read by jq from each bundle's plugin.json (the pinned gragas speaks one, 4):
#   4          every check below
#   3          not tested. The bundle is on the list "not moved yet", printed by name with its count in every run, and is
#              never counted as passed. A harness bundle (gate/plugin-road.sh) is counted apart from the plugins that
#              have to move, so that their list can reach zero: `plugin test` does not read a harness bundle.
#   else, none red
# The list is worked out from the bundles in each run, and no file holds it. Two reds keep it honest, both against one
# base commit: a bundle on 3 whose plugin folder this change touches (any file under plugins/<name>/, its sources
# too) is red, and a list longer than the base's is red. The base is, on a push to main, the commit main was at
# before the push (the event's "before"); in a merge group, its base sha; else the merge base of origin/main and HEAD.
# A base that is missing, all zeros or not in the clone is red, never a pass. It is asked for only when a bundle is
# on 3: an empty list is no longer than any.
# A bundle of kind tool whose plugin.json names another name or tool than its folder is red: gragas releases none.
# A bundle <root>/RELEASES records (<name>/v<version> as a line's first word) is released, and is not built
# here: the module's source is the next version's, and the released folder, its manifest's wasm digest
# included, never changes (gate/ledger.sh holds it to the commit it was released from, and `task release`
# rebuilds it from its tag with that commit's pins), so a build of it from today's source is red at C3
# for every change to the plugin. It is tested with the plugin.wasm it carries, which
# C3 holds to that digest, and red when it carries none. A line that names no tag on origin is red in the
# ledger member, so a line cannot spare a bundle that was never released its build.
# Env, from the Taskfile: GO_PIN (the Go toolchain) and GRAGAS_PIN (the gragas commit).
# Each shard prints the part of the list it was dealt, so the shards' parts are the whole list; a shard with no bundle
# on 4 says it has nothing to test. The two reds are judged over the whole tree, in every shard.
# PLUGINS_SHARD=<n> (set by the Taskfile's shard tasks alone, a job of CI each): only the bundles of shard n are built
# and tested. shard_bundles deals them out by the seconds gate/shard-times.txt gives each, so that the shards take
# about as long as each other; a bundle with no row there is dealt all the same. The shards are as many as those tasks
# (shard_count), so together they cover every bundle once; one more shard is one more task and its entry in test.yml.
# Empty: every bundle.
# PLUGINS_RED=1, set by the Taskfile's plugins-red member alone (no tier runs it now; it is for a hand run on a
# red/ branch): a bundle with no RELEASES line
# whose plugin test fails only checks that want what a first push cannot carry is accepted, and says so. A
# new bundle's cases and recordings are added by a person; no workflow writes them on origin now.
# The checks are C6 (the cases) and C19 to C23 (the evidence of each operation), only when testdata/cases holds
# no case, and C18 (the recordings) when it holds no case or testdata/recordings holds no file. Any other failed
# check, or one of these where a case or a recording is there, stays red. A bundle RELEASES records is never
# accepted so, and neither is any run without PLUGINS_RED=1: the PR's checks, the drain and the landing.
set -eu
[ $# -eq 1 ] || { echo "plugins: usage: sh gate/plugins.sh <root>" >&2; exit 2; }
: "${GO_PIN:?plugins: GO_PIN is not set (run through the Taskfile)}"
: "${GRAGAS_PIN:?plugins: GRAGAS_PIN is not set (run through the Taskfile)}"
root="$(cd "$1" && pwd -P)"
# A symlink anywhere under plugins/ is refused before anything reads the tree: the plugins folder itself, a
# plugin folder, a module's sources, a bundle or a file in one. Through a link the member would build or test
# bytes the commit does not hold, and a copy keeps a link, which may dangle there and pass for a missing file.
# find does not follow links, so each is named, and none is followed to find more.
if [ -L "$root/plugins" ]; then
  echo "plugins: plugins is a symlink: the plugins folder carries its files, not links to them" >&2; exit 1
fi
if [ -d "$root/plugins" ]; then
  links="$(cd "$root/plugins" && find . -type l | sed 's|^\./|plugins/|' | LC_ALL=C sort)"
  if [ -n "$links" ]; then
    printf '%s\n' "$links" | while IFS= read -r l; do
      echo "plugins: $l is a symlink: the plugins folder carries its files, not links to them" >&2
    done
    exit 1
  fi
fi
# One form and one version. A manifest.json or a plugin.yaml is an older form, and a second version folder an older
# version: neither stands beside the newest.
older=0
for f in "$root"/plugins/*/*/manifest.json "$root"/plugins/*/*/plugin.yaml; do
  [ -e "$f" ] || continue
  echo "plugins: ${f#"$root"/}: a plugin is plugin.json and plugin.wasm: this file is of an older form" >&2; older=1
done
for d in "$root"/plugins/*/; do
  n=0
  for b in "$d"*/; do
    [ -d "$b" ] || continue
    case "$(basename "$b")" in
      [0-9]*|v[0-9]*) n=$((n+1)) ;;
      *) if [ -f "$b/plugin.json" ]; then n=$((n+1)); fi ;;
    esac
  done
  if [ "$n" -gt 1 ]; then
    echo "plugins: plugins/$(basename "$d") holds $n version folders: a plugin holds one, its newest" >&2; older=1
  fi
done
[ "$older" = 0 ] || exit 1
found=0
for d in "$root"/plugins/*/; do
  [ -d "$d" ] || continue
  found=1
done
if [ "$found" = 0 ]; then
  echo "plugins: no plugin folder yet (plugins/<name>/), so nothing is built or tested"
  exit 0
fi
raw="$(mktemp -d)"; tmp="$(cd "$raw" && pwd -P)"
trap 'rm -rf "$tmp"' EXIT
# The tags the ledger records, one to a line, as gate/ledger.sh reads them: a blank line or a comment is none.
: > "$tmp/released"
if [ -f "$root/RELEASES" ]; then
  grep -v -E '^(#|$)' "$root/RELEASES" | awk '{ print $1 }' > "$tmp/released" || true
fi
# go run turns every exit of the program into 1, and plugin test's "not ready" (4) must be told from red,
# so the pinned gragas is built once, by the pinned Go, and run as a program.
mkdir -p "$tmp/bin"
env GOTOOLCHAIN="$GO_PIN" GOFLAGS=-mod=mod GOWORK=off GOPRIVATE=github.com/birdtable GOBIN="$tmp/bin" go install "github.com/birdtable/gragas/cmd/gragas@$GRAGAS_PIN" || { echo "plugins: the pinned gragas could not be built" >&2; exit 1; }
# The pinned gragas runs in a state folder of its own: its lock is the machine's, and a run in the account's
# state folder would red another agent's gragas, and write the account's run log (gragas#2361).
mkdir -m 700 "$tmp/state"
printf 'version: 1\nprograms:\n  git: %s\n' "$(command -v git)" > "$tmp/settings.yaml"
chmod 600 "$tmp/settings.yaml"
bad=0
# shard_count <Taskfile>: how many shards CI runs, one per task that sets PLUGINS_SHARD. It is written nowhere else.
shard_count() {
  grep -c '^      - cmd: env -u PLUGINS_RED PLUGINS_SHARD=[0-9][0-9]* ' "$1"
}
# shard_bundles <times file> <shard> <shard count>: reads every bundle's <name>/<version>, one to a line, and prints
# those of that shard (counted from 1). Heaviest first, each bundle goes to the shard that is lightest so far, the
# lower number when two are as light; bundles of one weight go in the order of their names. Every job of a commit
# reads the same names and table, so each deals the same way.
shard_bundles() {
  LC_ALL=C awk -v want="$2" -v of="$3" '
    FILENAME != "-" {
      if ($0 !~ /^(#|$)/) {
        s = $2 + 0; p = $1; sub(/\/.*/, "", p); row[$1] = s
        if (s > top[p]) top[p] = s
        if (s > most) most = s
      }
      next
    }
    {
      p = $1; sub(/\/.*/, "", p); n++; name[n] = $1
      weight[n] = ($1 in row) ? row[$1] : (p in top) ? top[p] : most + 0
    }
    END {
      for (i = 2; i <= n; i++) {
        x = name[i]; y = weight[i]
        for (j = i - 1; j >= 1 && (weight[j] < y || (weight[j] == y && name[j] > x)); j--) {
          name[j + 1] = name[j]; weight[j + 1] = weight[j]
        }
        name[j + 1] = x; weight[j + 1] = y
      }
      for (i = 1; i <= n; i++) {
        best = 1
        for (s = 2; s <= of; s++) if (load[s] + 0 < load[best] + 0) best = s
        load[best] += weight[i]
        if (best == want) print name[i]
      }
    }' "$1" -
}
shards=0
if [ -n "${PLUGINS_SHARD:-}" ]; then
  shards="$(shard_count "$(dirname "$0")/../Taskfile.yml")" || { echo "plugins: Taskfile.yml has no task that sets PLUGINS_SHARD" >&2; exit 2; }
  case "$PLUGINS_SHARD" in
    0* | *[!0-9]*) echo "plugins: PLUGINS_SHARD is ${PLUGINS_SHARD}, not 1 to $shards or empty" >&2; exit 2 ;;
  esac
  [ "$PLUGINS_SHARD" -le "$shards" ] || { echo "plugins: PLUGINS_SHARD is ${PLUGINS_SHARD}, not 1 to $shards or empty" >&2; exit 2; }
  for b in "$root"/plugins/*/*/; do
    [ -f "$b/plugin.json" ] || continue
    printf '%s/%s\n' "$(basename "$(dirname "$b")")" "$(basename "$b")"
  done > "$tmp/bundles"
  shard_bundles "$(dirname "$0")/shard-times.txt" "$PLUGINS_SHARD" "$shards" < "$tmp/bundles" > "$tmp/mine" ||
    { echo "plugins: the bundles of shard ${PLUGINS_SHARD} could not be dealt" >&2; exit 2; }
fi
# red_skips <bundle folder> <plugin test --json output>: succeeds, and prints what it accepts, only when
# every failed check is one PLUGINS_RED allows for this bundle. A check is read as {"n":18,"name":...,"status":
# "failed"} and is accepted only by its number AND the name the pinned gragas gives that number, so a later pin
# that renumbers or renames a check is red until this table is read again. The count of "failed" statuses in the
# document must equal the count of checks read: a failed check that did not parse (a field between name and
# status, an escaped quote in a name) leaves the two unequal, and the bundle is red. A document it cannot read
# names no check, and is red.
red_skips() {
  doc="$(printf '%s' "$2" | tr -d '\n')"
  hits="$(printf '%s' "$doc" | grep -o '"n":[[:space:]]*[0-9]*,[[:space:]]*"name":[[:space:]]*"[^"]*",[[:space:]]*"status":[[:space:]]*"failed"' || true)"
  [ -n "$hits" ] || return 1
  failed="$(printf '%s' "$doc" | grep -o '"status":[[:space:]]*"failed"' | wc -l | tr -d ' ')"
  read_n="$(printf '%s\n' "$hits" | wc -l | tr -d ' ')"
  [ "$failed" = "$read_n" ] || return 1
  nocase=0; norec=0
  [ -z "$(find "$1/testdata/cases" -mindepth 1 -maxdepth 1 2>/dev/null | head -n 1)" ] && nocase=1
  [ -z "$(find "$1/testdata/recordings" -type f 2>/dev/null | head -n 1)" ] && norec=1
  said=""
  while IFS= read -r h; do
    k="$(printf '%s' "$h" | sed 's/^"n":[[:space:]]*\([0-9]*\),.*/\1/')"
    nm="$(printf '%s' "$h" | sed 's/.*"name":[[:space:]]*"\([^"]*\)".*/\1/')"
    case "$k" in
      6) want="each request passes its schema" ;;
      18) want="entries has a recording for each tool version tested" ;;
      19) want="findings has a planted output, a clean control and a tool failure" ;;
      20) want="plan has a one-round case and a refused case with a path" ;;
      21) want="build has a golden, the mark on its first line and a refused option" ;;
      22) want="rank has a pair each for tighter, weaker and same, and a swap swaps the answer" ;;
      23) want="a build's files, recorded, read back as the same entries" ;;
      *) return 1 ;;
    esac
    [ "$nm" = "$want" ] || return 1
    case "$k" in
      18) [ "$nocase" = 1 ] || [ "$norec" = 1 ] || return 1 ;;
      *) [ "$nocase" = 1 ] || return 1 ;;
    esac
    said="$said C$k"
  done <<EOF
$hits
EOF
  printf '%s' "$said"
}
# unpassed <ref> <plugin test --json document>: one line per check that did not pass. It fails on a document that
# holds no list of checks.
unpassed() {
  jq -s -r --arg ref "$1" 'if length == 1 and (.[0].checks | type) == "array" and (.[0].checks | length) > 0 then
    .[0].checks[] | select(.status != "passed") |
    "plugins: \($ref): C\(.n) \(.status): \(.name)\(if .what then ": " + (.what | join("; ") | gsub("\n"; " ")) else "" end)"
    else error("no checks") end' "$2" 2>/dev/null
}
# judge <ref> <tag> <released 0|1> <plugin test's exit>: says what `plugin test` found, from its document in
# $tmp/doc and what it wrote beside it in $tmp/err, and sets bad=1 where that is red.
judge() {
  ref="$1"; released="$3"; rc="$4"
  readable=1
  lines="$(unpassed "$ref" "$tmp/doc")" || readable=0
  case "$rc" in
    0 | 4)
      if [ "$readable" = 0 ]; then
        echo "plugins: $ref: plugin test ended $rc, and its document holds no checks:" >&2; cat "$tmp/doc" "$tmp/err" >&2; bad=1
        return 0
      fi
      [ -z "$lines" ] || printf '%s\n' "$lines"
      if [ "$rc" = 0 ]; then
        echo "plugins: $ref: plugin test passed"
        return 0
      fi
      echo "plugins: $ref: plugin test: no check failed, and a check that applies did not run (not ready, as the pinned gragas ends it)"
      [ "$released" = 0 ] || return 0
      if ! base="$(base_commit)"; then
        echo "plugins: $ref: not ready, and whether the version folder is new is not known: red, not a pass" >&2; bad=1
      elif ! git -C "$root" cat-file -e "$base:$ref/plugin.json" 2>/dev/null; then
        echo "plugins: $ref: a new version folder (not at $base) runs every check that applies: red (lines above)" >&2; bad=1
      fi
      ;;
    *)
      # Only a bundle with no RELEASES line, and only under PLUGINS_RED=1, has a failed check accepted.
      if [ "$released" = 0 ] && [ "${PLUGINS_RED:-}" = 1 ] && skipped="$(red_skips "$tmp/$ref" "$(cat "$tmp/doc")")"; then
        echo "plugins: $ref: skipped on a red/ branch:$skipped fail for want of a case or a recording, and no RELEASES line names $2: CI writes them on the branch"
      else
        echo "plugins: $ref: plugin test is red (exit $rc):" >&2
        if [ "$readable" = 1 ]; then printf '%s\n' "$lines" >&2; cat "$tmp/err" >&2; else cat "$tmp/doc" "$tmp/err" >&2; fi
        bad=1
      fi ;;
  esac
}
# contract_of <plugin.json>: 4, 3, none, unreadable, or the value the file holds, as JSON.
contract_of() {
  jq -s -r 'if length == 1 and (.[0] | type) == "object" then
    (.[0].contract | if . == 4 then "4" elif . == 3 then "3" elif . == null then "none" else tojson end)
    else "unreadable" end' "$1" 2>/dev/null || echo unreadable
}
# base_commit: prints the commit the change and the list are held against (the header says which), or says why there
# is none and fails.
base_commit() {
  ref=""
  from="the merge base of origin/main and HEAD"
  if [ "$(git -C "$root" rev-parse --show-toplevel 2>/dev/null)" != "$root" ]; then
    echo "plugins: $root is not the top of a git work tree" >&2; return 1
  fi
  if [ "${GITHUB_EVENT_NAME:-}" = push ] && [ "${GITHUB_REF:-}" = refs/heads/main ]; then
    from="the event's before, the commit main was at before this push"
    ref="$(jq -r '.before // ""' "${GITHUB_EVENT_PATH:-/dev/null}" 2>/dev/null)" || ref=""
  elif [ "${GITHUB_EVENT_NAME:-}" = merge_group ]; then
    from="the merge group's base sha"
    ref="$(jq -r '.merge_group.base_sha // ""' "${GITHUB_EVENT_PATH:-/dev/null}" 2>/dev/null)" || ref=""
  else
    ref="$(git -C "$root" merge-base origin/main HEAD 2>/dev/null)" || ref=""
  fi
  case "$ref" in
    *[!0]*) ;;
    *) echo "plugins: no base commit: $from is missing or all zeros" >&2; return 1 ;;
  esac
  git -C "$root" rev-parse -q --verify "$ref^{commit}" 2>/dev/null ||
    { echo "plugins: no base commit: $from, $ref, is not a commit of this clone" >&2; return 1; }
}
# hold_to_base: the two reds of the list "not moved yet" ($tmp/notmoved, "<name>/<version> <tool|harness>" lines).
hold_to_base() {
  base="$(base_commit)" || return 1
  # To files first, so that a git that fails is not read as no change.
  git -C "$root" diff -z --name-only --no-renames "$base" -- plugins > "$tmp/diff.z" || return 1
  git -C "$root" ls-files -z --others --exclude-standard -- plugins >> "$tmp/diff.z" || return 1
  # The caller tests this function with `||`, which turns set -e off in it: every step checks its own exit code.
  tr '\000' '\n' < "$tmp/diff.z" > "$tmp/diff.lines" || return 1
  sed -n 's|^plugins/\([^/]*\)/.*|\1|p' "$tmp/diff.lines" > "$tmp/touched.all" || return 1
  LC_ALL=C sort -u "$tmp/touched.all" > "$tmp/touched" || return 1
  held=0
  while IFS= read -r line; do
    at="${line% *}"
    rc=0; grep -q -x -F -- "${at%%/*}" "$tmp/touched" || rc=$?
    case "$rc" in
      0) echo "plugins: plugins/$at: this change touches plugins/${at%%/*}/ and the bundle is not on plugin contract 4: a plugin that is changed is moved" >&2; held=1 ;;
      1) ;;
      *) return 1 ;;
    esac
  done < "$tmp/notmoved"
  git -C "$root" ls-tree -r -z --name-only "$base" -- plugins > "$tmp/base.z" || return 1
  tr '\000' '\n' < "$tmp/base.z" > "$tmp/base.lines" || return 1
  rc=0; grep -E '^plugins/[^/]+/[^/]+/plugin\.json$' "$tmp/base.lines" > "$tmp/base.bundles" || rc=$?
  [ "$rc" -le 1 ] || return 1
  was_tool=0; was_harness=0
  while IFS= read -r at; do
    git -C "$root" show "$base:$at" > "$tmp/base.json" || return 1
    [ "$(contract_of "$tmp/base.json")" = 3 ] || continue
    n="${at#plugins/}"; n="${n%%/*}"
    if jq -e '.kind == "harness"' "$tmp/base.json" >/dev/null && awk -v n="$n" '$1 == n { found = 1 } END { exit !found }' "$(dirname "$0")/harness-plugins"; then
      was_harness=$((was_harness+1))
    else
      was_tool=$((was_tool+1))
    fi
  done < "$tmp/base.bundles"
  for kind in tool harness; do
    # grep -c ends 1 on a count of 0, and 2 on an error.
    rc=0; now="$(grep -c " $kind\$" "$tmp/notmoved")" || rc=$?
    [ "$rc" -le 1 ] || return 1
    case "$kind" in tool) was="$was_tool" ;; *) was="$was_harness" ;; esac
    if [ "$now" -gt "$was" ]; then
      echo "plugins: the list of $kind bundles not moved yet is longer than at $base: $now, and it was $was" >&2; held=1
    fi
  done
  return "$held"
}
: > "$tmp/notmoved"
for b in "$root"/plugins/*/*/; do
  [ -f "$b/plugin.json" ] || continue
  [ "$(contract_of "$b/plugin.json")" = 3 ] || continue
  name="$(basename "$(dirname "$b")")"
  if ! road="$(sh "$(dirname "$0")/plugin-road.sh" "${b%/}" "$name" 2>&1)"; then
    echo "plugins: plugins/$name/$(basename "$b"): $road" >&2; bad=1; road=tool
  fi
  [ "$road" = harness ] || road=tool
  printf '%s/%s %s\n' "$name" "$(basename "$b")" "$road" >> "$tmp/notmoved"
done
if [ -s "$tmp/notmoved" ]; then
  hold_to_base || { echo "plugins: the list of bundles not moved yet did not hold against its base: red, not a pass" >&2; bad=1; }
fi
# listed <tool|harness>: "<count>: <name>/<version> ..." of that kind, of the shard's part when this is a shard.
listed() {
  sed -n "s| $1\$||p" "$tmp/notmoved" | LC_ALL=C sort > "$tmp/listed"
  if [ -n "${PLUGINS_SHARD:-}" ]; then
    { grep -x -F -f "$tmp/mine" "$tmp/listed" || true; } > "$tmp/listed.mine"
    mv "$tmp/listed.mine" "$tmp/listed"
  fi
  printf '%s:' "$(wc -l < "$tmp/listed" | tr -d ' ')"
  while IFS= read -r l; do printf ' %s' "$l"; done < "$tmp/listed"
}
part="${PLUGINS_SHARD:+, shard $PLUGINS_SHARD of $shards}"
echo "plugins: not moved yet (plugin contract 3, not tested$part): $(listed tool)"
echo "plugins: not moved yet, harness bundles (\`plugin test\` doesn't read a harness bundle$part): $(listed harness)"
tested=0
for d in "$root"/plugins/*/; do
  name="$(basename "$d")"
  if [ ! -f "$d/go.mod" ]; then
    echo "plugins: plugins/$name has no go.mod: a plugin folder is a Go module" >&2; bad=1; continue
  fi
  n=0
  for b in "$d"*/; do
    [ -f "$b/plugin.json" ] || continue
    n=$((n+1))
    v="$(basename "$b")"
    if [ -n "${PLUGINS_SHARD:-}" ] && ! grep -q -x -F -- "$name/$v" "$tmp/mine"; then continue; fi
    ref="plugins/$name/$v"
    # gragas releases a plugin of kind tool only when its name, its tool and its folder are one word.
    if ! jq -s -e --arg n "$name" 'length == 1 and (.[0] | .kind != "tool" or (.name == $n and .tool == $n))' "$b/plugin.json" >/dev/null 2>&1; then
      echo "plugins: $ref: a tool plugin's name, tool and folder are one word, and plugin.json's name or tool is not $name" >&2; bad=1
    fi
    contract="$(contract_of "$b/plugin.json")"
    case "$contract" in
      4) ;;
      3) continue ;;
      none) echo "plugins: $ref: plugin.json names no contract: a bundle is on 4, or on 3 and not moved yet" >&2; bad=1; continue ;;
      *) echo "plugins: $ref: plugin.json's contract is $contract: a bundle is on 4, or on 3 and not moved yet" >&2; bad=1; continue ;;
    esac
    tested=$((tested+1))
    mkdir -p "$tmp/$ref"
    cp -R "$b/." "$tmp/$ref/"
    released=0
    if grep -q -x -F -- "$name/v$v" "$tmp/released"; then
      released=1
      # Released: tested as released, with the plugin.wasm the folder carries, which C3 holds to the
      # manifest's digest; every other check runs at today's GRAGAS_PIN.
      if [ ! -f "$tmp/$ref/plugin.wasm" ]; then
        echo "plugins: $ref: released as $name/v$v (RELEASES), and the folder carries no plugin.wasm: a released bundle is tested with the bytes it was released with" >&2; bad=1; continue
      fi
      echo "plugins: $ref: released as $name/v$v (RELEASES): tested with the plugin.wasm it carries, not built from today's source"
    else
      # The committed plugin.wasm is set aside, not tested: C3 holds the fresh build to the manifest's digest,
      # and the committed bytes are held to that build below, so a stale one under a right manifest is red.
      committed=""
      if [ -f "$tmp/$ref/plugin.wasm" ]; then
        committed="$tmp/$ref.committed.wasm"
        mv "$tmp/$ref/plugin.wasm" "$committed"
      fi
      # build-wasm.sh builds with GOWORK=off: the bundle is built against the tags its go.mod requires, as
      # a user builds it, never against the workspace's local modules, which go.work lists and which may
      # hold other bytes. It names GOPRIVATE itself, since gate/clean-env.sh drops the
      # caller's, and it refuses a go env that changes the bytes.
      if ! out="$(sh gate/build-wasm.sh "$d" "$tmp/$ref/plugin.wasm" 2>&1)"; then
        echo "plugins: $ref: the .wasm does not build:" >&2; echo "$out" >&2; bad=1; continue
      fi
      if [ -n "$committed" ] && ! cmp -s "$committed" "$tmp/$ref/plugin.wasm"; then
        echo "plugins: $ref: the committed plugin.wasm is not what the pinned Go builds: rebuild it with gate/build-wasm.sh and commit it with the manifest's digest" >&2; bad=1
      fi
      # The digest of this build, green or red: `plugin test` names the first difference alone, so a manifest's
      # stale digest may not be in what it prints.
      if ! sum="$(shasum -a 256 "$tmp/$ref/plugin.wasm")" || ! printf '%s\n' "${sum%% *}" | grep -q -x -E '[0-9a-f]{64}'; then
        echo "plugins: $ref: the built plugin.wasm could not be summed" >&2; bad=1; continue
      fi
      echo "plugins: $ref: built sha256:${sum%% *}"
    fi
    # A harness bundle is not run through `plugin test`, which reads a tool's manifest alone: its checks are LOST
    # for it, not made elsewhere. What is left is that gragas takes the bundle in (`plugin add`, into a throwaway
    # project) and lists it. A bundle built here has the plugin.wasm of the pinned Go's build above; a RELEASED one is
    # not built, and `plugin add` holds the plugin.wasm it carries to its manifest's digest.
    if ! road="$(sh "$(dirname "$0")/plugin-road.sh" "$tmp/$ref" "$name" 2>&1)"; then
      echo "plugins: $ref: $road" >&2; bad=1; continue
    fi
    if [ "$road" = harness ]; then
      root_h="$tmp/harness-$name-$v"
      out=""
      if git init -q "$root_h" &&
        out="$(cd "$root_h" && GRAGAS_CONFIG="$tmp/settings.yaml" XDG_STATE_HOME="$tmp/state" "$tmp/bin/gragas" plugin add "$tmp/$ref" --apply 2>&1)" &&
        out="$(cd "$root_h" && env -u COLUMNS GRAGAS_CONFIG="$tmp/settings.yaml" XDG_STATE_HOME="$tmp/state" "$tmp/bin/gragas" plugin list 2>&1)" &&
        printf '%s\n' "$out" | grep -q -E 'sha256:[0-9a-f]{64}'; then
        echo "plugins: $ref: a harness plugin: gragas took it in; plugin test does not read one and was not run"
      else
        echo "plugins: $ref: a harness plugin gragas does not take in:" >&2; echo "$out" >&2; bad=1
      fi
      continue
    fi
    rc=0
    (cd "$tmp" && XDG_STATE_HOME="$tmp/state" "$tmp/bin/gragas" plugin test "$ref" --json >"$tmp/doc" 2>"$tmp/err") || rc=$?
    judge "$ref" "$name/v$v" "$released" "$rc"
  done
  if [ "$n" -eq 0 ]; then
    # The rule: a plugin folder with no bundle passes only while RELEASES names no release of it (a tag
    # <name>/v<version>). Once one is recorded, a missing bundle is red.
    rel=0
    grep -q -E -- "^$name/v[0-9]" "$tmp/released" || rel=$?
    case "$rel" in
      0)
      echo "plugins: plugins/$name holds no bundle (plugins/$name/<version>/plugin.json), and RELEASES names a release of it: a released plugin keeps its bundle" >&2; bad=1
        ;;
      1)
      echo "plugins: plugins/$name: no bundle yet, and RELEASES names no release of it"
        ;;
      *) echo "plugins: plugins/$name: grep of RELEASES ended $rel, so the rule is not decided" >&2; bad=1 ;;
    esac
  fi
done
if [ "$tested" = 0 ]; then
  echo "plugins: nothing to test${part}: no bundle here is on plugin contract 4"
fi
exit "$bad"
