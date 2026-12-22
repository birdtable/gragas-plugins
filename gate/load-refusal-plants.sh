#!/bin/sh
# sh gate/load-refusal-plants.sh: gate/load.sh approves plugins, so it must refuse everywhere but on a
# GitHub-hosted runner. Each plant runs it outside one, without GO_PIN and GRAGAS_PIN: with the refusal
# lost, the script stops at the next line and approves nothing. The words are asked for, not the exit code
# alone, which a missing GO_PIN can share.
set -eu
failed=0
plant() {
  what=$1
  shift
  code=0
  said=$(env -u GO_PIN -u GRAGAS_PIN -u GITHUB_ACTIONS -u RUNNER_ENVIRONMENT "$@" sh gate/load.sh 2>&1) || code=$?
  case "$code $said" in
    "2 load: refused: this approves a plugin"*) echo "load-refusal: $what is refused" ;;
    *)
      echo "::error::load-refusal: $what is not refused (exit $code): $said"
      failed=1
      ;;
  esac
}
plant "neither variable"
plant "GITHUB_ACTIONS alone" GITHUB_ACTIONS=true
plant "a self-hosted runner" GITHUB_ACTIONS=true RUNNER_ENVIRONMENT=self-hosted
exit "$failed"
