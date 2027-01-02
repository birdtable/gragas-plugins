# shellcheck shell=bash
# Sourced by the trial's scripts: they install npm packages and may approve a plugin, so none runs off a hosted runner.
if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
	echo "trial: refused: this runs on a GitHub-hosted runner alone" >&2
	exit 2
fi

root=${GITHUB_WORKSPACE:?}
work=$(mktemp -d "${RUNNER_TEMP:?}/prettier.XXXXXX")

fail() {
	echo "::error::$*"
	exit 1
}

# fault <words>: a part is not as wanted. The parts after it still run, and finish prints every fault and ends red.
faults=()
fault() {
	echo "::error::$*"
	faults+=("$*")
}
finish() {
	if ((${#faults[@]})); then
		printf 'TRIAL fault: %s\n' "${faults[@]}"
		exit 1
	fi
	echo "TRIAL no fault"
}

# build_gragas: the pinned gragas as $work/gragas.
build_gragas() {
	git init -q "$work/src"
	git -C "$work/src" fetch -q --depth 1 https://github.com/birdtable/gragas "$GRAGAS_PIN"
	git -C "$work/src" checkout -q --detach FETCH_HEAD
	env GOTOOLCHAIN="$GO_PIN" GOFLAGS=-mod=readonly GOWORK=off GOPRIVATE=github.com/birdtable CGO_ENABLED=1 \
		go -C "$work/src" build -trimpath -buildvcs=true \
		-ldflags "-X main.version=v0.12.0 -X main.commit=$GRAGAS_PIN" -o "$work/gragas" ./cmd/gragas
}

# install_prettier <folder>: the pinned Prettier, with no install script and no package under 7 days old.
install_prettier() {
	local before
	before=$(date -u -d '7 days ago' +%Y-%m-%dT%H:%M:%SZ) &&
		mkdir -p "$1" &&
		printf '{"name": "tools", "private": true}\n' >"$1/package.json" &&
		npm install --prefix "$1" --save-exact --ignore-scripts --before="$before" --no-audit --no-fund \
			--registry=https://registry.npmjs.org/ "prettier@$PRETTIER_VERSION"
}
