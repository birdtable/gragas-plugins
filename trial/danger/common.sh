# shellcheck shell=bash
# Sourced by the trial's scripts: each one approves a plugin or runs Danger, so none runs off a hosted runner.
if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
	echo "trial: refused: this runs on a GitHub-hosted runner alone" >&2
	exit 2
fi

root=${GITHUB_WORKSPACE:?}
work=$(mktemp -d "${RUNNER_TEMP:?}/danger.XXXXXX")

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

# install_danger <folder> [package]...: the pinned Danger and the packages named, with no install script and no
# package under 7 days old.
install_danger() {
	local before to=$1
	shift
	before=$(date -u -d '7 days ago' +%Y-%m-%dT%H:%M:%SZ) &&
		mkdir -p "$to" &&
		printf '{"name": "tools", "private": true}\n' >"$to/package.json" &&
		npm install --prefix "$to" --save-exact --ignore-scripts --legacy-peer-deps --before="$before" --no-audit --no-fund \
			--registry=https://registry.npmjs.org/ "danger@$DANGER_VERSION" "$@"
}

# own_node: node as a copy in a folder of this job alone, first on PATH.
own_node() {
	mkdir -p "$work/bin"
	install -m 755 "$(node -p process.execPath)" "$work/bin/node"
	export PATH="$work/bin:$PATH"
}
