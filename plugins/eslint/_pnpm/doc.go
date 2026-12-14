// Package pnpm holds the fixture project that runs the eslint plugin's preset under ESLint in a pnpm project with the
// isolated linker. Its test read the 2.0.x bundle, which contract 3 removed, so this folder holds no test until the
// eslint bundle on contract 3 brings it back (the plugins-pnpm member runs `go test ./_pnpm`, and passes with none).
package pnpm
