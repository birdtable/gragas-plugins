# shellcheck shell=bash
# What the trial scripts share: build gragas, make a rulebook release that holds this tree's plugins on plugin
# contract 4, and set up the machine a user would have. Sourced, after the script's own refusal, from this
# repository's root.
#
# The plugins are built from this tree and APPROVED, each at the digest printed, so this is only ever run on a
# runner that is thrown away.

[[ $GRAGAS_SHA =~ ^[0-9a-f]{40}$ && $RULEBOOK_SHA =~ ^[0-9a-f]{40}$ ]] || { echo "::error::give two full shas"; exit 2; }
root=$PWD
# macOS has no sha256sum of its own on every image.
command -v sha256sum >/dev/null || sha256sum() { shasum -a 256 "$@"; }
# now_ms: the clock in milliseconds, read the same way on Linux, macOS and Windows.
now_ms() { perl -MTime::HiRes=time -e 'printf "%.0f", time * 1000'; }
work=$(mktemp -d "${RUNNER_TEMP:?}/trial.XXXXXX")
go_pin=$(sh gate/read-pins.sh GOTOOLCHAIN)
export GIT_AUTHOR_NAME=trial GIT_AUTHOR_EMAIL=trial@example.invalid
export GIT_COMMITTER_NAME=trial GIT_COMMITTER_EMAIL=trial@example.invalid
# Plugins a script leaves out of its release though they are on contract 4: the timing and the other jobs read
# four tools, and markdownlint-cli2 is the fifth, which person.sh alone takes in. A script may set it anew before
# gragas_and_book: a tool named here is not asked for, installed or named in the settings.
left_out=markdownlint-cli2

# take_plugins: PLUGIN_SHAS, "name=sha" pairs, takes those plugins from those commits of this repository.
take_plugins() {
  local pair name sha
  for pair in ${PLUGIN_SHAS:-}; do
    name=${pair%%=*} sha=${pair#*=}
    [[ $name =~ ^[a-z0-9-]+$ && $sha =~ ^[0-9a-f]{40}$ ]] || { echo "::error::PLUGIN_SHAS: $pair is no name=full sha"; return 1; }
    git fetch -q --depth 1 https://github.com/birdtable/gragas-plugins "$sha"
    rm -rf "plugins/$name"
    git checkout -q "$sha" -- "plugins/$name"
    echo "the plugin of $name is taken from $sha"
  done
}

# same_modules, after gragas_and_book: each module built is the one committed where its plugin was taken from.
same_modules() {
  local name pair sha built version got committed_sum differs=0
  for name in "${moved[@]}"; do
    sha=$(git rev-parse HEAD)
    for pair in ${PLUGIN_SHAS:-}; do
      [ "${pair%%=*}" != "$name" ] || sha=${pair#*=}
    done
    built=("$work/bundles/$name"/*/plugin.wasm)
    version=$(basename "$(dirname "${built[0]}")")
    got=$(sha256sum <"${built[0]}" | cut -d' ' -f1)
    committed_sum=$(git show "$sha:plugins/$name/$version/plugin.wasm" | sha256sum | cut -d' ' -f1)
    echo "$name $version from $sha: built plugin.wasm sha256 $got"
    [ "$got" = "$committed_sum" ] ||
      { echo "::error::$name: the plugin.wasm committed at $sha is $committed_sum, not the one built"; differs=1; }
  done
  return "$differs"
}

# fetched <folder> <repository> <sha>: a plain clone at that commit. Where GRAGAS_WITH names a second commit
# of gragas, that one is merged in and GRAGAS_SHA is the merge from here on. Its dates are fixed, so that every
# job makes the same commit; two commits that conflict end the job.
fetched() {
  git clone -q "$2" "$1"
  git -C "$1" checkout -q --detach "$3"
  [[ $2 == */gragas && -n ${GRAGAS_WITH:-} ]] || return 0
  [[ $GRAGAS_WITH =~ ^[0-9a-f]{40}$ ]] || { echo "::error::GRAGAS_WITH is no full sha"; exit 2; }
  GIT_AUTHOR_DATE='2026-12-27T00:00:00Z' GIT_COMMITTER_DATE='2026-12-27T00:00:00Z' \
    git -C "$1" -c user.name=trial -c user.email=trial@example.invalid \
    merge -q --no-ff -m "trial: $3 with $GRAGAS_WITH" "$GRAGAS_WITH" ||
    { echo "::error::$3 and $GRAGAS_WITH do not merge"; exit 1; }
  GRAGAS_SHA=$(git -C "$1" rev-parse HEAD)
  echo "gragas $GRAGAS_SHA is $3 with $GRAGAS_WITH merged in"
}

# build <out> [linker flags]: gragas of $work/source with the flags of its release build, stamped with the
# version the rulebook asks for, and no call limit of its own: the product's holds.
build() {
  (cd "$work/source" && env GOTOOLCHAIN="$go_pin" GOWORK=off GOFLAGS=-mod=readonly CGO_ENABLED=1 \
    go build -trimpath -buildvcs=false \
    -ldflags "-X main.version=v$min_engine -X main.commit=${GRAGAS_SHA:0:7} ${2:-}" -o "$1${exe:-}" ./cmd/gragas)
}

# in_env <folder> <home> <command>...: in that folder with an emptied environment.
in_env() {
  local folder=$1 home=$2
  shift 2
  mkdir -p "$home"
  (cd "$folder" && env -i HOME="$home" PATH="$PATH" GRAGAS_GIT="$(command -v git)" "$@")
}

# committed <folder> <message>: check judges the files git tracks.
committed() {
  git -C "$1" add -A
  git -C "$1" commit -q --allow-empty -m "$2"
}

# gragas_and_book: $gragas built, and $from, a bare repository whose tag is the release made here.
gragas_and_book() {
  fetched "$work/source" https://github.com/birdtable/gragas "$GRAGAS_SHA"
  fetched "$work/book" https://github.com/birdtable/rulebook "$RULEBOOK_SHA"
  # The rulebook declares the last published number until the next release's records land, so it is raised here.
  [ "$RULEBOOK_VERSION" = 3.0.0 ] ||
    sed -i.was "s/^\(  \"version\": \)\"3\.0\.0\",\$/\1\"$RULEBOOK_VERSION\",/" "$work/book/rulebook/rulebook.json"
  rm -f "$work/book/rulebook/rulebook.json.was"
  # gragas asks git's config who tags the release, and hands git nothing of the environment.
  git -C "$work/book" config user.name trial
  git -C "$work/book" config user.email trial@example.invalid
  min_engine=$(jq -er .min_engine "$work/book/rulebook/rulebook.json")
  build "$work/gragas"
  gragas=$work/gragas

  # Each plugin the rulebook locks, from this tree where it is on contract 4.
  local name manifest version bundle
  moved=() unmoved=()
  mkdir -p "$work/bundles" "$work/added"
  git init -q "$work/added"
  for name in $(jq -r '.plugins[].name' "$work/book/plugins/lock.json"); do
    manifest=$(echo "$root/plugins/$name"/*/plugin.json)
    if [[ " $left_out " == *" $name "* ]] || [ ! -f "$manifest" ] || ! jq -e '.contract == 4' "$manifest" >/dev/null; then
      unmoved+=("$name")
      continue
    fi
    moved+=("$name")
    version=$(basename "$(dirname "$manifest")")
    bundle=$work/bundles/$name/$version
    mkdir -p "$work/bundles/$name"
    cp -R "$root/plugins/$name/$version" "$bundle"
    if ! grep -q -E "^$name/v$version " "$root/RELEASES"; then
      env GO_PIN="$go_pin" sh gate/build-wasm.sh "plugins/$name" "$bundle/plugin.wasm"
      echo "built $name $version: plugin.wasm sha256 $(sha256sum <"$bundle/plugin.wasm" | cut -d' ' -f1)"
    fi
    in_env "$work/added" "$work/home-add" "$gragas" plugin add "$bundle" --apply </dev/null
  done
  for name in golangci-lint eslint tsc ast-grep; do
    [[ " $left_out " != *" $name "* ]] || continue
    case " ${moved[*]} " in
    *" $name "*) ;;
    *) echo "::error::$name is not on plugin contract 4 in this tree"; exit 1 ;;
    esac
  done

  # The book: the moved plugins alone. A tool with no plugin that a rule binds is listed as hand-written, so
  # that the book asks no plugin for it.
  local hand=()
  for name in "${unmoved[@]+"${unmoved[@]}"}"; do
    ! grep -r -q -F "\"tool\":\"$name\"" "$work/book" --include='*.jsonl' || hand+=("$name")
  done
  rm -rf "$work/book/plugins"
  cp -R "$work/added/plugins" "$work/book/plugins"
  # This book is kept as tables, so the list is a true or false on each tool's row, not a member of rulebook.json:
  # true for the hand-written ones, false for every tool a plugin of this release serves.
  local tools_table=$work/book/rulebook/tools.jsonl hands serving missing
  hands=$(jq -cn '$ARGS.positional' --args "${hand[@]+"${hand[@]}"}")
  serving=$(jq -cn '$ARGS.positional' --args "${moved[@]}")
  missing=$(jq -rs --argjson hand "$hands" '$hand - map(.tool_id) | join(" ")' <"$tools_table")
  [ -z "$missing" ] || { echo "::error::rulebook/tools.jsonl has no row of: $missing"; exit 1; }
  jq -c --argjson hand "$hands" --argjson served "$serving" \
    '.hand_written_presets = ((.hand_written_presets or (.tool_id | IN($hand[]))) and (.tool_id | IN($served[]) | not))' \
    <"$tools_table" >"$work/tools.jsonl"
  cp "$work/tools.jsonl" "$tools_table"
  committed "$work/book" "trial: the plugins of this tree"
  # A first release at the declared version: the published one holds plugins this gragas does not open.
  git -C "$work/book" tag -l 'v*' | xargs -r git -C "$work/book" tag -d >/dev/null

  echo "================ what this run is made of"
  echo "gragas   $GRAGAS_SHA (built as v$min_engine)"
  echo "rulebook $RULEBOOK_SHA"
  echo "plugins, approved for this run (name, version, digest):"
  jq -r '.plugins[] | "  \(.name) \(.version) \(.digest)"' "$work/book/plugins/lock.json"
  echo "locked by the rulebook with no plugin in this release, so NOT checked: ${unmoved[*]:-none}"
  echo "of those, listed as hand-written because rules bind them: ${hand[*]:-none}"

  local release=$work/releases name_ver digest
  mkdir -p "$release" "$work/checkers"
  while read -r name_ver digest; do
    in_env "$work/book" "$work/home-release" "$gragas" plugin approve "$name_ver" --digest "$digest" --apply </dev/null
  done < <(jq -r '.plugins[] | "\(.name)@\(.version) \(.digest)"' "$work/book/plugins/lock.json")
  in_env "$work/book" "$work/home-release" "$gragas" release --releases "$release" --checkers "$work/checkers" \
    --apply </dev/null
  local made=("$release"/*)
  [ "${#made[@]}" = 1 ] && [ -f "${made[0]}/rulebook.json" ] || { echo "::error::no one release folder"; exit 1; }
  version_made=${made[0]##*/}
  cp "$work/book/.gitleaks.toml" "${made[0]}/.gitleaks.toml"
  in_env "$work/book" "$work/home-release" "$gragas" release tag "${made[0]}" --apply </dev/null
  from=$work/rulebook.git
  git clone -q --bare "$work/book" "$from"
  echo "release $version_made made"
  # Which release the projects are set up on is part of what a run shows, so it is demanded and not only printed.
  [ "$version_made" = "${RULEBOOK_VERSION:-}" ] ||
    { echo "::error::the release made here is $version_made, and the workflow names '${RULEBOOK_VERSION:-}'"; exit 1; }
}

# pinned_packages: the npm packages the moved plugins' install lines name, and the tools' versions among them.
pinned_packages() {
  packages=() eslint_version="" tsc_version="" astgrep_version="" markdownlint_version=""
  local name word
  for name in "${moved[@]}"; do
    for word in $(jq -r '.wiring.install // [] | .[]' "$work/bundles/$name"/*/plugin.json); do
      [[ $word =~ [^-]@[0-9]+\.[0-9]+\.[0-9]+$ ]] || continue
      case $name:$word in
      golangci-lint:*) continue ;;
      *:eslint@*) eslint_version=${word##*@} ;;
      *:typescript@*) tsc_version=${word##*@} ;;
      *:@ast-grep/cli@*) astgrep_version=${word##*@} ;;
      *:markdownlint-cli2@*) markdownlint_version=${word##*@} ;;
      esac
      packages+=("$word")
    done
  done
}

# tools: the programs the plugins' configs are read with, at the versions the plugins and the rulebook name, and
# the network block the reads run behind.
tools() {
  mkdir -p "$work/bin"
  if [ "$(uname -s)" = Darwin ]; then
    mac_tools
    return
  fi
  # Ubuntu's AppArmor refuses the user namespace the network block needs, as gragas's own CI turns off.
  sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0
  cd "$work/book"
  # shellcheck source=/dev/null
  . .github/ci/pins.sh
  # shellcheck source=/dev/null
  . .github/ci/golangci-lint.sh
  pinned_node "$work"
  golangci_lint "$work/bin"
  cd "$root"
  install -m 755 "$(node -p process.execPath)" "$work/bin/node"
  # gragas runs a tool with GOTOOLCHAIN=local, so the go on PATH has to be the pinned one itself.
  local goroot
  goroot=$(env GOTOOLCHAIN="$go_pin" go env GOROOT)
  export PATH="$work/bin:$goroot/bin:$PATH"
  pinned_packages
  # With no package named, npm would install the folder it stands in.
  [ "${#packages[@]}" = 0 ] ||
    npm install --silent --ignore-scripts --no-audit --no-fund --legacy-peer-deps -g --prefix "$work/npm" \
      "${packages[@]}"
  [[ " $left_out " != *" ast-grep "* ]] || return 0
  # ast-grep's own install script only puts its platform binary in place, so that is done here.
  local binary
  binary=$(find "$(npm root -g --prefix "$work/npm")/@ast-grep" -path '*cli-linux-x64-gnu/ast-grep' -type f)
  install -m 755 "$binary" "$work/bin/ast-grep"
  rm "$work/npm/bin/ast-grep"
}

# mac_go: the pinned Go where the Mac runner has none on PATH, held to the sum go.dev lists for it.
mac_go() {
  [ "$(uname -s)" = Darwin ] || return 0
  local file=$go_pin.darwin-arm64.tar.gz sum
  curl -fsSL --retry 3 -o "$work/go.json" 'https://go.dev/dl/?mode=json&include=all'
  sum=$(jq -er --arg f "$file" '[.[].files[] | select(.filename == $f) | .sha256][0]' "$work/go.json")
  curl -fsSL --retry 3 -o "$work/$file" "https://dl.google.com/go/$file"
  echo "$sum  $work/$file" | shasum -a 256 -c -
  tar -xzf "$work/$file" -C "$work"
  export PATH="$work/go/bin:$PATH"
}

# mac_tools: the same programs on an Apple silicon runner, where the rulebook's scripts have no download: Node from
# its release, held to that release's own list of sums, and golangci-lint by the plugin's own install line.
mac_tools() {
  local node name lint binary
  node=$(sed -n -E 's/^node: ([0-9]+\.[0-9]+\.[0-9]+)$/\1/p' "$work/book/tools.yaml")
  name=node-v${node:?no version of node in tools.yaml}-darwin-arm64
  curl -fsSL --retry 3 -o "$work/$name.tar.gz" "https://nodejs.org/dist/v$node/$name.tar.gz"
  curl -fsSL --retry 3 -o "$work/node.sums" "https://nodejs.org/dist/v$node/SHASUMS256.txt"
  (cd "$work" && grep -F "  $name.tar.gz" node.sums | shasum -a 256 -c -)
  tar -xzf "$work/$name.tar.gz" -C "$work"
  install -m 755 "$work/$name/bin/node" "$work/bin/node"
  export PATH="$work/bin:$work/$name/bin:$PATH"
  lint=$(jq -er '.wiring.install[] | select(test("golangci-lint@v"))' "$work/bundles/golangci-lint"/*/plugin.json)
  lint_version=${lint##*@v}
  env GOBIN="$work/bin" GOTOOLCHAIN="$go_pin" CGO_ENABLED=0 go install "$lint"
  pinned_packages
  npm install --silent --ignore-scripts --no-audit --no-fund --legacy-peer-deps -g --prefix "$work/npm" \
    "${packages[@]}"
  binary=$(find "$(npm root -g --prefix "$work/npm")/@ast-grep" -path '*cli-darwin-arm64/ast-grep' -type f)
  install -m 755 "$binary" "$work/bin/ast-grep"
  rm "$work/npm/bin/ast-grep"
}

# tool_path <file> <tool> <version> <program>: the settings' line for that tool, unless it is left out.
tool_path() {
  [[ " $left_out " != *" $2 "* ]] || return 0
  printf '    %s@%s: %s\n' "$2" "${3:?no version for $2}" "$4" >>"$1"
}

# machine <home> <project>: the settings a user writes, naming each tool's program outside the project.
machine() {
  local file=$1/.config/gragas/settings.yaml
  mkdir -p "$1/.config/gragas"
  (umask 022 && printf 'version: 1\nsandbox: netblock\ntool-paths:\n  %s:\n' "$2" >"$file")
  tool_path "$file" golangci-lint "${lint_version:-}" "$work/bin/golangci-lint"
  tool_path "$file" eslint "${eslint_version:-}" "$work/npm/bin/eslint"
  tool_path "$file" tsc "${tsc_version:-}" "$work/npm/bin/tsc"
  tool_path "$file" ast-grep "${astgrep_version:-}" "$work/bin/ast-grep"
  tool_path "$file" markdownlint-cli2 "${markdownlint_version:-}" "$work/npm/bin/markdownlint-cli2"
}

# gg <folder> <gragas arguments>: gragas in that project, with its branch base as the base ref. COLUMNS is wide
# because gragas wraps what it says at 80 columns, piped too, and lines are read from it.
gg() {
  local folder=$1
  shift
  in_env "$folder" "$work/home-$(basename "$folder")" env GRAGAS_BASE_REF=base COLUMNS=10000 "$gragas" "$@" </dev/null
}

# init_only <folder> <init's words>...: what git holds of the project, then init without --parts and init naming
# every base part and go and ts, plan alone, each with its whole output and exit. Nothing is approved or placed by
# it. Red where init, given no --parts, proposes none.
init_only() {
  local folder=$1 plan all code=0
  shift
  echo "this job looks at init's words alone: nothing after init's plan is run, and a green one says no more"
  echo "---------------- git ls-files"
  git -C "$folder" ls-files
  echo "---------------- init, without --parts"
  plan=$(gg "$folder" init "$@" 2>&1) || code=$?
  printf '%s\n' "$plan"
  echo "init, without --parts or --apply, ended $code"
  all=$(cd "$work/book/rulebook/base" && printf '%s,' *)go,ts
  echo "---------------- init, --parts $all"
  code=0
  gg "$folder" init "$@" --parts "$all" 2>&1 || code=$?
  echo "init, with --parts and without --apply, ended $code"
  local proposed
  proposed=$(tr -s '[:space:]' ' ' <<<"$plan" | grep -oE 'the parts proposed: [a-z0-9, -]+; --parts decides') ||
    { echo "::error::init, given no --parts, proposed none"; return 1; }
  proposed=", ${proposed#*: }"
  proposed="${proposed%;*}, "
  [[ $proposed == *", go, "* && $proposed == *", ts, "* ]] ||
    { echo "::error::init, given no --parts, did not propose both go and ts"; return 1; }
}

# set_up <folder> <init's words>...: the user's way into a release whose plugins this machine has not approved.
# init writes nothing until they are, so its plan is read first: the approval it names is run, then run again with
# the digest it ends on and --apply, and only then init --apply, which places the files itself. The source and the
# version are the caller's own; the hash and the digests are read from what gragas printed. $approval is the line
# for the CI file as the plan says it, since `approve --from-lock` prints none where all is approved already.
set_up() {
  local folder=$1 plan joined release shown digest code=0
  shift
  # INIT_ONLY: a job that looks at what init says, and does nothing after it.
  if [ -n "${INIT_ONLY:-}" ]; then
    init_only "$folder" "$@"
    exit
  fi
  # Without --apply nothing is written, and the plan ends not ready: what it prints is what is read.
  local planned=0
  plan=$(gg "$folder" init "$@" 2>&1) || planned=$?
  printf '%s\n' "$plan"
  echo "init, without --parts or --apply, ended $planned"
  joined=$(tr -s '[:space:]' ' ' <<<"$plan")
  # No words here name the parts: they are the ones init proposes and prints, taken as printed, as a person would.
  local parts base
  parts=$(grep -oE 'the parts proposed: [a-z0-9, -]+; --parts decides' <<<"$joined" | head -n 1) ||
    { echo "::error::init, given no --parts, proposed none"; return 1; }
  parts=${parts#the parts proposed: }
  parts=${parts%; --parts decides}
  parts=${parts// /}
  for base in code gates docs; do
    [[ ",$parts," == *",$base,"* ]] || { echo "::error::init proposes no part $base of the base: $parts"; return 1; }
  done
  set -- "$@" --parts "$parts"
  approval=$(grep -oE 'gragas plugin approve --from-lock --digest sha256:[0-9a-f]{64} --apply' <<<"$joined" |
    tail -n 1) || approval=""
  release=$(grep -oE 'plugin approve --from [^ ]+ --version [^ ]+ --content-hash t2:[0-9a-f]{64}( --digest sha256:[0-9a-f]{64})?' \
    <<<"$joined" | tail -n 1) || { echo "::error::no line to approve the release in init's plan"; return 1; }
  local words=(plugin approve --from "$from" --version "$version_made"
    --content-hash "$(grep -oE 't2:[0-9a-f]{64}' <<<"$release")")
  local look=("${words[@]}")
  if digest=$(grep -oE 'sha256:[0-9a-f]{64}' <<<"$release"); then look+=(--digest "$digest"); fi
  shown=$(gg "$folder" "${look[@]}" 2>&1) || { printf '%s\n' "$shown"; return 1; }
  printf '%s\n' "$shown"
  digest=$(tr -s '[:space:]' ' ' <<<"$shown" | grep -oE -e '--digest sha256:[0-9a-f]{64} --apply' | tail -n 1 |
    grep -oE 'sha256:[0-9a-f]{64}') || { echo "::error::no line with a digest to approve the release"; return 1; }
  gg "$folder" "${words[@]}" --digest "$digest" --apply
  gg "$folder" init "$@" --apply >"$work/init.out" 2>&1 || code=$?
  cat "$work/init.out"
  [ "$code" = 0 ] || { echo "::error::init --apply ended $code"; return 1; }
  gg "$folder" fetch --apply
}

# place_files <folder>: init has placed the release's files, so preset --apply is expected to have nothing to write;
# it is kept as a check. $work/preset.out holds what init --apply and then preset printed: the lines gragas asks for
# are read from it.
place_files() {
  local code=0
  gg "$1" preset --apply >"$work/preset-only.out" 2>&1 || code=$?
  echo "---------------- preset --apply, after init placed the files"
  cat "$work/preset-only.out"
  cat "$work/init.out" "$work/preset-only.out" >"$work/preset.out"
  [ "$code" = 0 ] || { echo "::error::preset --apply ended $code"; return 1; }
}

# asked <tool> <where>: the first line gragas printed for the tool that goes in such a place, as printed.
asked() { sed -n "s|.*$1 needs a line, which gragas never writes: \(.*\) goes in $2.*|\1|p" "$work/preset.out" | sed -n 1p; }
# asked_in <tool> <where>: the file gragas names for that line.
asked_in() { sed -n "s|.*$1 needs a line, which gragas never writes: .* goes in $2\([A-Za-z0-9._/-]*\).*|\1|p" "$work/preset.out" | sed -n 1p; }

# wire <folder>: the project's three configs, filled with the lines gragas printed and nothing from a page.
wire() {
  local folder=$1 import spread extends rules eslint_file tsc_file astgrep_file
  local top='a line among the imports at the top of ' list='an entry of the list [^ ]* exports'
  local value='the value at /extends in ' entry='an entry of the list at /ruleDirs in '
  import=$(asked eslint "$top") eslint_file=$(asked_in eslint "$top") spread=$(asked eslint "$list")
  extends=$(asked tsc "$value") tsc_file=$(asked_in tsc "$value")
  rules=$(asked ast-grep "$entry") astgrep_file=$(asked_in ast-grep "$entry")
  if [ -z "$import" ] || [ -z "$eslint_file" ] || [ -z "$spread" ] || [ -z "$extends" ] || [ -z "$tsc_file" ] ||
    [ -z "$rules" ] || [ -z "$astgrep_file" ]; then
    echo "::error::a line of eslint, tsc or ast-grep could not be read from what init and preset printed"
    return 1
  fi
  printf '%s\n\nexport default [\n  %s\n];\n' "$import" "$spread" >"$folder/$eslint_file"
  printf '{"extends":%s,"include":["src"]}\n' "$extends" >"$folder/$tsc_file"
  printf 'ruleDirs:\n  - %s\n' "$rules" >"$folder/$astgrep_file"
  local markdown_file=""
  if [[ " $left_out " != *" markdownlint-cli2 "* ]]; then
    markdown_file=$(asked_in markdownlint-cli2 "$value")
    [ -n "$markdown_file" ] || { echo "::error::no line of markdownlint-cli2 in what init and preset printed"; return 1; }
    printf '{"extends":%s}\n' "$(asked markdownlint-cli2 "$value")" >"$folder/$markdown_file"
  fi
  for name in "$eslint_file" "$tsc_file" "$astgrep_file" ${markdown_file:+"$markdown_file"}; do
    echo "---------------- $name"
    cat "$folder/$name"
  done
}

# project <folder>: a new TypeScript project set up with gragas's own commands and lines, committed, marked as base.
project() {
  local folder=$1 line built
  mkdir -p "$folder/src" "$folder/.github/workflows"
  git -C "$folder" init -q -b main
  # The base comes before every file of the project: what check holds against the merge base (counts, what was
  # taken out) then covers the whole of it, and nothing is passed because base and HEAD are one.
  committed "$folder" empty
  git -C "$folder" branch base
  printf 'node_modules/\n' >"$folder/.gitignore"
  echo '{"name":"trial","private":true,"type":"module"}' >"$folder/package.json"
  echo 'export const answer = 42;' >"$folder/src/answer.ts"
  # A TypeScript project has one, and init proposes the ts part by it.
  echo '{}' >"$folder/tsconfig.json"
  printf '# Trial\n\nA new project.\n' >"$folder/README.md"
  # A Go module beside the TypeScript, where the script asks for one.
  if [ -n "${with_go:-}" ]; then
    printf 'module example.test/trial\n\ngo %s\n' "${go_pin#go}" >"$folder/go.mod"
    printf 'package main\n\nfunc main() {}\n' >"$folder/main.go"
  fi
  committed "$folder" project
  machine "$work/home-$(basename "$folder")" "$folder"
  set_up "$folder" --kind project --rulebook gragas-rules --from "$from" --version "$version_made" \
    --kinds cli
  [ -n "$approval" ] || { echo "::error::no line for CI's approval in init's plan"; return 1; }
  # Only the plugins' own install lines: they hold what the built ESLint file imports. The rulebook's npm
  # package is not installed, since no config extends a file of it.
  (cd "$folder" && npm install --silent --ignore-scripts --no-audit --no-fund --save-dev --save-exact \
    --legacy-peer-deps "${packages[@]}")
  place_files "$folder"
  for built in eslint/eslint.config.mjs tsc/tsconfig.json ast-grep/rules.yml ${with_go:+golangci-lint/.golangci.yml}; do
    [ -f "$folder/.gragas/presets/$built" ] ||
      { echo "::error::.gragas/presets/$built is not there after init --apply"; return 1; }
  done
  wire "$folder"
  {
    printf 'on:\n  pull_request:\njobs:\n  gate:\n    runs-on: ubuntu-latest\n    steps:\n'
    printf '      - run: %s\n' "$approval" 'gragas check'
    for name in ${with_go:+golangci-lint} eslint tsc markdownlint-cli2; do
      [[ " $left_out " != *" $name "* ]] || continue
      line=$(jq -r '.wiring.run_line // ""' "$work/bundles/$name"/*/plugin.json)
      [ -z "$line" ] || printf '      - run: %s\n' "$line"
    done
    # As check prints it for ast-grep, and the job that lands a change.
    printf '      - run: %s\n' 'node_modules/.bin/ast-grep scan' 'task landing'
  } >"$folder/.github/workflows/ci.yml"
  cp "$root/.github/ci/trial/Taskfile.yml" "$folder/Taskfile.yml"
  # The hooks as init printed them whole, in the folder check reads, and the pre-push one runs the tier.
  mkdir -p "$folder/hooks"
  for name in pre-commit pre-push; do
    awk -v want="Or save .git/hooks/$name whole" 'index($0, want) == 1 { on = !seen++; next }
      on && /^  \|/ { sub(/^  \| ?/, ""); print; next } { on = 0 }' "$work/init.out" >"$folder/hooks/$name"
    [ -s "$folder/hooks/$name" ] || { echo "::error::init --apply printed no $name hook to save whole"; return 1; }
    chmod 755 "$folder/hooks/$name"
  done
  echo 'task pre-push' >>"$folder/hooks/pre-push"
  committed "$folder" good
}

# calls_build: $work/gragas-calls, a build of its own that says each plugin call, so that $gragas stays the release's.
calls_build() {
  local calls_go=$work/source/internal/host/plugin/call.go
  cp .github/ci/trial/sizes.go.txt "$work/source/internal/host/plugin/trial_call.go"
  perl -pi -e 's|^(\s*)(return timed\(o\.host\.cfg\.Clock,)|$1defer trialCall(o.manifest.Name, string(op), req)()\n$1$2|' "$calls_go"
  [ "$(grep -c 'defer trialCall(' "$calls_go")" = 1 ] || { echo "::error::the call line was not added"; return 1; }
  build "$work/gragas-calls"
}
# calls_of <folder>: one check of the project by that build: each call, and the sum by plugin and operation. What the
# build said stays in $work/calls.out.
calls_of() {
  local gragas=$work/gragas-calls code=0
  gg "$1" check >"$work/calls.out" 2>&1 || code=$?
  echo "check ended $code"
  awk '$1 == "call-time" { n++; if (!first) first = $5
      printf "call %d: %s %s %.0f ms, from %.0f to %.0f ms, request %d bytes sha256 %s\n", n, $2, $3, $4 / 1e6, ($5 - first) / 1e6, ($6 - first) / 1e6, $7, $8; total += $4; by[$2 " " $3] += $4 }
    { if ($1 == "call-time") count[$2 " " $3]++ }
    END { for (k in by) printf "plugin and operation: %s %.0f ms in %d calls\n", k, by[k] / 1e6, count[k]
          printf "%d plugin calls, %.0f ms in all\n", n, total / 1e6 }' "$work/calls.out"
}

# judged <check --json output>: every member of the document, a list or a table by its size alone, so the log holds
# each count gragas gives of what it judged.
judged() {
  jq -c 'with_entries(if (.value | type) == "array" or (.value | type) == "object" then .value |= length else . end)' \
    "$1" || echo "$1 is not a JSON document"
}

# not_checked <folder> <tools as a JSON list>: what check says it did not check, by tool and in full. It fails where
# one of the tools is among them, or where nothing can be read.
not_checked() {
  local code=0
  gg "$1" check --json >"$work/check.json" 2>"$work/check.err" || code=$?
  cat "$work/check.err"
  echo "check --json ended $code"
  echo "not checked: $(jq -r '.not_checked | length' "$work/check.json") entries, of the tools: $(jq -r \
    '[.not_checked[].tool // "(none)"] | unique | join(" ")' "$work/check.json")"
  jq -c '.not_checked[]' "$work/check.json"
  judged "$work/check.json"
  jq -e --argjson named "$2" '[.not_checked[].tool] | any(. as $t | $named | index($t)) | not' \
    "$work/check.json" >/dev/null
}
