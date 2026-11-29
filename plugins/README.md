# plugins

The plugins of plugin contract 1. Each is a Go module (`plugins/<tool>`); a bundle is `plugins/<tool>/<version>/`:

    plugin.yaml          the manifest, with the digest of plugin.wasm
    plugin.wasm          the module, built for wasip1
    testdata/cases       a request and its response, one folder a case (replayed by the module's tests)
    testdata/fixtures    the planted and the clean files a run reads
    testdata/recordings  made by `gragas plugin record`

Rebuild the module, then write its digest into `plugin.yaml` (`TestManifestDigest` refuses a stale one):

    GOWORK=off CGO_ENABLED=0 GOOS=wasip1 GOARCH=wasm go -C plugins/<tool> build -trimpath -buildvcs=false -ldflags=-buildid= -o <version>/plugin.wasm .
    shasum -a 256 plugins/<tool>/<version>/plugin.wasm

The digests in the manifests come from go1.27.4, the pin of `gate/pins.conf`; a build under another Go gives another digest.
Build with the pin (`GOTOOLCHAIN=go1.27.4`).

The ESLint plugin wraps the SDK's plan: the config round runs `--print-config` on the plugin's own `probe.js` at the
sandboxed level, since an ESLint config is code.

The Conftest plugin is the one that does not use `declarative`: its config is `conftest.toml` and its entries are the
`deny`, `violation` and `warn` rules of the Rego files that config names, which an adapter's data cannot say. It is
written on the SDK's `plugin` package (`plugins/conftest`): the config round reads the policy folders, the run places
their files, and the findings come from `conftest test --output json`. Its keys are read in lower case, as
Conftest reads them. The run names `conftest.toml` with `--config-file` when the project has one, and with none it
refuses a `conftest.<ext>` at the root that Conftest would find for itself. Its recordings are made against Conftest 0.71.1
(`gragas plugin record`, with the policy file brought in as a config file, so a recording's policy sits at the root).
