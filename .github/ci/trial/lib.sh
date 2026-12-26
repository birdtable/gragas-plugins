# shellcheck shell=bash
# What both trial scripts do: build gragas, make a rulebook release that holds this tree's plugins on plugin
# contract 4, and set up the machine a user would have. Sourced, after the script's own refusal, from this
# repository's root.
#
# The plugins are built from this tree and APPROVED, each at the digest printed, so this is only ever run on a
# runner that is thrown away.

[[ $GRAGAS_SHA =~ ^[0-9a-f]{40}$ && $RULEBOOK_SHA =~ ^[0-9a-f]{40}$ ]] || { echo "::error::give two full shas"; exit 2; }
root=$PWD
work=$(mktemp -d "${RUNNER_TEMP:?}/trial.XXXXXX")
go_pin=$(sh gate/read-pins.sh GOTOOLCHAIN)
export GIT_AUTHOR_NAME=trial GIT_AUTHOR_EMAIL=trial@example.invalid
export GIT_COMMITTER_NAME=trial GIT_COMMITTER_EMAIL=trial@example.invalid

# fetched <folder> <repository> <sha>: a plain clone at that commit.
fetched() {
  git clone -q "$2" "$1"
  git -C "$1" checkout -q --detach "$3"
}

# build <out> [linker flags]: gragas of $work/source with the flags of its release build, stamped with the
# version the rulebook asks for, and no call limit of its own: the product's holds.
build() {
  (cd "$work/source" && env GOTOOLCHAIN="$go_pin" GOWORK=off GOFLAGS=-mod=readonly CGO_ENABLED=1 \
    go build -trimpath -buildvcs=false \
    -ldflags "-X main.version=v$min_engine -X main.commit=${GRAGAS_SHA:0:7} ${2:-}" -o "$1" ./cmd/gragas)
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
    if [ ! -f "$manifest" ] || ! jq -e '.contract == 4' "$manifest" >/dev/null; then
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
    fi
    in_env "$work/added" "$work/home-add" "$gragas" plugin add "$bundle" --apply </dev/null
  done
  for name in golangci-lint eslint tsc ast-grep; do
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
  jq --args '.hand_written_presets = ((.hand_written_presets // []) + $ARGS.positional | unique)' \
    "${hand[@]+"${hand[@]}"}" <"$work/book/rulebook/rulebook.json" >"$work/identity.json"
  cp "$work/identity.json" "$work/book/rulebook/rulebook.json"
  committed "$work/book" "trial: the plugins of this tree"
  # A first release at the declared version: the published one holds plugins this gragas does not open.
  git -C "$work/book" tag -l 'v*' | xargs -r git -C "$work/book" tag -d >/dev/null

  echo "================ what this run is made of"
  echo "gragas   $GRAGAS_SHA (built as v$min_engine)"
  echo "rulebook $RULEBOOK_SHA"
  echo "plugins, approved for this run (name, version, digest):"
  jq -r '.plugins[] | "  \(.name) \(.version) \(.digest)"' "$work/book/plugins/lock.json"
  echo "locked by the rulebook with no plugin on contract 4, so NOT checked: ${unmoved[*]:-none}"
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
}

# tools: the programs the plugins' configs are read with, at the versions the plugins and the rulebook name, and
# the network block the reads run behind.
tools() {
  mkdir -p "$work/bin"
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
  export PATH="$work/bin:$PATH"
  packages=() eslint_version="" tsc_version="" astgrep_version=""
  local name word
  for name in "${moved[@]}"; do
    for word in $(jq -r '.wiring.install // [] | .[]' "$work/bundles/$name"/*/plugin.json); do
      [[ $word =~ [^-]@[0-9]+\.[0-9]+\.[0-9]+$ ]] || continue
      case $name:$word in
      golangci-lint:*) continue ;;
      *:eslint@*) eslint_version=${word##*@} ;;
      *:typescript@*) tsc_version=${word##*@} ;;
      *:@ast-grep/cli@*) astgrep_version=${word##*@} ;;
      esac
      packages+=("$word")
    done
  done
  npm install --silent --ignore-scripts --no-audit --no-fund --legacy-peer-deps -g --prefix "$work/npm" \
    "${packages[@]}"
  # ast-grep's own install script only puts its platform binary in place, so that is done here.
  local binary
  binary=$(find "$(npm root -g --prefix "$work/npm")/@ast-grep" -path '*cli-linux-x64-gnu/ast-grep' -type f)
  install -m 755 "$binary" "$work/bin/ast-grep"
  rm "$work/npm/bin/ast-grep"
}

# machine <home> <project>: the settings a user writes, naming each tool's program outside the project.
machine() {
  mkdir -p "$1/.config/gragas"
  (umask 022 && printf 'version: 1\nsandbox: netblock\ntool-paths:\n  %s:\n    golangci-lint@%s: %s\n    eslint@%s: %s\n    tsc@%s: %s\n    ast-grep@%s: %s\n' \
    "$2" "${lint_version:?}" "$work/bin/golangci-lint" \
    "${eslint_version:?}" "$work/npm/bin/eslint" "${tsc_version:?}" "$work/npm/bin/tsc" \
    "${astgrep_version:?}" "$work/bin/ast-grep" \
    >"$1/.config/gragas/settings.yaml")
}

# gg <folder> <gragas arguments>: gragas in that project, with its branch base as the base ref.
gg() {
  local folder=$1
  shift
  in_env "$folder" "$work/home-$(basename "$folder")" env GRAGAS_BASE_REF=base "$gragas" "$@" </dev/null
}

# approve_lock <folder>: the two lines a user types, the second as the first prints it.
approve_lock() {
  local shown line
  # Without --apply the command ends as declined; the line it prints is what is read.
  shown=$(gg "$1" plugin approve --from-lock) || true
  printf '%s\n' "$shown"
  line=$(printf '%s\n' "$shown" | tr '\n' ' ' | tr -s ' ' |
    grep -oE 'gragas plugin approve --from-lock --digest sha256:[0-9a-f]{64} --apply' | head -n 1)
  [ -n "$line" ] || { echo "::error::no approval line in the plan"; return 1; }
  approval=$line
  gg "$1" plugin approve --from-lock --digest "$(grep -oE 'sha256:[0-9a-f]{64}' <<<"$line")" --apply
}

# place_files <folder>: the step after the approval that writes the files the release places in a project. init
# cannot: no plugin is approved when it runs. What gragas prints, the lines it asks for too, is kept in
# $work/preset.out.
place_files() {
  local code=0
  gg "$1" preset --apply >"$work/preset.out" 2>&1 || code=$?
  cat "$work/preset.out"
  [ "$code" = 0 ] || { echo "::error::preset --apply ended $code"; return 1; }
}
