// Package version carries build metadata injected with -ldflags.
package version

import "fmt"

var (
	// Version is the release version, e.g. "0.1.0".
	Version = "dev"
	// Commit is the git commit the binary was built from.
	Commit = "unknown"
	// Date is the build timestamp.
	Date = "unknown"
)

// String renders the full build identity.
func String() string {
	return fmt.Sprintf("kuku %s (commit %s, built %s)", Version, Commit, Date)
}
