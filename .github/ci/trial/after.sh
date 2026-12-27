# shellcheck shell=bash
# Sourced by person.sh after untouched.sh, for the projects that ask one thing more.
if [ "$package" = beside ] && [ -f "$work/base.json" ]; then
  # Listed or failing, not checked or exempt: no row of a TypeScript tool names the Go module's folder.
  wrong=$(jq -c '(.findings[], .not_checked[]) | select((tostring | contains("packages/server")) and
    (tostring | test("eslint|tsc|tsconfig|TypeScript")))' "$work/base.json")
  [ -z "$wrong" ] || { printf '%s\n' "$wrong"; fail "check says something of a TypeScript tool for the Go module"; }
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
