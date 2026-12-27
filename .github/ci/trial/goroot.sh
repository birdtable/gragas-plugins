# shellcheck shell=bash
# Sourced by untouched.sh for a project whose Go module is at its root, after the first check: there check holds the
# project to its tier contract. The person has saved both hooks where init says, in git's own folder, and now does
# what check's findings and init's words say, one after the other, and nothing else. The hook's command is run as
# printed; the call check misses is added as check names it.

# said_of <name> <rule>: what the check of that name found for the rule.
said_of() {
  jq -r --arg rule "$2" '.findings[] | select((.rule // "") == $rule or (.msg | startswith($rule + " "))) | .msg' "$work/$1.json"
}

echo "---------------- the tier contract's findings of the first check"
said_of first gates.hooks.1
said_of first gates.hooks.4
said_of first gates.command.1

# The hooks: check finds none in the repository, and says that git reads such a folder only once it is told to.
[[ $(said_of first gates.hooks.1) == *"there is no pre-push hook file"*"core.hooksPath"* ]] ||
  fail "check of hooks saved where init says has no gates.hooks.1 that says how git is told of the folder"
tell=$(tr -s '[:space:]' ' ' <"$work/init.out" | grep -oE 'git config core\.hooksPath \.githooks' | head -n 1) || tell=""
if [ -z "$tell" ]; then
  fail "init prints no command that tells git of the folder .githooks"
else
  mkdir -p "$folder/.githooks"
  for hook in pre-commit pre-push; do
    install -m 755 "$folder/.git/hooks/$hook" "$folder/.githooks/$hook" || fail "no $hook hook to move to .githooks"
    rm -f "$folder/.git/hooks/$hook"
  done
  read -r -a argv <<<"$tell"
  echo "---------------- $tell"
  in_env "$folder" "$home" "${argv[@]}" || fail "the printed command failed: $tell"
fi

# The land task's CI job, where check asks for it.
if [[ $(said_of first gates.command.1) == *'no job in .github/workflows runs "task landing"'* ]]; then
  printf '      - run: task landing\n' >>"$folder/.github/workflows/check.yml"
fi
rm -f "$folder/.gragas/holds.json"
git -C "$folder" add -A || fail "the moved hooks could not be staged"

if read_check hooks; then
  [ -z "$(said_of hooks gates.hooks.1)" ] || { said_of hooks gates.hooks.1; fail "check still finds no pre-push hook"; }
  call=$(said_of hooks gates.hooks.4)
  echo "$call"
  if [[ $call == *'it lacks "task pre-push"'* ]]; then
    printf 'task pre-push\n' >>"$folder/.githooks/pre-push"
  else
    fail "check does not name the call the printed pre-push hook lacks"
  fi
  rm -f "$folder/.gragas/holds.json"
  git -C "$folder" add -A || fail "the hook's call could not be staged"
fi

# A stand-in for go-task, which only writes down what it is called with: what is shown is that a push runs the hook and
# the hook its call. What the project's own tier does isn't run, and nothing here says it was.
printf '#!/bin/sh\necho "$*" >>"%s"\n' "$work/task.calls" >"$work/bin/task"
chmod 755 "$work/bin/task"
