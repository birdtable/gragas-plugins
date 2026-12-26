#!/bin/sh
# sh gate/plugins-plants.sh: each folder of gate/testdata/plugins is a plant, a plugin that must be
# red in the `plugins` member, with the line it must be red with in its `expect` file. A plant's
# Go sources are kept as go.mod.txt and main.go.txt so no module of the workspace holds them;
# they are copied to a temporary folder without the .txt. A plant that passes, or is red for another
# reason, is red here.
# A folder with a `control` file instead of `expect` is a clean control: it must pass, with that line.
# Then the workspace case: the clean control with a go.work at its root that lists the fixture and a
# module the tree lacks, so a build that reads it fails. It must still pass with the control's line,
# so the member never builds against a workspace. Each case runs with GOWORK unset, as a person's shell
# has it (the hooks set GOWORK=off, which would hide a build that reads go.work).
# Env, from the Taskfile: GO_PIN and GRAGAS_PIN.
# A plant with a `carry` file names a bundle of it (plugins/<name>/<version>) that carries the plugin.wasm the
# pinned Go builds from the clean control's source, as a released bundle carries the bytes it was released with.
# The released-* plants hold a source that has changed since, and a RELEASES file: the
# bundle it names is tested with the bytes it carries (released-control), one it does not name is built from
# today's source and red at C3 (released-unnamed), and one it names that carries no plugin.wasm is red
# (released-no-wasm).
# unreleased-carry is a control: a bundle RELEASES does not name that carries the clean control's build, which is
# the build of its source, so the committed bytes equal the member's build and it passes.
# A plant with a `stale` file names a bundle of it that carries the plugin.wasm built from released-unnamed's source,
# which builds other bytes: stale-wasm holds the clean control's source and manifest, so the fresh build passes C3,
# and the member must be red on the committed plugin.wasm alone.
# A plant with a `link` file names a bundle whose plugin.wasm is a symlink, to the clean control's build outside the
# bundle: the bytes it names are the right ones, so symlinked-wasm is red on the link alone.
# A plant with a `symlink` file names paths of it, one to a line, that are moved outside the case and linked back:
# symlinked-yaml links a bundle's plugin.json, symlinked-testdata a file under its testdata, symlinked-bundle
# the bundle folder itself, symlinked-source a module's main.go, symlinked-plugin the plugin folder, and
# symlinked-plugins the plugins folder. Each holds the clean control's source and bundle, so it is red on the
# link alone, in the one walk the member makes over plugins/ before it reads anything.
# A plant with a `red` file is run as a hand run on a red/ branch runs the member (PLUGINS_RED=1, the Taskfile's
# plugins-red); every other plant is run as the PR's checks, the drain and the landing run it. The new-bundle plants
# hold one bundle no RELEASES line names, with no case and no recording: new-bundle-hard is red at C18 without the
# switch and new-bundle-red passes with it; recordless-bundle-red holds a case and no recording, and passes the same
# way; findings-bundle-red provides findings too, so C19 is accepted with C18; bad-case-red holds a case that is not
# JSON, and is red at C6 even on red/; released-bundle-red is named by RELEASES, with no case, and is red at C18
# even on red/: a released bundle is never accepted so.
# older-form-red holds a manifest.json beside its plugin.json, two-versions-red a second version folder and
# two-versions-v-red one whose name begins with v: each is
# refused before a bundle is read.
# A plant with a `git` file is made a repository, its change/ folder laid over the base commit; one with an `event`
# file runs as the push to main that file describes. The bundle contracts: contract-five-red and no-contract-red are
# refused; of the not-moved plants, each on contract 3, the control is untouched and named on the list, -changed-red is
# touched by the change, -longer-red adds a second one, and -no-base-red is a push whose before is all zeros.
# not-moved-harness-control is an untouched harness bundle on 3: it passes, counted as a harness bundle in the base
# too, so gate/harness-plugins' lines, a name and then why, are read by their first word.
# name-tool-differ-red is the clean control with another tool than its name and folder.
# The harness road (gate/plugin-road.sh): harness-control is a harness bundle gate/harness-plugins names, taken in and
# not run through plugin test. harness-tool-field-red holds a tool's field and harness-digest-red a digest that is not
# the module's, each refused by `plugin add`; tool-says-harness-red is a tool that calls itself a harness to leave
# plugin test; listed-name-tool-red is a named plugin that is a tool; unknown-kind-red goes to plugin test and is red.
set -eu
raw="$(mktemp -d)"; tmp="$(cd "$raw" && pwd -P)"
trap 'rm -rf "$tmp"' EXIT
# The account's state folder (gragas#2361): the caller's XDG_STATE_HOME names a file, so a gragas that takes
# its lock or writes its run log there cannot (a second gragas holding that lock would red it the same way).
# Each case below must come out as it does with the pinned gragas in a state folder of its own, and the
# file must be as it was at the end.
printf 'not a folder\n' > "$tmp/account-state"
XDG_STATE_HOME="$tmp/account-state"
export XDG_STATE_HOME
bad=0
mkdir -p "$tmp/.carry"
cp -R gate/testdata/plugins/clean-control/. "$tmp/.carry/"
find "$tmp/.carry" -name '*.txt' -exec sh -c 'for f; do mv "$f" "${f%.txt}"; done' sh {} +
mkdir -p "$tmp/.stale"
cp -R gate/testdata/plugins/released-unnamed/. "$tmp/.stale/"
find "$tmp/.stale" -name '*.txt' ! -name expect -exec sh -c 'for f; do mv "$f" "${f%.txt}"; done' sh {} +
for p in gate/testdata/plugins/*/; do
  case="$(basename "$p")"
  mkdir -p "$tmp/$case"
  cp -R "$p/." "$tmp/$case/"
  find "$tmp/$case" -name '*.txt' ! -name expect -exec sh -c 'for f; do mv "$f" "${f%.txt}"; done' sh {} +
  if [ -f "$p/carry" ]; then
    into="$(cat "$p/carry")"
    rm -f "$tmp/$case/carry"
    if ! out="$(sh gate/build-wasm.sh "$tmp/.carry/plugins/fixture" "$tmp/$case/$into/plugin.wasm" 2>&1)"; then
      echo "plugins-plants: $case: the clean control's .wasm, which $into carries, does not build:" >&2; echo "$out" >&2; bad=1; continue
    fi
  fi
  if [ -f "$p/stale" ]; then
    into="$(cat "$p/stale")"
    rm -f "$tmp/$case/stale"
    if ! out="$(sh gate/build-wasm.sh "$tmp/.stale/plugins/fixture" "$tmp/$case/$into/plugin.wasm" 2>&1)"; then
      echo "plugins-plants: $case: the stale .wasm, which $into carries, does not build:" >&2; echo "$out" >&2; bad=1; continue
    fi
  fi
  if [ -f "$p/link" ]; then
    into="$(cat "$p/link")"
    rm -f "$tmp/$case/link"
    if ! out="$(sh gate/build-wasm.sh "$tmp/.carry/plugins/fixture" "$tmp/$case.linked.wasm" 2>&1)"; then
      echo "plugins-plants: $case: the clean control's .wasm, which $into links to, does not build:" >&2; echo "$out" >&2; bad=1; continue
    fi
    ln -s "$tmp/$case.linked.wasm" "$tmp/$case/$into/plugin.wasm"
  fi
  if [ -f "$p/symlink" ]; then
    # Each path it names (a file or a folder of a bundle) is moved outside the case and linked back, so the
    # bytes it names are the right ones and the plant is red on the link alone.
    rm -f "$tmp/$case/symlink"
    while IFS= read -r at; do
      [ -n "$at" ] || continue
      mkdir -p "$(dirname "$tmp/$case.away/$at")"
      mv "$tmp/$case/$at" "$tmp/$case.away/$at"
      ln -s "$tmp/$case.away/$at" "$tmp/$case/$at"
    done < "$p/symlink"
  fi
  if [ -f "$p/git" ]; then
    # The case as a repository: what stands outside change/ is the base, on origin/main, and change/ is this change.
    rm -f "$tmp/$case/git"
    if [ -d "$p/change" ]; then mv "$tmp/$case/change" "$tmp/$case.change"; fi
    w="$tmp/$case"
    if ! { git init -q -b main "$w" && git -C "$w" config user.name plant && git -C "$w" config user.email plant@example.org &&
      git -C "$w" add -A -- plugins && git -C "$w" commit -q -m base && git -C "$w" update-ref refs/remotes/origin/main HEAD; }; then
      echo "plugins-plants: $case: its base commit was not made" >&2; bad=1; continue
    fi
    if [ -d "$p/change" ]; then cp -R "$tmp/$case.change/." "$w/"; fi
  fi
  # The event a run is for is the plant's alone, never the one this member runs under: none, or the push to main
  # its `event` file holds.
  event="" ref="" payload=""
  if [ -f "$p/event" ]; then
    event=push ref=refs/heads/main payload="$tmp/$case.event.json"
    mv "$tmp/$case/event" "$payload"
  fi
  redswitch=""
  if [ -f "$p/red" ]; then
    rm -f "$tmp/$case/red"
    redswitch=1
  fi
  if [ -f "$p/control" ]; then
    # A clean control: a bundle whose manifest holds the digest of the pinned build, which the member
    # must pass with the line in `control`. It holds the build flags and the pinned Go to the digest.
    want="$(cat "$p/control")"
    rm -f "$tmp/$case/control"
    if out="$(env -u GOWORK GITHUB_EVENT_NAME="$event" GITHUB_REF="$ref" GITHUB_EVENT_PATH="$payload" PLUGINS_RED="$redswitch" sh gate/plugins.sh "$tmp/$case" 2>&1)" && printf '%s\n' "$out" | grep -F -q -- "$want"; then
      echo "plugins-plants: $case passes as the clean control: $(printf '%s\n' "$out" | grep -F -- "$want" | head -n 1)"
    else
      echo "plugins-plants: $case is the clean control and must pass with \"$want\":" >&2; echo "$out" >&2; bad=1
    fi
    continue
  fi
  want="$(cat "$p/expect")"
  rm -f "$tmp/$case/expect"
  if out="$(env -u GOWORK GITHUB_EVENT_NAME="$event" GITHUB_REF="$ref" GITHUB_EVENT_PATH="$payload" PLUGINS_RED="$redswitch" sh gate/plugins.sh "$tmp/$case" 2>&1)"; then
    echo "plugins-plants: $case passed, and it must be red" >&2; bad=1
  elif printf '%s\n' "$out" | grep -F -q -- "$want"; then
    echo "plugins-plants: $case is red as planted: $(printf '%s\n' "$out" | grep -F -- "$want" | head -n 1)"
  else
    echo "plugins-plants: $case is red, but not with \"$want\":" >&2; echo "$out" >&2; bad=1
  fi
done

# red_skips: the function of gate/plugins.sh that accepts a failed check on a red/ push, run over each document of
# gate/testdata/red-skips/<case>/doc.json (a `plugin test --json` output) for a bundle that holds no case and no
# recording, or one case when the folder has a `hascase` file. `want` is "accepted: C18" (the checks it prints) or
# "refused". The pinned gragas names every check as it does, so only a document made here can hold a renamed or a
# renumbered one, a check outside the table, a failed check the read cannot parse (the count of "failed" statuses
# then differs from the checks read), a bundle that holds a case, or a document that is no document.
sed -n '/^red_skips() {$/,/^}$/p' gate/plugins.sh > "$tmp/red_skips.sh"
if [ ! -s "$tmp/red_skips.sh" ]; then
  echo "plugins-plants: red_skips is not in gate/plugins.sh" >&2; bad=1
fi
for p in gate/testdata/red-skips/*/; do
  case="$(basename "$p")"
  b="$tmp/red-skips-$case"
  mkdir -p "$b/testdata"
  if [ -f "$p/hascase" ]; then mkdir -p "$b/testdata/cases/1"; fi
  rc=0
  got="$(sh -c '. "$1"; red_skips "$2" "$(cat "$3")"' sh "$tmp/red_skips.sh" "$b" "$p/doc.json" 2>/dev/null)" || rc=$?
  if [ "$rc" = 0 ]; then got="accepted:$got"; else got="refused"; fi
  if [ "$got" = "$(cat "$p/want")" ]; then
    echo "plugins-plants: red_skips $case: $got"
  else
    echo "plugins-plants: red_skips $case is \"$got\", and must be \"$(cat "$p/want")\"" >&2; bad=1
  fi
done

# clean-wasm: the clean control's module, built through gate/build-wasm.sh from two folders of different names, gives
# one digest, and the file holds nothing of the folder it was built in. The folder name is a made-up word (never a
# word of the names list), so a build that writes its directory into the file holds the word in its bytes.
word="mzpkqvtxrhbwdlfs"
for side in a b; do
  mkdir -p "$tmp/clean-wasm-$side/$word-$side/fixture"
  for n in go.mod go.sum main.go; do cp "gate/testdata/plugins/clean-control/plugins/fixture/$n.txt" "$tmp/clean-wasm-$side/$word-$side/fixture/$n"; done
  if ! out="$(sh gate/build-wasm.sh "$tmp/clean-wasm-$side/$word-$side/fixture" "$tmp/clean-wasm-$side.wasm" 2>&1)"; then
    echo "plugins-plants: clean-wasm: the build from the folder $side does not build:" >&2; echo "$out" >&2; bad=1
  fi
done
# sha_of prints a file's sha256 as 64 hex digits, and refuses (status 1, nothing printed) when shasum is not found,
# exits non-zero or prints anything else: two digests that are both missing must never compare as equal.
sha_of() {
  out="$(shasum -a 256 "$1" 2>/dev/null)" || return 1
  d="${out%% *}"
  case "$d" in "" | *[!0-9a-f]*) return 1 ;; esac
  [ "${#d}" = 64 ] || return 1
  printf '%s' "$d"
}
# The refusals of sha_of, each run: a PATH with no shasum, and a shasum that prints a digest and exits 1.
mkdir -p "$tmp/no-shasum" "$tmp/failing-shasum"
printf '#!/bin/sh\necho 0000000000000000000000000000000000000000000000000000000000000000  "$3"\nexit 1\n' > "$tmp/failing-shasum/shasum"
chmod +x "$tmp/failing-shasum/shasum"
printf 'probe' > "$tmp/sha-probe"
if ! sha_of "$tmp/sha-probe" >/dev/null; then
  echo "plugins-plants: sha_of gives no digest of a plain file with the real shasum" >&2; bad=1
fi
for fake in no-shasum failing-shasum; do
  if (PATH="$tmp/$fake"; sha_of "$tmp/sha-probe") >/dev/null 2>&1; then
    echo "plugins-plants: sha_of accepted a digest with $fake: the clean-wasm case would pass with no digest" >&2; bad=1
  else
    echo "plugins-plants: sha_of refuses with $fake"
  fi
done
# The reader of a wasm file's custom sections, built once and run as a binary: go run turns its exit 2 (a file it
# cannot read) into 1, which a file holding a banned section also gives, so the two would read as one red.
reader="$tmp/wasmsections"
if ! env -u GOFLAGS GOWORK=off GOTOOLCHAIN="$GO_PIN" go build -o "$reader" gate/wasmsections/main.go; then
  echo "plugins-plants: wasmsections: the reader of a wasm file's sections did not build" >&2; bad=1
fi
if [ -f "$tmp/clean-wasm-a.wasm" ] && [ -f "$tmp/clean-wasm-b.wasm" ]; then
  if ! da="$(sha_of "$tmp/clean-wasm-a.wasm")" || ! db="$(sha_of "$tmp/clean-wasm-b.wasm")"; then
    echo "plugins-plants: clean-wasm: shasum is missing or failed, so the digests of the two folders' builds are not known" >&2; bad=1
  elif [ "$da" = "$db" ]; then
    echo "plugins-plants: clean-wasm: two folders, one digest ($da)"
  else
    echo "plugins-plants: clean-wasm: the build holds its folder: $da from one folder, $db from the other" >&2; bad=1
  fi
  for side in a b; do
    # grep reads the bytes itself (-a), so no other program is needed; a grep that cannot read the file prints no count
    # and the case is red, and a count of 0 is grep's exit 1, which `|| true` keeps from stopping the script.
    hits="$(grep -a -c -F -- "$word" "$tmp/clean-wasm-$side.wasm" 2>/dev/null || true)"
    if [ "$hits" = 0 ]; then
      echo "plugins-plants: clean-wasm: the file built in folder $side holds the folder's name 0 times"
    else
      echo "plugins-plants: clean-wasm: the file built in folder $side holds the folder's name $hits times" >&2; bad=1
    fi
  done
  # The sections a build keeps its machine in: the function names ("name") and the DWARF (".debug_*"), which
  # -ldflags="-s -w" leaves out. The reader is gate/wasmsections, built with the pinned Go.
  rc=0
  sections="$("$reader" "$tmp/clean-wasm-a.wasm" 2>&1)" || rc=$?
  if [ "$rc" = 0 ]; then
    echo "plugins-plants: clean-wasm: the file holds no custom section named name or starting .debug_ (it holds: $(printf '%s' "$sections" | tr '\n' ' '))"
  elif [ "$rc" != 1 ]; then
    echo "plugins-plants: clean-wasm: the sections of the file could not be read (exit $rc): $(printf '%s' "$sections" | tr '\n' ' ')" >&2; bad=1
  else
    echo "plugins-plants: clean-wasm: the file holds a custom section named name or starting .debug_, where a build keeps its machine: $(printf '%s' "$sections" | tr '\n' ' ')" >&2; bad=1
  fi
fi

# wasmsections: the reader's bound on a LEB128 length is five bytes, the format's u32. A custom section whose size
# takes five bytes is read (exit 0, its name printed), and one whose size takes six is refused (exit 2, with the
# line below), so a bound moved either way is red here. Then a file that is not wasm, a malformed one, and one that
# holds a section named name, each with the exit that tells it from the others: 2, 2 and 1.
for width in 5 6; do
  case "$width" in
  5) size='\205\200\200\200\000' ;;
  *) size='\205\200\200\200\200\000' ;;
  esac
  printf "\\000asm\\001\\000\\000\\000\\000${size}\\004abcd" > "$tmp/leb-$width.wasm"
  rc=0
  out="$("$reader" "$tmp/leb-$width.wasm" 2>&1)" || rc=$?
  if [ "$width" = 5 ] && [ "$rc" = 0 ] && [ "$out" = abcd ]; then
    echo "plugins-plants: wasmsections: a section size of five bytes is read"
  elif [ "$width" = 6 ] && [ "$rc" = 2 ] && printf '%s' "$out" | grep -F -q 'a section runs past the end of the file'; then
    echo "plugins-plants: wasmsections: a section size of six bytes is refused"
  else
    echo "plugins-plants: wasmsections: a section size of $width bytes gave exit $rc and \"$out\"" >&2; bad=1
  fi
done
printf 'not wasm' > "$tmp/not-wasm.wasm"
printf '\000asm\001\000\000\000\000\005\004ab' > "$tmp/malformed.wasm"
printf '\000asm\001\000\000\000\000\005\004name' > "$tmp/banned.wasm"
for pair in not-wasm:2 malformed:2 banned:1; do
  name="${pair%%:*}"; want="${pair##*:}"
  rc=0
  "$reader" "$tmp/$name.wasm" >/dev/null 2>&1 || rc=$?
  if [ "$rc" = "$want" ]; then
    echo "plugins-plants: wasmsections: $name gives exit $rc"
  else
    echo "plugins-plants: wasmsections: $name gave exit $rc, not $want" >&2; bad=1
  fi
done

# workspace: the clean control under a go.work that a build which reads it cannot load.
w="$tmp/workspace"
mkdir -p "$w"
cp -R gate/testdata/plugins/clean-control/. "$w/"
find "$w" -name '*.txt' -exec sh -c 'for f; do mv "$f" "${f%.txt}"; done' sh {} +
want="$(cat "$w/control")"
rm -f "$w/control"
printf 'go 1.27.1\n\nuse (\n\t./plugins/fixture\n\t./missing\n)\n' > "$w/go.work"
if out="$(env -u GOWORK sh gate/plugins.sh "$w" 2>&1)" && printf '%s\n' "$out" | grep -F -q -- "$want"; then
  echo "plugins-plants: workspace passes as the clean control under a go.work it must not read: $(printf '%s\n' "$out" | grep -F -- "$want" | head -n 1)"
else
  echo "plugins-plants: workspace must pass with \"$want\": the member read the go.work at its root:" >&2; echo "$out" >&2; bad=1
fi
if [ "$(cat "$tmp/account-state")" = "not a folder" ]; then
  echo "plugins-plants: no run took the lock or wrote the run log of the caller's state folder"
else
  echo "plugins-plants: a run of the plugins member used the caller's state folder (gragas#2361)" >&2; bad=1
fi
exit "$bad"
