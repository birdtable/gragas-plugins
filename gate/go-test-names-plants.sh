#!/bin/sh
# sh gate/go-test-names-plants.sh <GOTOOLCHAIN> <go test flags...>: on a throwaway module, go test under the flags of
# go-tests names a test that passed, and one that was skipped with its reason, and still fails on a red test, whose
# output stays.
set -eu
toolchain="$1"; shift
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
fail() { echo "go-test-names-plants: $*" >&2; cat "$tmp/out" >&2; exit 1; }
printf 'module example.com/plant\n\ngo 1.24\n' > "$tmp/go.mod"
cat > "$tmp/plant_test.go" <<'GO'
package plant

import "testing"

func TestPlantPasses(t *testing.T)  {}
func TestPlantSkipped(t *testing.T) { t.Skip("planted reason") }
func TestPlantRed(t *testing.T) {
	if testing.Short() {
		t.Error("planted red")
	}
}
GO
run() { (cd "$tmp" && env -u GOFLAGS GOWORK=off GOTOOLCHAIN="$toolchain" go test "$@" ./...) > "$tmp/out" 2>&1; }
run "$@" || fail "the green plant is red"
for want in '--- PASS: TestPlantPasses' '--- SKIP: TestPlantSkipped' 'planted reason'; do
  grep -qF -- "$want" "$tmp/out" || fail "the log does not hold \"$want\""
done
if run "$@" -short; then fail "a red test does not fail the run"; fi
for want in '--- FAIL: TestPlantRed' 'planted red'; do
  grep -qF -- "$want" "$tmp/out" || fail "the log does not hold \"$want\""
done
echo "go-test-names-plants: ok"
