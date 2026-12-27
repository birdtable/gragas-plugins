#!/usr/bin/env bash
# What a person does: a new project for the five tools gragas serves. The project's own code is written here;
# everything else is init's plan, the approvals it names, init --apply, fetch, each line added as gragas printed it,
# and check. Nothing is placed by another command, and no line comes from a manifest or a page. Where a line cannot be
# taken from the output, the run is red and names it.
#
# The third argument is the project:
#   with, without  Go, TypeScript and Markdown; "with" had the rulebook's npm package installed, from the release made
#                  here, and takes it out before init, as the rulebook's page on ESLint says; both go through
#                  untouched.sh, then one planted break for each tool is found by its own run
#   five           a package below and an ast-grep config of its own; ends in five.sh
#   react          a React app, with a tsconfig that turns JSX on; ends in untouched.sh
#   beside         a Go module beside a TypeScript package; ends in untouched.sh, and nothing of a TypeScript tool is
#                  said of the Go module's folder
#   toolsgo        TypeScript with a history, and Go in tools/ alone; ends in untouched.sh, and its check is timed
#   owneslint      a project that had an eslint.config.js of its own; ends in owneslint.sh
#   folder-ts, folder-go  TypeScript alone or Go alone, then the same in a folder of its repository; ends in folder.sh
# PLUGIN_SHAS, "name=sha" pairs, takes those plugins from those commits of this repository. The machine's own settings
# (the tools' programs, the network block) are the trial's, as in the other jobs: they are no file of the project.
#
# Approves plugins, so it refuses any machine but a GitHub-hosted runner.
[ "${GITHUB_ACTIONS:-}" = true ] && [ "${RUNNER_ENVIRONMENT:-}" = github-hosted ] ||
  { echo "this runs on a GitHub-hosted runner alone"; exit 2; }
set -euo pipefail
GRAGAS_SHA=${1:-} RULEBOOK_SHA=${2:-} package=${3:-}
case $package in
with | without | five | react | beside | toolsgo | owneslint | folder-ts | folder-go | pub-ts | pub-go | pub-both | pub-bare) ;;
*) echo "::error::the third argument names no project of this script: $package"; exit 2 ;;
esac
[ -n "$GRAGAS_SHA" ] || { echo "::error::this job's GRAGAS_SHA is empty: no gragas commit is named for it yet"; exit 1; }
# shellcheck source=lib.sh
. .github/ci/trial/lib.sh
left_out=""
if [[ $package == pub-* ]]; then
  # shellcheck source=published-lib.sh
  . .github/ci/trial/published-lib.sh
  what_a_user_has
  if [ "$package" = pub-bare ]; then
    # shellcheck source=published-bare.sh
    . .github/ci/trial/published-bare.sh
  fi
else
  take_plugins
  gragas_and_book
  same_modules
  tools
  case " ${moved[*]} " in
  *" markdownlint-cli2 "*) ;;
  *) echo "::error::markdownlint-cli2 is not on plugin contract 4 in this tree"; exit 1 ;;
  esac
fi

served=(golangci-lint eslint tsc ast-grep markdownlint-cli2)
case $package in
react | folder-ts | pub-ts) served=(eslint tsc ast-grep markdownlint-cli2) ;;
folder-go | pub-go) served=(golangci-lint ast-grep markdownlint-cli2) ;;
esac
folder=$work/person
home=$work/home-person
red=0
fail() {
  echo "::error::$*"
  red=1
}

# The project's own code.
mkdir -p "$folder"
git -C "$folder" init -q -b main
committed "$folder" empty
git -C "$folder" branch base
go_module() {
  mkdir -p "$1"
  printf 'module example.test/%s\n\ngo %s\n' "$2" "${go_pin#go}" >"$1/go.mod"
  printf 'package main\n\nfunc main() {}\n' >"$1/main.go"
}
printf 'node_modules/\n' >"$folder/.gitignore"
printf '# Trial\n\nA new project.\n' >"$folder/README.md"
if [ "$package" != folder-go ] && [ "$package" != pub-go ]; then
  mkdir -p "$folder/src"
  echo '{"name":"trial","private":true,"type":"module"}' >"$folder/package.json"
  echo 'export const answer = 42;' >"$folder/src/answer.ts"
  # A TypeScript project has one, and init proposes the ts part by it.
  echo '{}' >"$folder/tsconfig.json"
fi
# taskfile <folder of the Go module, or none>: Taskfile.yml as a person would write it for that project: without the Go
# commands where there is no Go, and with them in the module's folder where that is not the root.
taskfile() {
  awk -v at="$1" '
    function root(folder) { gsub(/[^\/]+/, "..", folder); return folder }
    /^ .*(gotestsum|DONE 0 tests)/ {
      if (at == "none") next
      if (at != ".") sub(/gotestsum/, "cd " at " \\&\\& gotestsum")
      if (at != ".") sub(/tee out/, "tee " root(at) "/out")
      print; next
    }
    /gofmt|go mod|go vet|go build|go test|golangci-lint|govulncheck|GOFLAGS/ && /^ *(- cmd:|#)/ && !/^# / {
      if (at == "none") { gone = /- cmd:/; next }
      if (at != ".") {
        up = root(at)
        sub(/go mod/, "go -C " at " mod"); sub(/go vet/, "go -C " at " vet"); sub(/go build/, "go -C " at " build")
        sub(/go test/, "go -C " at " test"); sub(/govulncheck \./, "govulncheck -C " at " .")
        if (/cmd: golangci-lint/) { sub(/golangci-lint/, "cd " at " \\&\\& golangci-lint"); sub(/--config /, "--config " up "/") }
      }
    }
    gone && /timeout:/ { gone = 0; next }
    { gone = 0; print }' .github/ci/trial/Taskfile.yml >"$folder/Taskfile.yml"
  echo "---------------- Taskfile.yml, the Go module at: $1"
  cat "$folder/Taskfile.yml"
}
kinds=cli
go_at=.
case $package in
react | folder-ts | pub-ts) go_at=none ;;
beside) go_at=packages/server ;;
toolsgo) go_at=tools ;;
esac
case $package in
with | without | five | owneslint | folder-go | pub-go | pub-both | pub-bare) go_module "$folder" trial ;;
esac
if [ "$package" = pub-bare ]; then
  echo "no settings file"
elif [[ $package == pub-* ]]; then
  # The network block alone, until init's lines are followed: no tool is named yet.
  mkdir -p "$home/.config/gragas"
  (umask 022 && printf 'version: 1\nsandbox: netblock\n' >"$home/.config/gragas/settings.yaml")
else
  machine "$home" "$folder"
fi

if [ "$package" = with ]; then
  if ! in_env "$folder" "$home" npm install --save-dev --no-audit --no-fund "git+file://$from#v$version_made"; then
    echo "::error::the rulebook's npm package can't be had from the release made here: npm's words are above"
    exit 1
  fi
  jq -e --arg v "$version_made" '.name == "gragas-rules" and .version == $v' \
    "$folder/node_modules/gragas-rules/package.json" >/dev/null ||
    { echo "::error::what the release installs is not the package gragas-rules $version_made"; exit 1; }
  echo "installed: gragas-rules $version_made, from the tag of the release made here"
  committed "$folder" "gragas-rules installed"
  in_env "$folder" "$home" npm uninstall --no-audit --no-fund gragas-rules
  jq -e '[.dependencies, .devDependencies] | all(. == null or (has("gragas-rules") | not))' "$folder/package.json" >/dev/null &&
    [ ! -e "$folder/node_modules/gragas-rules" ] ||
    { echo "::error::gragas-rules is still in the project after npm uninstall"; exit 1; }
  echo "taken out: gragas-rules, before init"
fi

if [ "$package" = five ]; then
  echo '{"name":"trial","private":true,"type":"module","workspaces":["packages/*"]}' >"$folder/package.json"
  mkdir -p "$folder/packages/lib/src" "$folder/rules"
  echo '{"name":"lib","version":"0.0.0","private":true,"type":"module"}' >"$folder/packages/lib/package.json"
  echo 'export const below = 1;' >"$folder/packages/lib/src/below.ts"
  echo 'export const tested = 1;' >"$folder/src/answer.test.ts"
  printf 'ruleDirs:\n  - rules\n' >"$folder/sgconfig.yml"
  printf 'id: own-no-debugger\nlanguage: TypeScript\nseverity: error\nrule:\n  pattern: debugger\n' >"$folder/rules/own.yml"
fi

if [ "$package" = react ]; then
  kinds=web-app
  echo '{"compilerOptions":{"jsx":"react-jsx"}}' >"$folder/tsconfig.json"
  printf 'import type { JSX } from "react";\n\nexport function App(): JSX.Element {\n  return <main>Hello</main>;\n}\n' \
    >"$folder/src/app.tsx"
  # A test file with && in its JSX: two React rules need types, which a test file is linted without.
  printf '%s\n' 'import type { JSX } from "react";' '' 'import { App } from "./app.js";' '' \
    'export function Shown({ count }: { count: number }): JSX.Element {' \
    '  return <section>{count > 0 && <App />}</section>;' '}' >"$folder/src/app.test.tsx"
  in_env "$folder" "$home" npm install --silent --no-audit --no-fund --save-exact react react-dom
  in_env "$folder" "$home" npm install --silent --no-audit --no-fund --save-dev --save-exact @types/react @types/react-dom
fi

if [ "$package" = beside ]; then
  echo '{"name":"trial","private":true,"type":"module","workspaces":["packages/*"]}' >"$folder/package.json"
  mkdir -p "$folder/packages/web/src"
  echo '{"name":"web","version":"0.0.0","private":true,"type":"module"}' >"$folder/packages/web/package.json"
  echo 'export const below = 1;' >"$folder/packages/web/src/below.ts"
  go_module "$folder/packages/server" server
fi

if [ "$package" = toolsgo ]; then
  go_module "$folder/tools" tools
  # A history: sixty commits, the merge base at the fortieth.
  for i in $(seq 1 60); do
    echo "export const value$i = $i;" >"$folder/src/value$i.ts"
    committed "$folder" "value $i"
    [ "$i" != 40 ] || git -C "$folder" branch -f base
  done
fi

if [ "$package" = owneslint ]; then
  printf 'export default [\n  { rules: { "no-debugger": "error" } },\n];\n' >"$folder/eslint.config.js"
fi

committed "$folder" project

if [ "$package" = pub-bare ]; then
  bare_set_up
else
  set_up "$folder" --kind project --rulebook gragas-rules --from "$from" --version "$version_made" \
    --kinds "$kinds"
fi

# What init --apply printed, one line to add a row: label, tool, text, place.
rows=$work/rows.tsv
saved=$work/saved
mkdir -p "$saved"
: >"$rows"
noted='([a-z0-9-]+) needs a line, which gragas never writes: (.*) goes in (.*)$'
tooled='^  (import|setting|install|run) ([a-z0-9-]+) +(.*)$'
plain='^  (hook pre-commit|hook pre-push|ci|pointer|ignore) +(.*)$'
placed='^    goes in (.*)$'
whole='^Or save (\.git/hooks/(pre-commit|pre-push)) whole'
block=0 label="" tool="" text="" hook=""
while IFS= read -r row; do
  if [[ $row =~ $noted ]]; then
    printf '%s\t%s\t%s\t%s\n' import "${BASH_REMATCH[1]}" "${BASH_REMATCH[2]}" "${BASH_REMATCH[3]}" >>"$rows"
  elif [[ $row == "Add these to the project,"* ]]; then
    block=1
  elif [ "$block" = 0 ] || [[ $row == "  ("* ]]; then
    continue
  elif [[ $row =~ $placed ]]; then
    [ -n "$label" ] || { fail "a place with no line before it: $row"; continue; }
    printf '%s\t%s\t%s\t%s\n' "$label" "$tool" "$text" "${BASH_REMATCH[1]}" >>"$rows"
    label=""
  elif [[ $row =~ $tooled ]]; then
    label=${BASH_REMATCH[1]} tool=${BASH_REMATCH[2]} text=${BASH_REMATCH[3]}
  elif [[ $row =~ $plain ]]; then
    label=${BASH_REMATCH[1]} tool=- text=${BASH_REMATCH[2]}
  elif [[ $row =~ $whole ]]; then
    hook=${BASH_REMATCH[1]##*/}
    : >"$saved/$hook"
  elif [[ $row == "  |"* && -n $hook ]]; then
    row=${row#"  |"}
    printf '%s\n' "${row# }" >>"$saved/$hook"
  elif [[ $row == "  "* ]]; then
    fail "a line of a kind this job does not know: $row"
  elif [[ -z $row || $row == "Take these out,"* || $row == "Once these are in, check names any step still to add." ]]; then
    block=0
  else
    # The block ends on an empty row: any other row at the margin is the rest of a line gragas broke.
    fail "a broken row in the printed block: $row"
  fi
done <"$work/init.out"
awk '!seen[$0]++' "$rows" >"$rows.once"
echo "---------------- the lines read from init --apply"
cat "$rows.once"

# refs <text>: the files of the release or of the installed package that a line names.
refs() { grep -oE '(\.gragas/presets|node_modules/gragas-rules)/[A-Za-z0-9._/-]+' <<<"$1" || true; }
declare -A named words run
for name in "${served[@]}"; do named[$name]="" words[$name]="" run[$name]=""; done

# The install lines first, each as printed.
while IFS=$'\t' read -r label tool text where; do
  [ "$label" = install ] || continue
  read -r -a argv <<<"$text"
  if [[ $text == "install "* || $text == *[\$\'\"\`\;\|\&\<\>]* ]]; then
    fail "the install line of $tool is no line to run as printed: $text"
    continue
  fi
  echo "---------------- $text"
  in_env "$folder" "$home" env GOTOOLCHAIN="$go_pin" GOBIN="$work/gobin" "${argv[@]}" ||
    fail "the install line of $tool failed: $text"
done <"$rows.once"

# json_line <file> <key> <value> <filter>: the value at, or one more entry of, a key of a JSON file.
json_line() {
  [ -f "$1" ] || echo '{}' >"$1"
  jq --arg k "$2" --argjson v "$3" "$4" "$1" >"$work/json.new" && cp "$work/json.new" "$1"
}
# yaml_line <file> <key> <value> <entry|value>: the same in a YAML file that holds nothing but what is added here.
yaml_line() {
  if [ "$4" = value ]; then
    ! grep -q "^$2:" "$1" 2>/dev/null && printf '%s: %s\n' "$2" "$3" >>"$1"
  elif [ ! -f "$1" ]; then
    printf '%s:\n  - %s\n' "$2" "$3" >"$1"
  else
    [ "$(grep -E '^[^ ]' "$1" | tail -n 1)" = "$2:" ] && printf '  - %s\n' "$3" >>"$1"
  fi
}

# Then every line that goes in a file, at the place its own words name.
at_value='^the value at /([A-Za-z0-9_-]+) in (.+)$'
at_entry='^an entry of the list at /([A-Za-z0-9_-]+) in (.+)$'
at_import='^a line among the imports at the top of (.+)$'
at_exported='^an entry of the list (.+) exports$'
at_line='^a line of ([^ ]+)$'
modules=$work/modules
mkdir -p "$modules"
: >"$modules/files"
while IFS=$'\t' read -r label tool text where; do
  case $label in
  install) continue ;;
  run)
    run[$tool]=$text
    continue
    ;;
  "hook "*)
    [ -s "$saved/${label#hook }" ] || fail "the hook ${label#hook } has lines and no file to save whole: $text"
    continue
    ;;
  esac
  if [[ $where == "no file gragas can name:"* ]]; then
    if [ "$label" = ci ]; then
      echo "not added, since gragas names no file for it: ci $text"
    else
      fail "$label $tool goes in no file gragas can name: $text"
    fi
    continue
  fi
  [ "$tool" = - ] || named[$tool]+=" $(refs "$text" | tr '\n' ' ')"
  if [ "$where" = "the words of the command line that runs the tool" ]; then
    words[$tool]+=" $text"
    continue
  fi
  place=${where%%;*}
  place=${place%" and has to be executable"}
  place=${place%", which is not there yet"}
  file="" key="" how=""
  if [[ $place =~ $at_value ]]; then
    how=value key=${BASH_REMATCH[1]} file=${BASH_REMATCH[2]}
  elif [[ $place =~ $at_entry ]]; then
    how=entry key=${BASH_REMATCH[1]} file=${BASH_REMATCH[2]}
  elif [[ $place =~ $at_import ]]; then
    how=imports file=${BASH_REMATCH[1]}
  elif [[ $place =~ $at_exported ]]; then
    how=entries file=${BASH_REMATCH[1]}
  elif [[ $place =~ $at_line ]]; then
    how=line file=${BASH_REMATCH[1]}
  fi
  if [ -z "$how" ] || [[ $file == /* || $file == *..* || $file == */* ]]; then
    fail "$label $tool: this job can't tell where the line goes from '$where': $text"
    continue
  fi
  case $how in
  line) printf '%s\n' "$text" >>"$folder/$file" ;;
  imports | entries)
    printf '%s\n' "$text" >>"$modules/$file.$how"
    echo "$file" >>"$modules/files"
    ;;
  *)
    case $file in
    *.json | *.jsonc)
      # shellcheck disable=SC2016 # $k and $v are jq's
      filter='.[$k] = $v'
      # shellcheck disable=SC2016
      [ "$how" = value ] || filter='.[$k] += [$v]'
      json_line "$folder/$file" "$key" "$text" "$filter" || fail "$label $tool: $text could not be put into $file"
      ;;
    *.yml | *.yaml)
      yaml_line "$folder/$file" "$key" "$text" "$how" || fail "$label $tool: $text could not be put into $file"
      ;;
    *) fail "$label $tool: this job writes no line into $file: $text" ;;
    esac
    ;;
  esac
done <"$rows.once"

# A config that is a program: its imports, and the list it exports.
while IFS= read -r file; do
  # The project's own config, where init names it: its imports go on top, its entries last in the list.
  if [ "$package" = owneslint ] && [ "$file" = eslint.config.js ]; then
    {
      cat "$modules/$file.imports" 2>/dev/null || true
      awk -v add="$(sed 's/^/  /' "$modules/$file.entries" 2>/dev/null)" '$0 == "];" { print add } { print }' "$folder/$file"
    } >"$work/own.new"
    cp "$work/own.new" "$folder/$file"
    continue
  fi
  if [ -e "$folder/$file" ] || [ ! -f "$modules/$file.imports" ] || [ ! -f "$modules/$file.entries" ]; then
    fail "$file: the printed lines do not make this file (imports and list entries, into a new file)"
    continue
  fi
  {
    cat "$modules/$file.imports"
    printf '\nexport default [\n'
    sed 's/^/  /' "$modules/$file.entries"
    printf '];\n'
  } >"$folder/$file"
done < <(sort -u "$modules/files")

committed "$folder" "the printed lines" || fail "the project could not be committed"
# The hooks, saved whole as printed, after the commit they would judge.
for hook in pre-commit pre-push; do
  if [ -s "$saved/$hook" ]; then
    install -m 755 "$saved/$hook" "$folder/.git/hooks/$hook"
  else
    fail "init --apply printed no $hook hook to save whole"
  fi
done
echo "---------------- the project's files"
git -C "$folder" ls-files

if [[ $package == pub-* ]]; then
  echo "---------------- the plugins the lock holds"
  cat "$folder/.gragas/lock.json"
  echo
fi
if [ "$package" = pub-bare ]; then
  gg "$folder" check || true
  echo "---------------- a commit through the printed hooks" >>"$walk"
  code=0
  in_env "$folder" "$home" env GIT_AUTHOR_NAME=trial GIT_AUTHOR_EMAIL=trial@example.invalid \
    GIT_COMMITTER_NAME=trial GIT_COMMITTER_EMAIL=trial@example.invalid git commit --allow-empty -m "a first commit" \
    >>"$walk" 2>&1 || code=$?
  echo "exit $code" >>"$walk"
  exit "$red"
fi
if [[ $package == pub-* ]]; then
  echo "---------------- the first check, after init's lines alone: no tool is named in the settings"
  gg "$folder" check || echo "check ended $?"
  outside_tools
  machine "$home" "$folder"
fi

# For each tool: the files its lines name are there.
[ "$package" = folder-go ] || [ "$package" = pub-go ] || [ -f "$folder/.gragas/presets/eslint/eslint.config.mjs" ] ||
  fail ".gragas/presets/eslint/eslint.config.mjs is not there after init --apply"
for name in "${served[@]}"; do
  read -r -a argv <<<"${named[$name]} $(refs "${run[$name]}" | tr '\n' ' ')"
  [ "${#argv[@]}" -gt 0 ] || fail "$name: no printed line names a file of the release"
  for file in "${argv[@]+"${argv[@]}"}"; do
    [ -e "$folder/$file" ] || fail "$name: the file its line names is not there: $file"
  done
done

if [ "$package" = five ]; then
  # shellcheck source=five.sh
  . .github/ci/trial/five.sh
  exit 0
fi

case $package in
owneslint)
  taskfile "$go_at"
  git -C "$folder" add Taskfile.yml
  # shellcheck source=owneslint.sh
  . .github/ci/trial/owneslint.sh
  exit 0
  ;;
folder-*)
  # shellcheck source=folder.sh
  . .github/ci/trial/folder.sh
  exit 0
  ;;
react | beside | toolsgo)
  # shellcheck source=untouched.sh
  . .github/ci/trial/untouched.sh
  # shellcheck source=after.sh
  . .github/ci/trial/after.sh
  exit 0
  ;;
esac

# shellcheck source=untouched.sh
. .github/ci/trial/untouched.sh

# check read every one of them.
gg "$folder" check || echo "check ended $?"
not_checked "$folder" "$(printf '%s\n' "${served[@]}" | jq -R . | jq -sc .)" ||
  fail "check did not read every tool; its rows are above"

# For each tool: one planted break of a rule of it, found by the tool's own run. The run line is the printed one;
# ast-grep and markdownlint-cli2 have none printed, so their plain command is run, from the printed install.
own_run() {
  in_env "$folder" "$home" env PATH="$work/gobin:$PATH" GOTOOLCHAIN="$go_pin" "$@" 2>&1
}
# With warns=1 the rule is one the release sets as a warning: the tool names it as such, and ends 0.
planted() {
  local name=$1 file=$2 content=$3 finding=$4 code=0 line out
  shift 4
  [[ " ${served[*]} " == *" $name "* ]] || return 0
  line=${run[$name]:-}
  local argv
  if [ -n "$line" ]; then
    read -r -a argv <<<"$line"
  elif [ $# -gt 0 ]; then
    argv=("$@")
  else
    fail "$name: init --apply printed no run line"
    return 0
  fi
  local more
  read -r -a more <<<"${words[$name]}"
  # The printed run line may hold those words already.
  [[ " ${argv[*]} " == *" ${more[*]-} "* ]] || argv+=("${more[@]+"${more[@]}"}")
  out=$(own_run "${argv[@]}") || true
  ! grep -q -E "$finding" <<<"$out" || { fail "$name: $finding is found before it is planted"; return 0; }
  printf '%b' "$content" >"$folder/$file"
  out=$(own_run "${argv[@]}") || code=$?
  rm -f "$folder/$file"
  echo "---------------- $name, with a planted break: ${argv[*]} (ended $code)"
  printf '%s\n' "$out"
  if [ -n "${warns:-}" ]; then
    { [ "$code" = 0 ] && grep -q -E "warning.*$finding" <<<"$out"; } || fail "$name: its own run did not warn of $finding"
  else
    { [ "$code" != 0 ] && grep -q -E "$finding" <<<"$out"; } || fail "$name: its own run did not find $finding"
  fi
}
planted golangci-lint planted.go 'package main\n\nfunc neverCalled() {}\n' 'neverCalled.*unused'
planted eslint src/planted.ts '// eslint-disable-next-line\nexport const planted = 1;\n' 'no-unlimited-disable'
planted tsc src/planted.ts 'export function planted(): void {\n  const unused = 1;\n}\n' 'TS6133'
[ "$package" = pub-go ] || planted ast-grep src/planted.ts '// TODO later\nexport const planted = 1;\n' 'code-comments-2-todo-ts' \
  node_modules/.bin/ast-grep scan
# shellcheck disable=SC2016 # the backticks are Markdown's
warns=1 planted markdownlint-cli2 planted.md '# Planted\n\n```\ntext\n```\n' 'MD040' \
  node_modules/.bin/markdownlint-cli2 planted.md

if [[ $package == pub-* ]]; then
  echo "---------------- check --json, by name"
  jq -c '{word, findings: [.findings[] | {kind, rule, entity, fails}], not_checked: [.not_checked[].msg]}' \
    "$work/base.json" || echo "not read"
fi
if [ "$package" = pub-both ]; then
  echo "---------------- check with Ubuntu's own user namespace setting, as a user's machine has it"
  sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=1
  rm -f "$folder/.gragas/holds.json"
  gg "$folder" check || echo "check ended $?"
fi

[ "$red" = 0 ] || { echo "::error::red: the errors above name each thing that failed"; exit 1; }
echo "a new project, $package: its ${#served[@]} tools served"
