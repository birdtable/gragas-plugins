# shellcheck shell=bash
# What a user has, for the trial of what is published: the released gragas, the rulebook from GitHub, and the tools
# outside the project. Nothing of gragas, of the rulebook or of a plugin is built or copied here. Sourced after lib.sh.

# release_of <tag> <folder>: the linux_amd64 archive of the release page, held to the page's checksums.txt.
release_of() {
  local tag=$1 into=$2 archive=gragas_${1#v}_linux_amd64.tar.gz file said
  mkdir -p "$into"
  for file in "$archive" checksums.txt; do
    curl -fsSL --retry 3 -o "$into/$file" "https://github.com/birdtable/gragas/releases/download/$tag/$file"
  done
  (cd "$into" && grep -F " $archive" checksums.txt | sha256sum -c - && tar -xzf "$archive" --strip-components=1)
  said=$("$into/gragas" --version 2>&1) || { echo "::error::gragas $tag --version: $said"; exit 1; }
  echo "\$ gragas --version, of the $tag archive: $said"
  [[ $said == *"${tag#v}"* ]] || { echo "::error::the $tag archive's gragas does not say $tag"; exit 1; }
}

what_a_user_has() {
  release_of v0.7.0 "$work/release"
  gragas=$work/release/gragas
  from=https://github.com/birdtable/rulebook
  version_made=4.0.0
  # The versions the release's install lines name.
  eslint_version=10.16.0 tsc_version=6.0.3 astgrep_version=0.51.0 markdownlint_version=0.24.0 lint_version=2.15.0
  if [ "${package:-}" != pub-bare ]; then
    GRAGAS_GIT=$(command -v git)
    export GRAGAS_GIT
    # Ubuntu's AppArmor refuses the user namespace the network block needs.
    sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0
  fi
  mkdir -p "$work/bin"
  install -m 755 "$(node -p process.execPath)" "$work/bin/node"
  local goroot
  goroot=$(env GOTOOLCHAIN="$go_pin" go env GOROOT)
  export PATH="$work/bin:$goroot/bin:$PATH"
  echo "node $(node --version), npm $(npm --version), $(go version)"
  : >"$work/checks.txt"
  trap 'echo "---------------- every check, its exit and its time"; cat "$work/checks.txt"' EXIT
}

# outside_tools: gragas starts no program below the project, so each tool is installed outside it, as gragas's
# docs/settings.md says.
outside_tools() {
  npm install --silent --ignore-scripts --no-audit --no-fund --legacy-peer-deps -g --prefix "$work/npm" \
    "eslint@$eslint_version" "typescript@$tsc_version" "@ast-grep/cli@$astgrep_version" \
    "markdownlint-cli2@$markdownlint_version"
  local binary
  binary=$(find "$(npm root -g --prefix "$work/npm")/@ast-grep" -path '*cli-linux-x64-gnu/ast-grep' -type f)
  install -m 755 "$binary" "$work/bin/ast-grep"
  rm "$work/npm/bin/ast-grep"
  env GOBIN="$work/bin" GOTOOLCHAIN="$go_pin" CGO_ENABLED=0 \
    go install "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v$lint_version"
}

# gg as lib.sh has it, and each check's exit and time kept.
gg() {
  local folder=$1 code=0 start
  shift
  start=$(now_ms)
  in_env "$folder" "$work/home-$(basename "$folder")" env GRAGAS_BASE_REF=base COLUMNS=10000 "$gragas" "$@" </dev/null ||
    code=$?
  [ "$1" != check ] ||
    echo "$(basename "$folder"): gragas $* ended $code after $(($(now_ms) - start)) ms" >>"$work/checks.txt"
  return "$code"
}
