# shellcheck shell=bash
# The lines that judge a run, apart, so that each can be tried on a file alone.

# digest_is <file> <sha256>: the file is there and has that sha256. No sha256 to compare with is a failure.
digest_is() {
  local have
  [[ $2 =~ ^[0-9a-f]{64}$ ]] || { echo "no expected sha256 is given"; return 1; }
  [ -f "$1" ] || { echo "no file to take a sha256 of: $1"; return 1; }
  have=$(shasum -a 256 "$1") || return 1
  have=${have%% *}
  [ "$have" = "$2" ] || { echo "sha256 $have, expected $2"; return 1; }
}

# witnesses <tool>: rules of the rulebook that this tool alone checks.
witnesses() {
  case $1 in
  golangci-lint) echo "go.errors.1 go.errors.2 go.style.4 go.logging.1 go.concurrency.4" ;;
  eslint) echo "ts.type-safety.1 ts.type-safety.2 ts.errors.1" ;;
  tsc) echo "ts.compiler.1 ts.compiler.3" ;;
  ast-grep) echo "ts.runtime.2 gates.command.8" ;;
  markdownlint-cli2) echo "docs.markdown.1" ;;
  esac
}

# tool_judged <holds.json> <tool> <pin.json>: check writes in the first how many rules that apply are held, and names
# each that is open, among them every one whose tool it did not judge. It has no list of the rules that apply: a rule
# applies only where the first word of its id is a part of the pin. So one of the tool's own rules that is of such a
# part and is not named open was judged. A tool none of whose rules applies has none held, and is red.
tool_judged() {
  local rules
  rules=$(witnesses "$2")
  [ -n "$rules" ] || { echo "no rule is named for $2"; return 1; }
  jq -e --arg rules "$rules" --slurpfile pin "$3" '
    [$pin[0].tags[] | select(startswith("part:")) | ltrimstr("part:")] as $parts
    | (.holds.held | type) == "number" and .holds.held > 0 and (.holds.open | type) == "array"
    and ([.holds.open[].rule] as $open
      | [$rules | split(" ")[] | select((split(".")[0]) as $p | $parts | index([$p]))] - $open | length) > 0' \
    "$1" >/dev/null 2>&1 || { echo "no rule of $2 alone is judged: $rules"; return 1; }
}

# tool_open <holds.json> <tool> <pin.json>: the other way round, for a tool that check did not judge: each rule named
# for it above that is of a part of the pin stands among the open ones, as one that could not be compared.
tool_open() {
  local rules
  rules=$(witnesses "$2")
  [ -n "$rules" ] || { echo "no rule is named for $2"; return 1; }
  jq -e --arg rules "$rules" --slurpfile pin "$3" '
    [$pin[0].tags[] | select(startswith("part:")) | ltrimstr("part:")] as $parts
    | [$rules | split(" ")[] | select((split(".")[0]) as $p | $parts | index([$p]))] as $asked
    | [.holds.open[] | select(.why | contains("could not be compared")) | .rule] as $open
    | ($asked | length) > 0 and ($asked - $open | length) == 0' \
    "$1" >/dev/null 2>&1 || { echo "a rule of $2 alone is not told as one that could not be compared: $rules"; return 1; }
}

# calls <log>: each plugin call a measuring build said: plugin, operation, time.
calls() { awk '$1 == "call-time" { printf "%s %s %.0f ms\n", $2, $3, $4 / 1e6 }' "$1"; }

# calls_within <log> <ms>: the log says a call of ast-grep, and no call in it took longer.
calls_within() {
  awk -v mark="$2" '$1 == "call-time" { if ($2 == "ast-grep") seen = 1
      if ($4 / 1e6 > mark) { printf "over %d ms: %s %s %.0f ms\n", mark, $2, $3, $4 / 1e6; over = 1 } }
    END { if (!seen) print "no call of ast-grep is said"; exit (over || !seen) }' "$1"
}

# slowest <log>...: the slowest call of them all, in one line.
slowest() {
  awk '$1 == "call-time" && $4 + 0 > took { took = $4 + 0; plugin = $2; op = $3; file = FILENAME }
    END { if (plugin == "") print "slowest call: none is said"
      else { sub(/.*\//, "", file); sub(/\.log$/, "", file)
        printf "slowest call: %s %s %.0f ms (release %s)\n", plugin, op, took / 1e6, file } }' "$@"
}
