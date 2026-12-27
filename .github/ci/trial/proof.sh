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

# tool_judged <holds.json> <tool>: check writes there how many rules that apply are held, and names each that is open,
# among them every one whose tool it did not judge. So one of the tool's own rules that is not named was judged. The
# file has no list of the rules that apply: the project's parts have to be the witnesses' own.
tool_judged() {
  local rules
  rules=$(witnesses "$2")
  [ -n "$rules" ] || { echo "no rule is named for $2"; return 1; }
  jq -e --arg rules "$rules" '(.holds.held | type) == "number" and .holds.held > 0 and (.holds.open | type) == "array"
    and (($rules | split(" ")) - [.holds.open[].rule] | length) > 0' "$1" >/dev/null 2>&1 ||
    { echo "no rule of $2 alone is judged: $rules"; return 1; }
}
