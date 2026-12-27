#!/usr/bin/env bash
# The road of a project that is on a published rulebook today, up to the release made here as 4.0.0. It ends red by
# itself; every point runs even where an earlier one failed. No released gragas can open 3.0.0, so it is on 2.0.0.
#   a  the new gragas on it: check says where the way on stands, and upgrade is refused and changes nothing.
#   b  the steps of that way as the release notes of 0.7.0 give them, and nothing beside them: the lock deleted,
#      content_hash and key taken out of the pin, init with the new version as a plan, the line to approval it names,
#      init again, then --apply, then the lines it prints; check judges, and the own rule, waiver and setting are
#      still there. The same files set up anew on 4.0.0 end the same way: nothing is lost by the road, nothing added.
#   c  today's released gragas where 4.0.0 is simply there: it changes nothing, and the old pin still works.
# The projects are set up with today's released gragas. They follow a bare copy of the published rulebook on this
# machine, so that 4.0.0 can be added beside the published releases.
#
# Approves plugins, so it refuses any machine but a GitHub-hosted runner.
[ "${GITHUB_ACTIONS:-}" = true ] && [ "${RUNNER_ENVIRONMENT:-}" = github-hosted ] ||
  { echo "this runs on a GitHub-hosted runner alone"; exit 2; }
set -euo pipefail
GRAGAS_SHA=${1:-} RULEBOOK_SHA=${2:-} today=${3:-}
[[ $today =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || { echo "::error::the third argument is today's released gragas, v<version>"; exit 2; }
# shellcheck source=lib.sh
. .github/ci/trial/lib.sh
left_out=

if [ "${PUBLISHED:-}" = 1 ]; then
  # What is published alone: both released gragas, and the rulebook from GitHub.
  # shellcheck source=published-lib.sh
  . .github/ci/trial/published-lib.sh
  what_a_user_has
  outside_tools
  new=$gragas next=$from published=$from
  release_of "$today" "$work/today"
  old=$work/today/gragas
else
take_plugins
RULEBOOK_VERSION=4.0.0
gragas_and_book
same_modules
tools
new=$gragas next=$from

# Today's released gragas, checked against the release's own checksum file.
archive=gragas_${today#v}_linux_amd64.tar.gz
mkdir -p "$work/today"
for file in "$archive" checksums.txt; do
  curl -fsSL -o "$work/today/$file" "https://github.com/birdtable/gragas/releases/download/$today/$file"
done
(cd "$work/today" && grep -F " $archive" checksums.txt | sha256sum -c - && tar -xzf "$archive" --strip-components=1)
old=$work/today/gragas
# Without the released gragas, nothing below would be its answer.
if ! said=$("$old" --version 2>&1) || [[ $said != *"${today#v}"* ]]; then
  echo "upgrade-road.sh: gragas $today was not installed: $said" >&2
  exit 1
fi
# gragas runs only the git it is told of, as a person would have to name it.
GRAGAS_GIT=$(command -v git)
export GRAGAS_GIT
echo "GRAGAS_GIT=$GRAGAS_GIT"
if ! "$GRAGAS_GIT" --version; then
  echo "upgrade-road.sh: the named git does not answer" >&2
  exit 1
fi

published=$work/published.git
git clone -q --bare https://github.com/birdtable/rulebook "$published"
fi

served='["golangci-lint","eslint","tsc","ast-grep","markdownlint-cli2"]'
red=0
fail() {
  echo "::error::$*"
  red=1
}

# point <name> <function> <words>...: the point in its own shell, so that its first failure ends it alone.
point() {
  local name=$1 code=0
  shift
  echo "================ $name"
  set +e
  (
    set -e
    red=0
    "$@"
    exit "$red"
  )
  code=$?
  set -e
  [ "$code" = 0 ] || fail "$name: failed"
}

# said <folder> <gragas arguments>: gg's output in $work/said.out and its exit in $ended.
said() {
  ended=0
  gg "$@" >"$work/said.out" 2>&1 || ended=$?
  cat "$work/said.out"
  echo "ended $ended: gragas ${*:2}"
}

# The parts and the kind a project names: today's gragas proposes none, so a person names them.
parts=code,docs,gates,ts,go

# setup_old <release>: a project on a published release, set up with today's gragas, then given one rule, one
# waiver and one setting of its own. Today's gragas opens no plugin of a release, so it asks for no approval and
# prints no line of a tool: the tools' configs are the person's own.
setup_old() {
  local release=$1 folder=$work/old-$1 home=$work/home-old-$1 gragas=$old
  mkdir -p "$folder/src" "$folder/rules"
  git -C "$folder" init -q -b main
  committed "$folder" empty
  git -C "$folder" branch base
  printf 'node_modules/\n' >"$folder/.gitignore"
  echo '{"name":"orchard","private":true,"type":"module"}' >"$folder/package.json"
  echo 'export const answer = 42;' >"$folder/src/answer.ts"
  echo '{"compilerOptions":{"removeComments":true},"include":["src"]}' >"$folder/tsconfig.json"
  printf 'id: own-no-debugger\nlanguage: TypeScript\nseverity: error\nrule:\n  pattern: debugger\n' >"$folder/rules/own.yml"
  printf 'ruleDirs:\n  - rules\n' >"$folder/sgconfig.yml"
  printf '# Orchard\n\nA small project.\n' >"$folder/README.md"
  # A file too long, for the waiver to cover a real finding; a Go module with a tool config of its own at the root.
  # Its first line cites the waiver's id, which the first waiver of a project gets: check reads configs and comments.
  { echo '/* eslint-disable max-lines -- w-1 */'; seq -f 'export const n%g = 1;' 1 3000; } >"$folder/src/long.ts"
  printf 'module example.invalid/orchard\n\ngo 1.24\n' >"$folder/go.mod"
  printf 'package main\n\nfunc main() {}\n' >"$folder/main.go"
  printf 'version: "2"\nlinters:\n  enable:\n    - misspell\n' >"$folder/.golangci.yml"
  committed "$folder" project
  machine "$home" "$folder"
  gg "$folder" init --kind project --rulebook gragas-rules --from "$published" --version "$release" \
    --parts "$parts" --kinds cli --apply
  gg "$folder" fetch --apply
  gg "$folder" waive code.size.1 --path src --reason "kept long until the split" --waiver-kind planned-fix \
    --waiver-owner orchard --expiry "$(date -u -d '+60 days' +%F)" --apply
  committed "$folder" "set up, with a waiver of its own"
}

# copy_of <from name> <to name>: that project and its machine's approvals, for a point to change.
copy_of() {
  cp -R "$work/$1" "$work/$2"
  cp -R "$work/home-$1" "$work/home-$2"
  machine "$work/home-$2" "$work/$2"
}

a_point() {
  local release=$1 name=a-$1 gragas=$new ended
  copy_of "old-$release" "$name"
  said "$work/$name" check
  [ "$ended" = 4 ] || fail "check ended $ended, not 4 (not ready)"
  committed "$work/$name" "as check left it"
  # check and upgrade meet the project with its lock still there, and each has to say what to take out of the pin.
  # What init says is printed, for the reader.
  names_the_way() {
    tr -s '[:space:]' ' ' <"$work/said.out" | grep -qF 'take content_hash out' || fail "$1 does not say what to take out of the pin"
  }
  names_the_way check
  said "$work/$name" upgrade
  [ "$ended" != 0 ] || fail "upgrade over a lock and a release this gragas cannot read ended 0"
  names_the_way upgrade
  unchanged "$work/$name"
  said "$work/$name" init --version 4.0.0 --parts "$parts" --kinds cli
  [ "$ended" != 0 ] || fail "init beside the old lock ended 0"
  unchanged "$work/$name"

  echo "---------------- the same on a machine that approved nothing, to show what is met first"
  machine "$work/home-fresh-$release" "$work/$name"
  local code=0
  in_env "$work/$name" "$work/home-fresh-$release" env GRAGAS_BASE_REF=base COLUMNS=10000 "$new" check </dev/null || code=$?
  echo "ended $code"
}

# own_kept <folder>: the project's own rule, setting and waiver.
own_kept() {
  grep -qF 'own-no-debugger' "$1/rules/own.yml" || fail "the own rule is gone"
  grep -qE '^ *- rules$' "$1/sgconfig.yml" || fail "sgconfig.yml no longer lists the own rules"
  jq -e '.compilerOptions.removeComments == true' "$1/tsconfig.json" >/dev/null || fail "the own setting is gone"
  jq -es '[.[] | select(.rule == "code.size.1")] | length == 1' "$1/.gragas/waivers.jsonl" >/dev/null ||
    { cat "$1/.gragas/waivers.jsonl"; fail "the waiver of code.size.1 is not there once"; }
}

# printed_lines: the gragas lines the last output asks for, each cut at its --apply.
printed_lines() {
  tr -s '[:space:]' ' ' <"$work/said.out" |
    grep -oE 'gragas (plugin approve|fetch|preset|upgrade)( --[a-z-]+( [^- ][^ ,;]*)?)*' |
    sed -E 's/(--apply).*/\1/; s/[.]+$//' | awk '!seen[$0]++' || true
}

# follow <folder>: the lines of the last output that the person writes or runs beside gragas, as printed: each
# install line, and each line of a tool's config, added to what the project has of its own.
follow() {
  local folder=$1 line import spread extends entry file
  local -a argv
  cp "$work/said.out" "$work/preset.out"
  while IFS= read -r line; do
    [[ $line != "install "* && $line != *[\$\'\"\`\;\|\&\<\>]* ]] || { echo "not run: $line"; continue; }
    read -r -a argv <<<"$line"
    echo "---------------- $line"
    in_env "$folder" "$work/home-$(basename "$folder")" env GOTOOLCHAIN="$go_pin" GOBIN="$work/gobin" "${argv[@]}" ||
      fail "the printed install line failed: $line"
  done < <(sed -n -E 's/^  install [a-z0-9-]+ +((npm|go) )/\1/p' "$work/preset.out" | awk '!seen[$0]++')

  import=$(asked eslint 'a line among the imports at the top of ')
  spread=$(asked eslint 'an entry of the list [^ ]* exports')
  if [ -n "$import" ] && [ -n "$spread" ]; then
    file=$(asked_in eslint 'a line among the imports at the top of ')
    if [ ! -f "$folder/$file" ]; then
      printf '%s\n\nexport default [\n  %s\n];\n' "$import" "$spread" >"$folder/$file"
    else
      grep -qF -- "$import" "$folder/$file" || fail "eslint asks for a line in $file, which is there without it: $import"
    fi
  fi
  extends=$(asked tsc 'the value at /extends in ')
  local markdown
  markdown=$(asked markdownlint-cli2 'the value at /extends in ')
  if [ -n "$markdown" ]; then
    file=$(asked_in markdownlint-cli2 'the value at /extends in ')
    [ -f "$folder/$file" ] || echo '{}' >"$folder/$file"
    jq --argjson value "$markdown" '.extends = $value' "$folder/$file" >"$work/markdown.new"
    cp "$work/markdown.new" "$folder/$file"
  fi
  if [ -n "$extends" ]; then
    file=$(asked_in tsc 'the value at /extends in ')
    jq --argjson value "$extends" '.extends = $value' "$folder/$file" >"$work/tsconfig.new"
    cp "$work/tsconfig.new" "$folder/$file"
  fi
  entry=$(asked ast-grep 'an entry of the list at /ruleDirs in ')
  if [ -n "$entry" ]; then
    file=$(asked_in ast-grep 'an entry of the list at /ruleDirs in ')
    grep -qxF -- "  - $entry" "$folder/$file" || printf '  - %s\n' "$entry" >>"$folder/$file"
  fi
  # A line of another tool is one this job has no way to write: it is named.
  line=$(grep 'needs a line, which gragas never writes' "$work/preset.out" |
    grep -vE '(eslint|tsc|ast-grep|markdownlint-cli2) needs a line' || true)
  [ -z "$line" ] || { printf '%s\n' "$line"; fail "a line is asked for that this job does not write"; }
}

# run_printed <folder> <file of the lines run already> [pattern]: each line gragas prints, of that pattern where one
# is given, is run once, in the order printed, until none is new.
run_printed() {
  local folder=$1 ran=$2 only=${3:-.} round=0 more
  while :; do
    round=$((round + 1))
    [ "$round" -le 12 ] || { fail "no end after 12 lines"; return; }
    more=$(printed_lines | grep -E -- "$only" | grep -vxF -f "$ran" | head -n 1) || more=""
    [ -n "$more" ] || break
    echo "$more" >>"$ran"
    local -a argv
    read -r -a argv <<<"${more#gragas }"
    said "$folder" "${argv[@]}"
  done
}

# said_whole: what $work/said.out holds, on one line, since gragas wraps its words.
said_whole() { tr -s '[:space:]' ' ' <"$work/said.out"; }

# plan_then_apply <folder> <file of the lines run already> <init's words>...: step 3 of the notes. Where it names a
# file under .gragas/presets/ that gragas did not place, the file goes out of the project and the step is run again,
# as the notes say. A plan nobody said yes to ends on 6 and changes nothing.
plan_then_apply() {
  local folder=$1 ran=$2 unplaced out round
  shift 2
  said "$folder" "$@"
  unchanged "$folder"
  if [[ $(said_whole) =~ plugins?\ not\ approved\ on ]]; then
    grep -qF 'plugin approve' "$work/said.out" || { fail "init's plan ended $ended and names no line to approval"; return; }
    run_printed "$folder" "$ran" 'plugin approve --from'
    said "$folder" "$@"
    unchanged "$folder"
  fi
  out=$work/out-$(basename "$folder")
  for round in 1 2 3 4 5; do
    unplaced=$(said_whole | grep -oE '\.gragas/presets/[A-Za-z0-9._/-]+ is there and gragas did not place it' | head -n 1) || true
    unplaced=${unplaced%% *}
    [ -n "$unplaced" ] || break
    echo "---------------- $unplaced goes out of the project, as the notes say, and step 3 is run again (round $round)"
    mkdir -p "$out/$(dirname "$unplaced")"
    mv "$folder/$unplaced" "$out/$unplaced"
    committed "$folder" "$unplaced moved out"
    said "$folder" "$@"
    unchanged "$folder"
  done
  [[ $ended = 6 && $(said_whole) == *"This was a dry run and nothing was changed."* ]] ||
    { fail "init's plan ended $ended and is no plan to say yes to"; return; }
  said "$folder" "$@" --apply
  # Where init asks for a yes to a publisher and writes nothing without it, it is run again with that yes.
  local -a yes
  mapfile -t yes < <(grep -oE -- '--publisher [a-z0-9][a-z0-9-]*' "$work/said.out" | awk '!seen[$0]++' | tr ' ' '\n' || true)
  [ "${#yes[@]}" = 0 ] || said "$folder" "$@" "${yes[@]}" --apply
  [ "$ended" = 0 ] || fail "init --apply ended $ended"
  run_printed "$folder" "$ran"
}

# failing <folder> <name>: what check --json fails on, by kind, rule and place, into $work/<name>.failing.
failing() {
  gg "$1" check --json >"$work/$2.json" 2>"$work/$2.err" || true
  jq -r '"word \(.word)", (.findings[] | select(.fails) | "\(.kind) \(.rule // "") \(.entity)")' "$work/$2.json" |
    sort -u >"$work/$2.failing" || { cat "$work/$2.json" "$work/$2.err"; fail "check of $2 gave no JSON to judge"; }
}

# n_point <release>: the files the old project began with, set up anew on 4.0.0.
n_point() {
  local release=$1 gragas=$new ended
  local folder=$work/new-$release
  local first
  first=$(git -C "$work/old-$release" log --format=%H --grep='^project$' -n 1)
  git clone -q "$work/old-$release" "$folder"
  git -C "$folder" checkout -q -B main "$first"
  git -C "$folder" branch -f base origin/base
  machine "$work/home-new-$release" "$folder"
  : >"$work/ran-new"
  plan_then_apply "$folder" "$work/ran-new" init --kind project --rulebook gragas-rules --from "$published" \
    --version 4.0.0 --parts "$parts" --kinds cli
  follow "$folder"
  committed "$folder" "set up anew"
  failing "$folder" new
  cat "$work/new.failing"
}

b_point() {
  local release=$1 name=b-$1 gragas=$new ended
  copy_of "old-$release" "$name"
  local folder=$work/$name ran=$work/ran-$release
  : >"$ran"
  # Step 2: the lock is deleted, the pin is kept, and content_hash and key are taken out of it. It stays one line, the
  # only form gragas reads.
  local -a move=(init --version 4.0.0 --parts "$parts" --kinds cli)
  rm "$folder/.gragas/lock.json"
  jq -c 'del(.content_hash, .key)' "$folder/.gragas/pin.json" >"$work/pin.new"
  cp "$work/pin.new" "$folder/.gragas/pin.json"
  cat "$folder/.gragas/pin.json"
  committed "$folder" "the lock deleted, and two members taken out of the pin"
  # Step 3.
  plan_then_apply "$folder" "$ran" "${move[@]}"
  echo "---------------- the project's own .golangci.yml after init"
  cat "$folder/.golangci.yml" || fail ".golangci.yml is gone"
  git -C "$folder" diff HEAD -- .golangci.yml
  grep -qF 'misspell' "$folder/.golangci.yml" || fail "the own line of .golangci.yml is gone; init's words are above"
  jq -e '.version == "4.0.0"' "$folder/.gragas/pin.json" >/dev/null || { cat "$folder/.gragas/pin.json"; fail "the pin is not on 4.0.0"; return; }
  follow "$folder"
  committed "$folder" moved
  said "$folder" check
  # Where check asks for a line too, it is written and check is run once more.
  if grep -qE 'needs a line, which gragas never writes|^  install ' "$work/said.out"; then
    follow "$folder"
    committed "$folder" "the lines check asked for"
    said "$folder" check
  fi
  # Before the notes' point on waivers none of them counts, so the finding one covered has to come up. The same files
  # set up anew end the same way, but for a word on the old waivers' file.
  failing "$folder" moved
  grep -qE ' code[.]size[.]1 src/long[.]ts(:|$)' "$work/moved.failing" ||
    { cat "$work/moved.failing"; fail "before the waivers are written anew, the covered finding is not there"; }
  if [ -f "$work/new.failing" ]; then
    echo "---------------- failing after the road (>) and not in the project set up anew (<), or the other way round"
    diff "$work/new.failing" <(grep -v -F waivers.json "$work/moved.failing") || fail "the road ends otherwise than a new project on 4.0.0"
  else
    fail "no project set up anew to compare with"
  fi
  # That point: each waiver of waivers.json becomes a line of waivers.jsonl, by the notes' own command, and the old
  # file is removed.
  echo "---------------- waivers.json, as today's gragas left it"
  cat "$folder/.gragas/waivers.json"
  jq -e '[.waivers[].id] == ["w-1"]' "$folder/.gragas/waivers.json" >/dev/null ||
    fail "the waiver's id is not w-1, so the comment in src/long.ts cites another"
  (cd "$folder" && jq -cS '.waivers[] | {format: 1} + .' .gragas/waivers.json >.gragas/waivers.jsonl)
  cat "$folder/.gragas/waivers.jsonl"
  rm "$folder/.gragas/waivers.json"
  committed "$folder" "the waivers written anew"
  said "$folder" check
  # Read from the JSON: the finding's own words speak of a waiver, so a line of text would hide it.
  failing "$folder" waived
  grep -qE '^word ' "$work/waived.failing" || fail "check after the waivers' move gave no word"
  if grep -F 'src/long.ts' "$work/waived.failing"; then fail "the waiver does not count after it is written anew"; fi
  [[ $ended = 0 || $ended = 1 ]] || fail "check ended $ended, so it did not judge"
  not_checked "$folder" "$served" || fail "check after the move did not judge every tool; its rows are above"
  own_kept "$folder"
  # A plan of one more waiver, nothing applied: gragas refuses a file that is not in its own form. It is for a path no
  # waiver covers, since a waiver that is there already is a plan with nothing to do, which reads no form.
  said "$folder" waive code.size.1 --path main.go --reason "a plan alone" --waiver-kind planned-fix \
    --waiver-owner orchard --expiry "$(date -u -d '+60 days' +%F)"
  [[ $ended = 6 && $(said_whole) == *"This was a dry run and nothing was changed."* ]] ||
    fail "one more waiver's plan ended $ended: gragas does not take waivers.jsonl as the notes' command writes it"
}

# unchanged <folder>: nothing git tracks or would track differs from the commit.
unchanged() {
  local differs
  differs=$(git -C "$1" status --porcelain)
  [ -z "$differs" ] || { printf '%s\n' "$differs"; fail "files changed in the project"; }
}

c_point() {
  local release=$1 name=c-$1 gragas=$old ended before
  copy_of "old-$release" "$name"
  local folder=$work/$name
  pinned_answer() {
    said "$folder" check
    [[ $ended = 0 || $ended = 1 ]] || fail "today's check of $release ended $ended, so it did not judge"
  }
  pinned_answer
  before=$ended
  committed "$folder" "as check left it"
  local words
  for words in "upgrade" "upgrade --apply"; do
    local -a argv
    read -r -a argv <<<"$words"
    said "$folder" "${argv[@]}"
    [ "$ended" != 0 ] || fail "today's gragas $words ended 0"
    unchanged "$folder"
  done
  pinned_answer
  [ "$ended" = "$before" ] || fail "check on the old pin ended $ended, and $before before"

  echo "---------------- a new project, init with no version, where 4.0.0 is the highest"
  local fresh=$work/fresh-$release
  mkdir -p "$fresh"
  git -C "$fresh" init -q -b main
  printf '# Fresh\n' >"$fresh/README.md"
  echo '{}' >"$fresh/tsconfig.json"
  committed "$fresh" project
  git -C "$fresh" branch base
  machine "$work/home-fresh-$release" "$fresh"
  local -a init=(init --kind project --rulebook gragas-rules --from "$published" --parts "$parts" --kinds cli)
  said "$fresh" "${init[@]}"
  unchanged "$fresh"
  said "$fresh" "${init[@]}" --apply
  [ "$ended" != 0 ] || fail "today's gragas took the release that is simply there"
  unchanged "$fresh"
}

# No released gragas can open 3.0.0, so no project is on it: the one project is on 2.0.0.
release=2.0.0
point "set up on $release with gragas $today" setup_old "$release"

# 4.0.0 is there from here on, beside what was published.
[ "${PUBLISHED:-}" = 1 ] || git -C "$next" push -q "$published" refs/tags/v4.0.0

if [ -f "$work/old-$release/.gragas/waivers.json" ]; then
  [ "${PUBLISHED:-}" = 1 ] || point "a, from $release" a_point "$release"
  point "the same files set up anew on 4.0.0" n_point "$release"
  point "b, from $release" b_point "$release"
  [ "${PUBLISHED:-}" = 1 ] || point "c, from $release" c_point "$release"
else
  fail "no project on $release to run a, b and c on"
fi

# For the reader: what still fails after the move, line by line.
for name in new moved; do
  echo "================ what check fails on, $name"
  cat "$work/$name.failing" || echo "not read"
done

[ "$red" = 0 ] || { echo "::error::red: the errors above name each point that failed"; exit 1; }
echo "the road from 2.0.0 to 4.0.0 holds"
