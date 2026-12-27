# shellcheck shell=bash
# Sourced by person.sh after untouched.sh, for the projects that ask one thing more.
if [ "$package" = beside ] && [ -f "$work/base.json" ]; then
  # Listed or failing, not checked or exempt: no row of a TypeScript tool names the Go module's folder.
  wrong=$(jq -c '(.findings[], .not_checked[]) | select((tostring | contains("packages/server")) and
    (tostring | test("eslint|tsc|tsconfig|TypeScript")))' "$work/base.json")
  [ -z "$wrong" ] || { printf '%s\n' "$wrong"; fail "check says something of a TypeScript tool for the Go module"; }
fi
case $go_at in
. | none) ;;
*)
  # golangci-lint can't run from the root here, so no printed hook does it, and the page's way out is run as it says:
  # in the module's folder, with the placed config by its path from there.
  ! grep -q golangci-lint "$saved/pre-commit" "$saved/pre-push" || fail "a printed hook runs golangci-lint, with no go.mod at the root"
  up=$(sed 's|[^/][^/]*|..|g' <<<"$go_at")
  below_run() {
    in_env "$folder/$go_at" "$home" env PATH="$work/gobin:$PATH" GOTOOLCHAIN="$go_pin" \
      golangci-lint run --config "$up/.gragas/presets/golangci-lint/.golangci.yml"
  }
  echo "---------------- in $go_at: golangci-lint run --config $up/.gragas/presets/golangci-lint/.golangci.yml"
  below_run || fail "golangci-lint does not pass in the module's folder with the placed config"
  # The same command with one break of a placed rule: red, and by the name of the linter that found it.
  printf 'package main\n\nfunc neverCalled() {}\n' >"$folder/$go_at/planted.go"
  ended=0
  below_run >"$work/below.out" 2>&1 || ended=$?
  rm -f "$folder/$go_at/planted.go"
  echo "---------------- the same, with a planted break (ended $ended)"
  cat "$work/below.out"
  { [ "$ended" != 0 ] && grep -q -E 'neverCalled.*unused' "$work/below.out"; } ||
    fail "golangci-lint in the module's folder did not find the planted break by the name of its linter"
  ;;
esac
if [ "$package" = react ]; then
  echo "---------------- ESLint's own run over the project, its test file among them"
  in_env "$folder" "$home" node_modules/.bin/eslint --format json . >"$work/react-eslint.json" 2>"$work/react-eslint.err" ||
    { cat "$work/react-eslint.err"; fail "ESLint does not pass over the untouched React project"; }
  jq -r '.[] | .filePath as $file | .messages[] | "\($file): \(.ruleId // "no rule"): \(.message)"' "$work/react-eslint.json" || true
  jq -e 'any(.[]; .filePath | endswith("/src/app.test.tsx"))' "$work/react-eslint.json" >/dev/null ||
    fail "ESLint did not lint the React project's test file"
fi
if [ "$package" = toolsgo ] || [ "$package" = react ]; then
  git -C "$folder" log --oneline | wc -l | sed 's/^ */commits of the project: /'
  slowest=0
  for i in 1 2 3; do
    rm -f "$folder/.gragas/holds.json"
    ended=0
    began=$(now_ms)
    gg "$folder" check >"$work/timed.out" 2>&1 || ended=$?
    ms=$(($(now_ms) - began))
    echo "check $i of the project $package: $ms ms, ended $ended"
    [ "$ended" = 0 ] || { cat "$work/timed.out"; fail "the timed check $i ended $ended"; }
    [ "$ms" -le "$slowest" ] || slowest=$ms
  done
  echo "slowest of three: $slowest ms; the line is 38000 ms, the mark 60000 ms"
  [ "$slowest" -le 60000 ] || fail "over the mark: $slowest ms"
  echo "---------------- by plugin and by call, a check of its own"
  rm -f "$folder/.gragas/holds.json"
  if calls_build; then calls_of "$folder"; else fail "the build that says each call could not be made"; fi
fi
[ "$red" = 0 ] || { echo "::error::red: the errors above name each thing that failed"; exit 1; }
echo "proved: the untouched project $package ends on done"
