# Trial code, on a branch that is never merged: the end of gragas's measure-inner.sh, in place of everything after the
# set up of its TypeScript project. One entries request over ESLint's real prints, answered by the module of 5.1.2 and
# by the module built from this tree.
. .github/ci/pins.sh
pinned_node "$work"

git -C "$PLUGINS_DIR" show b9730b2f8ee4f976bc741dcc995936860bdfbb3f:plugins/eslint/5.1.2/plugin.wasm >"$work/before.wasm"
echo "ee029d0ad4c79696b93d8632e867766ad4c15140cd1cda6b8b94d34cd7e995fa  $work/before.wasm" | sha256sum -c -
export GOTOOLCHAIN=auto
(cd "$PLUGINS_DIR" && GO_PIN="$(sh gate/read-pins.sh GOTOOLCHAIN)" sh gate/build-wasm.sh plugins/eslint "$work/after.wasm")
sha256sum "$work/after.wasm"

(cd "$PLUGINS_DIR/plugins/eslint" && TRIAL_PROJECT="$work/speed" TRIAL_REQUEST="$work/request.json" \
	go test -count=1 -v -run '^TestTrialRequest$' .)

GOBIN="$work/wz" go install github.com/tetratelabs/wazero/cmd/wazero@v1.12.0
for side in before after; do
	"$work/wz/wazero" run "$work/$side.wasm" <"$work/request.json" >"$work/$side.json"
	echo "$side: $(wc -c <"$work/$side.json") bytes, $(jq '.ok.entries | length' "$work/$side.json") entries"
done
[ "$(jq '.ok.entries | length' "$work/before.json")" -gt 0 ]
cmp "$work/before.json" "$work/after.json"
echo "the two answers are the same, byte for byte"
