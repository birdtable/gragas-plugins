package installs

// The test under _configs imports confine, and go mod tidy does not read a folder whose name starts with _. This
// import keeps what it needs in go.mod, which gate/oscode.sh loads that folder with, the workspace off.
import _ "github.com/birdtable/go-files/confine"
