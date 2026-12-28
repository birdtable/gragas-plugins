# Trial code, on a branch that is never merged: the end of gragas's measure-inner.sh, in place of everything after the
# set up of its TypeScript project. It times the eslint plugin's entries step there.
. .github/ci/pins.sh
pinned_node "$work"
cat "$work/speed/eslint.config.js"
plugin=$PLUGINS_DIR/plugins/eslint
export GOTOOLCHAIN=auto
(cd "$plugin" && PROFILE_PROJECT="$work/speed" PROFILE_REQUEST="$work/request.json" \
	go test -count=1 -v -run '^TestTrialProfile$' -cpuprofile "$work/cpu.out" -memprofile "$work/mem.out" -o "$work/plugin.test" .)
echo "=== CPU, by own time"
go tool pprof -top -nodecount=30 "$work/plugin.test" "$work/cpu.out"
echo "=== CPU, with what each calls"
go tool pprof -top -cum -nodecount=60 "$work/plugin.test" "$work/cpu.out"
echo "=== allocated bytes"
go tool pprof -top -cum -nodecount=30 -sample_index=alloc_space "$work/plugin.test" "$work/mem.out"
echo "=== the same request to the plugin built for wasip1, under wazero v1.12.0"
(cd "$plugin" && GOOS=wasip1 GOARCH=wasm go build -trimpath -o "$work/plugin.wasm" .)
GOBIN="$work/wz" go install github.com/tetratelabs/wazero/cmd/wazero@v1.12.0
for run in compiles cached cached cached; do
	began=$(date +%s%3N)
	"$work/wz/wazero" run -cachedir "$work/wzcache" -env TRACE=1 "$work/plugin.wasm" <"$work/request.json" >"$work/answer.json"
	echo "wasm entries, $run: $(($(date +%s%3N) - began)) ms, $(wc -c <"$work/answer.json") bytes answered"
done
head -c 300 "$work/answer.json"
echo
