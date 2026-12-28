//go:build live

package installs

import (
	"net/http"
	"os"
	"testing"
	"time"
)

// registryBase is where the live read goes; the offline tests in peerwaiver_end_test.go serve their own.
const registryBase = "https://registry.npmjs.org"

// TestTheEslintPeerWaiverHasNotEnded is the end condition of the eslint peerWaived entries. It reads the npm
// registry, so it lives under the live build tag, which the CI live job runs and the push suite does not compile:
// it never shows as a skip. It is red when the newest eslint-plugin-react admits the eslint we install.
func TestTheEslintPeerWaiverHasNotEnded(t *testing.T) {
	installed, err := installedEslint(os.DirFS(root))
	if err != nil {
		t.Fatal(err)
	}
	version, rng, ended, err := latestEslintPeer(&http.Client{Timeout: 30 * time.Second}, registryBase, installed)
	if err != nil {
		t.Fatal(err)
	}
	if ended {
		t.Errorf("eslint-plugin-react %s admits the eslint we install, %s, in its peer range (%q): drop the eslint entries of peerWaived for the next eslint bundle", version, installed, rng)
	}
}
