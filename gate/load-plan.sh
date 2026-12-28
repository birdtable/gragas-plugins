#!/bin/sh
# sh gate/load-plan.sh: reads the changed paths on stdin, one to a line, and prints which plugins gate/load.sh
# loads for them: "load <name>" for a plugin whose preset a real tool loads, "none <name>" for a touched
# plugin that has no such step yet. A change to the load job's own files loads every one of them.
#   sh gate/load-plan.sh --plants   holds the lines above to planted lists of paths
set -eu
loaders="ast-grep eslint golangci-lint tsc"

plan() {
  paths=$(cat)
  # The job's own files, the pins it runs with, and the hatch that fetches its ast-grep.
  if printf '%s\n' "$paths" | grep -q -x -E 'gate/(load(-plan)?\.sh|pins\.conf|hatch\.sh|go-tool\.sh)|tools/hatch\.(mod|sum)'; then
    for n in $loaders; do echo "load $n"; done
  fi
  printf '%s\n' "$paths" | sed -n -E 's#^plugins/([a-z0-9-]+)/.+$#\1#p' | while IFS= read -r n; do
    case " $loaders " in *" $n "*) echo "load $n" ;; *) echo "none $n" ;; esac
  done
}

if [ "${1:-}" != --plants ]; then
  plan | LC_ALL=C sort -u
  exit 0
fi

bad=0
# holds <name> <changed paths> <the plan wanted>
holds() {
  got=$(printf '%b' "$2" | sh "$0" | tr '\n' ',')
  [ "$got" = "$3" ] || { echo "load-plan: plant '$1': '$got', not '$3'" >&2; bad=1; }
}
all="load ast-grep,load eslint,load golangci-lint,load tsc,"
holds "one plugin" 'plugins/eslint/main.go\nplugins/eslint/3.1.0/plugin.json\n' "load eslint,"
holds "two plugins" 'plugins/tsc/main.go\nplugins/ast-grep/merge.go\n' "load ast-grep,load tsc,"
holds "a plugin with no step" 'plugins/gitleaks/main.go\n' "none gitleaks,"
holds "a file beside the plugins" 'plugins/README.md\nplugins/installs.yaml\nREADME.md\n' ""
holds "nothing" '' ""
holds "the job itself" 'gate/load.sh\n' "$all"
holds "the plan itself" 'gate/load-plan.sh\n' "$all"
holds "a pin moved" 'gate/pins.conf\n' "$all"
holds "hatch's pin moved" 'tools/hatch.mod\n' "$all"
holds "another tool's pin moved" 'tools/gitleaks.mod\n' ""
[ "$bad" = 0 ] || exit 1
echo "load-plan: 10 plants, each as wanted"
