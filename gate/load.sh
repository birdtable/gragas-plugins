#!/bin/sh
# sh gate/load.sh <plugin>...: does each real tool load the preset gragas writes from the rule book with this change's
# plugin? For each plugin the change touches (gate/load-plan.sh): the bundle is built, gragas adds it to the
# book and writes the preset anew, the old file taken away first, and the real tool loads that file
# untouched, reports a planted fault, and refuses a broken copy.
# Only a plugin on plugin contract 4 is loaded: one on 3 is not moved yet, is named so, and is not counted as passed.
# The book is a small one of this run's own, made from the rule book at book_sha: its lock holds the plugins loaded
# here and no other, and on the rows of its table rulebook/tools.jsonl hand_written_presets is true for every other
# tool an active or trial rule binds, so that gragas asks no plugin for it, and false for every other row: a marked tool
# no such rule binds, or a plugin serves, is a finding. A bound tool with no row ends the job, named. gragas reads the
# whole book before any approval, and a finding ends the job there. The rule book's own lock is on contract 3, which the
# pinned gragas does not open.
#
# It APPROVES every plugin of that small book's lock, the ones it has just built, each by name, version and digest,
# printed. So it runs on a GitHub-hosted runner alone, which
# holds no secret here and is thrown away after the job. It is never run on anyone's own machine
# (gate/load-refusal-plants.sh goes red when it no longer refuses).
# Env, from the Taskfile: GO_PIN, GRAGAS_PIN. .tools/bin/ast-grep is the pinned release, fetched by the task.
set -eu
if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
  echo "load: refused: this approves a plugin, so it runs on a GitHub-hosted runner alone" >&2
  exit 2
fi
: "${GO_PIN:?load: GO_PIN is not set (run through the Taskfile)}"
: "${GRAGAS_PIN:?load: GRAGAS_PIN is not set (run through the Taskfile)}"
# The one line to change for another head of the rule book.
book_sha=5e144e2fe2e3a8706737ee7775fd8d3eeea7e706

root=$(pwd -P)
base=$(git merge-base origin/main HEAD)
changed=$(git diff --name-only --no-renames "$base" HEAD)
plan=$(printf '%s\n' "$changed" | sh gate/load-plan.sh)
printf '%s\n' "$plan" | sed -n 's/^none \(.*\)/load: \1 is touched, and this job loads no preset of it/p'
# The arguments name the plugins this run loads, when touched: the Taskfile's two tasks share the four
# between them, so that each ends within an extra check's ten minutes.
names=
for name in $(printf '%s\n' "$plan" | sed -n 's/^load //p'); do
  case " $* " in *" $name "*) names="$names$name " ;; esac
done
if [ -z "$names" ]; then
  echo "load: none of $* is touched since $base"
  exit 0
fi
moved=
for name in $names; do
  if jq -e '.contract == 4' plugins/"$name"/*/plugin.json >/dev/null; then
    moved="$moved$name "
  elif jq -e '.contract == 3' plugins/"$name"/*/plugin.json >/dev/null; then
    echo "load: $name is not moved yet (plugin contract 3), so this job loads no preset of it, and nothing of it has passed"
  else
    echo "::error::load: $name: plugin.json's contract is neither 3 nor 4"
    exit 1
  fi
done
names=$moved
if [ -z "$names" ]; then
  echo "load: nothing to load: no touched plugin of $* is on plugin contract 4"
  exit 0
fi
echo "load: $names(changed since $base), with the rule book at $book_sha"

w=$(mktemp -d)
mkdir -p "$w/src" "$w/book" "$w/added" "$w/bundle" "$w/bin"
printf 'version: 1\nprograms:\n  git: %s\n' "$(command -v git)" >"$w/settings.yaml"
export GRAGAS_CONFIG="$w/settings.yaml"
# A state folder of this run's own: the approvals below end with it.
XDG_STATE_HOME="$w/state"
export XDG_STATE_HOME

fetch() {
  git init -q "$1"
  git -C "$1" fetch -q --depth 1 "$2" "$3"
  git -C "$1" checkout -q --detach FETCH_HEAD
}
fetch "$w/src" https://github.com/birdtable/gragas "$GRAGAS_PIN"
# The version given here and GRAGAS_PIN move together: it is the release tagged on the pinned commit, or the last one before it.
env GOTOOLCHAIN="$GO_PIN" GOFLAGS=-mod=readonly GOWORK=off GOPRIVATE=github.com/birdtable CGO_ENABLED=1 go -C "$w/src" build -trimpath -buildvcs=true \
  -ldflags "-X main.version=v0.8.2 -X main.commit=$GRAGAS_PIN" -o "$w/gragas" ./cmd/gragas
fetch "$w/book" https://github.com/birdtable/rulebook "$book_sha"
gragas="$w/gragas"
git init -q "$w/added"

# Each touched plugin's one bundle, added to an empty folder first, so that gragas states its digest.
for name in $names; do
  # A preset of another tool is not removed or checked, so each name is one of the four here.
  version=$(for m in "plugins/$name"/*/plugin.json; do basename "$(dirname "$m")"; done)
  bundle="$w/bundle/$name/$version"
  mkdir -p "$w/bundle/$name"
  cp -R "plugins/$name/$version" "$bundle"
  # A released bundle carries its bytes; one that is not released is built from this change's source.
  if ! grep -q -E "^$name/v$version " RELEASES; then
    env GO_PIN="$GO_PIN" sh gate/build-wasm.sh "plugins/$name" "$bundle/plugin.wasm"
    # TRIAL: the copy's manifest states the module just built.
    jq --arg d "sha256:$(sha256sum "$bundle/plugin.wasm" | cut -d' ' -f1)" '.wasm = $d' "$bundle/plugin.json" >"$w/plugin.json"
    cp "$w/plugin.json" "$bundle/plugin.json"
  fi
  (cd "$w/added" && "$gragas" plugin add "$bundle" --apply)
  # A released version is the bytes its release states, or nothing here is approved.
  released=$(awk -v tag="$name/v$version" '$1 == tag {print $4}' "$root/RELEASES")
  stated=$(jq -r --arg name "$name" '.plugins[] | select(.name == $name) | .digest' "$w/added/plugins/lock.json")
  if [ -n "$released" ] && [ "$released" != "$stated" ]; then
    echo "::error::$name@$version: gragas states $stated, RELEASES holds $released" >&2
    exit 1
  fi
done

cd "$w/book"
[ -f plugins/lock.json ] || { echo "load: the book at $book_sha has no plugins/lock.json" >&2; exit 1; }
# The small book: the loaded plugins alone, and the other bound tools hand-written. It keeps no generated preset, so
# gragas would write none: the tools below load what gragas writes, so the copy keeps them.
served=$(jq -s -c 'map(.tool)' "$w"/bundle/*/*/plugin.json)
others=$(find rulebook -type f -path '*/rules/*.jsonl' -exec cat {} + | jq -s -c --argjson served "$served" \
  '[.[] | select(.status == "active" or .status == "trial") | .bindings[]?.tool] | unique - $served')
rm -rf plugins
cp -R "$w/added/plugins" plugins
missing=$(jq -n -r --argjson others "$others" --slurpfile rows rulebook/tools.jsonl '$others - [$rows[].tool_id] | join(" ")')
if [ -n "$missing" ]; then
  echo "::error::load: no row in rulebook/tools.jsonl for a bound tool: $missing" >&2
  exit 1
fi
jq -c --argjson others "$others" '.hand_written_presets = (.tool_id | IN($others[]))' rulebook/tools.jsonl >"$w/tools.jsonl"
cp "$w/tools.jsonl" rulebook/tools.jsonl
jq '.presets_in_tree = true' rulebook/rulebook.json >"$w/identity.json"
cp "$w/identity.json" rulebook/rulebook.json

# The whole book, before anything is approved: what gragas says of it names each finding, and stays in the log.
echo "================ the small book, read by gragas"
"$gragas" validate

echo "================ approved for this run, by name, version and digest"
jq -r '.plugins[] | "\(.name) \(.version) \(.digest)"' plugins/lock.json >"$w/approve.txt"
while read -r name version digest; do
  echo "approve $name@$version $digest"
  "$gragas" plugin approve "$name@$version" --digest "$digest" --apply </dev/null
done <"$w/approve.txt"

# The old files are taken away, so that what a tool loads below is what gragas wrote now.
# The file's name is read from the plugin's own manifest, what it places or else builds, never listed here.
preset_of() {
  built=$(jq -r '.place[0] // .build.names[0] // empty' "$w/bundle/$1"/*/plugin.json)
  case "$built" in
    '' | *\** | *\?* | *\[*) echo "::error::load: $1: plugin.json names no file it places or builds" >&2; return 1 ;;
  esac
  echo "presets/$1/$built"
}
for name in $names; do
  file=$(preset_of "$name")
  mkdir -p "$(dirname "$file")"
  rm -f "$file"
done
"$gragas" preset --apply
git status --porcelain presets

# The npm packages the bundle's own install names, none published in the last 7 days below them.
npm_install() {
  before=$(date -u -d '7 days ago' +%Y-%m-%dT%H:%M:%SZ)
  # shellcheck disable=SC2046 # one word to a package
  npm install --prefix "$2" --save-exact --legacy-peer-deps --ignore-scripts --before="$before" --no-audit --no-fund \
    --registry=https://registry.npmjs.org/ $(jq -r '[.. | .install? // empty | .[]] | .[] | select(test("[^-]@[0-9]"))' "$1/plugin.json")
}
fail() { echo "::error::$1"; return 1; }

load_eslint() (
  p="$w/eslint"
  mkdir -p "$p/src"
  cp "$1" "$p/eslint.config.js"
  cd "$p"
  printf '{"name": "planted", "private": true, "type": "module"}\n' >package.json
  npm_install "$2" "$p"
  eslint=node_modules/eslint/bin/eslint.js
  node "$eslint" --version
  printf 'export function add(first, second) {\n  return first + second;\n}\n' >src/clean.js
  printf 'export function add(first: any, second: number): number {\n  return first + second;\n}\n' >src/planted.ts
  printf '{"compilerOptions": {"strict": true}, "include": ["src"]}\n' >tsconfig.json
  code=0; node "$eslint" --format json src/planted.ts >planted.json || code=$?
  jq -r '.[].messages[] | "\(.line) \(.ruleId) \(.severity)"' planted.json | tee planted.found
  [ "$code" = 1 ] && grep -q -x -F '1 @typescript-eslint/no-explicit-any 2' planted.found || fail "eslint: the planted any is not reported at error"
  node "$eslint" src/clean.js || fail "eslint: the clean file has a finding, or the file does not load"
  sed 's/^export default \[$/export default [{ "rules": { "no-such-rule-planted": "error" } },/' eslint.config.js >broken.config.js
  if cmp -s eslint.config.js broken.config.js; then fail "eslint: no broken copy was made"; fi
  code=0; node "$eslint" --config broken.config.js src/clean.js >broken.log 2>&1 || code=$?
  [ "$code" = 2 ] && grep -q -F 'no-such-rule-planted' broken.log || fail "eslint: the broken copy loads"
)

load_ast_grep() (
  p="$w/ast-grep"
  mkdir -p "$p"
  cd "$p"
  bin="$root/.tools/bin/ast-grep"
  "$bin" --version
  printf 'package main\n\nvar exitCode = 2\n\n// TODO mend this\nfunc main() {}\n' >main.go
  code=0; "$bin" scan --rule "$1" --json=stream main.go >found.json || code=$?
  jq -r '"\(.range.start.line + 1) \(.ruleId) \(.severity)"' found.json | tee found
  grep -q -E ' error$' found || fail "ast-grep: no planted finding at error (exit $code)"
  cp "$1" broken.yml
  printf -- '---\nid: broken\nlanguage: go\nrule:\n  nosuchmatcher: x\n' >>broken.yml
  code=0; "$bin" scan --rule broken.yml --json=stream main.go >broken.out || code=$?
  [ "$code" != 0 ] && [ ! -s broken.out ] || fail "ast-grep: the broken copy loads"
)

load_golangci_lint() (
  p="$w/golangci"
  mkdir -p "$p/bin" "$p/project"
  # The copies keep the .yml name: under .json the tool reads every number as a float, and some linters refuse one.
  cp "$1" "$p/untouched.yml"
  cd "$w/book"
  # The release the book pins, by the sha256 the book holds for it.
  line=$(sed -n -E 's#^golangci-lint: \{version: ([0-9.]+), linux_amd64: "sha256:([0-9a-f]{64})"\}$#\1 \2#p' tools.yaml)
  [ -n "$line" ] || fail "golangci-lint: the book's tools.yaml has no line of the shape this job reads"
  release=golangci-lint-${line% *}-linux-amd64
  curl --fail --silent --show-error --location --output "$p/bin/$release.tar.gz" \
    "https://github.com/golangci/golangci-lint/releases/download/v${line% *}/$release.tar.gz"
  echo "${line#* }  $p/bin/$release.tar.gz" | sha256sum --check --quiet
  tar -xzf "$p/bin/$release.tar.gz" -C "$p/bin" --strip-components=1 "$release/golangci-lint"
  "$p/bin/golangci-lint" version
  # TRIAL, never merged: the plugin's module over a go.mod example with a .go file beside it, a second example in
  # the same run, by gragas prove with the real tool.
  cd "$w/book"
  printf "tool-paths:\n  '%s':\n    golangci-lint@2.15.0: '%s'\n" "$PWD" "$p/bin/golangci-lint" >>"$GRAGAS_CONFIG"
  d=rulebook/pairs/go.layout.3/1
  # TRIAL: the pair in the form the rulebook's next release has it: a folder a side, no toolchain line, ledger.go beside.
  rm "$d/good.mod" "$d/bad.mod"
  mkdir "$d/good" "$d/bad"
  printf 'module example.com/ledger\n\ngo 1.27.4\n' >"$d/good/go.mod"
  printf 'module example.com/ledger\n\ngo 1.27.4\n\nreplace example.com/other => ../other\n' >"$d/bad/go.mod"
  printf '// Package ledger keeps accounts.\npackage ledger\n' >"$d/good/ledger.go"
  cp "$d/good/ledger.go" "$d/bad/ledger.go"
  git hash-object "$d/bad/go.mod" "$d/bad/ledger.go" "$d/good/go.mod" "$d/good/ledger.go"
  goroot=$(GOTOOLCHAIN="$GO_PIN" go env GOROOT)
  # TRIAL: gragas leaves out of a run's PATH a folder another account can write, so go's whole tree goes into a
  # folder only this account writes. The lines show who may write the folders, and the image's own go.
  ls -ld /opt /opt/hostedtoolcache "$goroot" "$goroot/bin"
  command -v -p go && /usr/bin/go version || echo "no go in the image's own folders"
  cp -R "$goroot" "$w/goroot"
  chmod -R go-w "$w/goroot"
  goroot=$w/goroot
  ls -ld "$w" "$goroot" "$goroot/bin"
  "$goroot/bin/go" version
  code=0; PATH="$goroot/bin:$PATH" GOTOOLCHAIN=local GOWORK=off "$gragas" prove go.layout.3 --level isolated --apply || code=$?
  echo "gragas prove: exit $code"
  echo "VERDICT go.layout.3: $(jq -c '[.cells[] | select(.tool == "golangci-lint" and (.binding | startswith("go.layout.3#"))) | .result]' rulebook/proof/grid.json)"
  jq -r '.cells[] | select(.tool == "golangci-lint") | "\(.binding) \(.tool_version) \(.result) \(.reason // "")"' rulebook/proof/grid.json
  # A pass is the tool red on the bad side and quiet on the good one; anything else ends the job red.
  jq -e '[.cells[] | select(.tool == "golangci-lint" and (.binding | startswith("go.layout.3#")))] | length > 0 and all(.result == "pass")' rulebook/proof/grid.json >/dev/null || fail "golangci-lint: the pair of go.layout.3 does not pass"
)

load_tsc() (
  p="$w/tsc"
  mkdir -p "$p"
  cp "$1" "$p/tsconfig.json"
  cd "$p"
  printf '{"name": "planted", "type": "module"}\n' >package.json
  npm_install "$2" "$p"
  tsc=node_modules/typescript/bin/tsc
  node "$tsc" --version
  # An error only with the file's noUncheckedIndexedAccess.
  printf 'export const first = (all: number[]): number => all[0];\n' >main.ts
  code=0; node "$tsc" -p tsconfig.json --noEmit --pretty false >tool.log 2>&1 || code=$?
  cat tool.log
  [ "$code" != 0 ] && grep -q -E '^main\.ts\(1,[0-9]+\): error TS2322' tool.log || fail "tsc: the planted type error is not reported"
  sed 's/"noUncheckedIndexedAccess"/"noUncheckedIndexedAcces"/' tsconfig.json >broken.json
  if cmp -s tsconfig.json broken.json; then fail "tsc: no broken copy was made"; fi
  code=0; node "$tsc" -p broken.json --noEmit --pretty false >broken.log 2>&1 || code=$?
  [ "$code" != 0 ] && grep -q -F 'noUncheckedIndexedAcces' broken.log || fail "tsc: the broken option is not refused"
  tsc_reads "$p/$tsc"
)

# tsc_reads: the plugin's config read, run on the tool itself. gragas reads a config in a folder of config files
# alone, so the step the plugin plans (its case 1-plan, which its Go tests hold to the plugin) is run here in such a
# folder: the files it places, then the arguments it gives. That print must hold the compiler options of the project's
# own print, and a broken config must still be refused.
tsc_reads() (
  tsc=$1
  plan=$(echo "$root"/plugins/tsc/*/testdata/cases/1-plan/response.json)
  config=$(jq -r '.ok.steps[0].argv[-1] | ltrimstr("{scratch}/")' "$plan")
  mkdir -p project/src project/types
  printf 'export const one = 1;\n' >project/src/one.ts
  printf '{"compilerOptions": {"strict": true, "rootDir": "./src", "outDir": "./out", "typeRoots": ["./types"], "paths": {"@/*": ["./src/*"]}}, "include": ["src"]}\n' >project/base.json
  printf '{"extends": "./base.json"}\n' >project/chain.json
  printf '{"extends": "./chain.json", "compilerOptions": {"noUnusedLocals": true}}\n' >project/include.json
  printf '{"extends": "./base.json", "files": ["src/one.ts"]}\n' >project/files.json
  printf '{"extends": "./base.json", "references": [{"path": "./referred.json"}]}\n' >project/references.json
  printf '{"compilerOptions": {"composite": true}, "files": []}\n' >project/referred.json
  printf '{"compilerOptions": {"noSuchOption": true}, "include": ["src"]}\n' >project/unknown.json
  printf '{"extends": "./unknown.json"}\n' >project/inherited.json
  # read_alone <name>: the planned step, with the project's <name>.json as its tsconfig.json.
  read_alone() {
    dir="alone-$1"
    mkdir "$dir"
    cp project/*.json "$dir/"
    cp "project/$1.json" "$dir/tsconfig.json"
    for placed in $(jq -r '.ok.steps[0].place // [] | .[].path' "$plan"); do
      jq -j --arg path "$placed" '.ok.steps[0].place[] | select(.path == $path) | .data.text' "$plan" >"$dir/$placed"
    done
    node "$tsc" --showConfig -p "$dir/$config"
  }
  for name in include files references; do
    node "$tsc" --showConfig -p "project/$name.json" | jq -S .compilerOptions >"$name.full"
    code=0; read_alone "$name" >"$name.read" || code=$?
    [ "$code" = 0 ] || { cat "$name.read"; fail "tsc: the read of $name.json is refused (exit $code)"; }
    jq -S .compilerOptions "$name.read" >"$name.alone"
    diff "$name.full" "$name.alone" || fail "tsc: the read of $name.json gives other compiler options"
  done
  for name in unknown inherited; do
    code=0; read_alone "$name" >"$name.read" 2>&1 || code=$?
    cat "$name.read"
    [ "$code" != 0 ] && grep -q -F 'error TS5023' "$name.read" || fail "tsc: a broken config is read: $name"
  done
)

# Each plugin is loaded, whatever another's result: one run names every fault. Each load runs as its own
# shell, because `set -e` is off inside a command an `||` follows.
node --version
failed=0
for name in $names; do
  echo "================ $name"
  file="$w/book/$(preset_of "$name")"
  [ -s "$file" ] || { echo "::error::$name: gragas wrote no preset"; failed=1; continue; }
  bundle=$(echo "$w/bundle/$name"/*)
  fn=load_$(echo "$name" | tr - _)
  set +e
  (set -e; "$fn" "$file" "$bundle")
  code=$?
  set -e
  if [ "$code" = 0 ]; then
    echo "RESULT $name: the file loads, a planted fault is reported, the broken copy is refused"
  else
    failed=1
  fi
done
exit "$failed"
