#!/bin/sh
# sh gate/hatch-staged.sh: print the words that run the pinned hatch for the commit hook's scan (task secrets-staged).
#
# A `go run` of a private module by a commit asks its remote which version the commit is, on every run. So where the
# module cache already holds a version that go recorded as fetched from HATCH_PIN's commit, the words run that version
# with the cache as the only proxy, and nothing is asked. The commit is compared here, against gate/pins.conf, on
# every run: a moved or wrong pin matches no cached version. Without a match (a new machine, CI, a pin just moved) the
# words are the run by commit, which fetches it or fails on it. The push's reads and CI run by commit as before.
set -eu
go_pin="$(sh gate/read-pins.sh GOTOOLCHAIN)"
pin="$(sh gate/read-pins.sh HATCH_PIN)"
module=github.com/birdtable/hatch

by_commit() {
	echo "env GOTOOLCHAIN=$go_pin GOFLAGS=-mod=mod GOWORK=off GOPRIVATE=github.com/birdtable go run $module/cmd/hatch@$pin"
	exit 0
}

cache="$(env GOTOOLCHAIN="$go_pin" go env GOMODCACHE)"
# The words are split by the shell that runs them, so a cache path with a space or a pattern character is not used.
case "$cache" in
/*) ;;
*) by_commit ;;
esac
case "$cache" in
*[!A-Za-z0-9_./-]*) by_commit ;;
esac
for info in "$cache/cache/download/$module/@v/"*.info; do
	[ -f "$info" ] || continue
	grep -q -F "\"Hash\":\"$pin\"" "$info" || continue
	[ -f "${info%.info}.zip" ] || continue
	version="${info##*/}"
	version="${version%.info}"
	case "$version" in
	*[!A-Za-z0-9.+-]*) continue ;;
	esac
	# GONOPROXY=none: the machine's own go env file may name the module private, which would send go to its remote.
	echo "env GOTOOLCHAIN=$go_pin GOFLAGS=-mod=mod GOWORK=off GOPROXY=file://$cache/cache/download GONOPROXY=none GONOSUMDB=github.com/birdtable go run $module/cmd/hatch@$version"
	exit 0
done
by_commit
