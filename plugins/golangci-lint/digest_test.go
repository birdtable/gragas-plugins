package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestManifestDigest holds manifest.json's wasm to the plugin.wasm beside it. The module is rebuilt, from this folder (the module root), with
//
//	GOTOOLCHAIN=go1.27.5 GOOS=wasip1 GOARCH=wasm go build -trimpath -buildvcs=false -ldflags="-buildid= -s -w" -o 4.0.0/plugin.wasm .
//
// (gate/build-wasm.sh's line) and the digest of the new file is written to manifest.json. -buildvcs=false is needed: without
// it the build stamps the commit and its dirty flag into the module, so the digest changes with the tree it was built in;
// -s -w leave out the symbol table and the DWARF data. The folder is the
// bundle's (manifest_test.go); a released folder keeps the .wasm and the digest it was released with.
func TestManifestDigest(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(bundle, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Wasm string `json:"wasm"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	wasm, err := os.ReadFile(filepath.Join(bundle, "plugin.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(wasm)
	if want := "sha256:" + hex.EncodeToString(sum[:]); m.Wasm != want {
		t.Errorf("manifest.json names wasm %s, plugin.wasm is %s", m.Wasm, want)
	}
}
