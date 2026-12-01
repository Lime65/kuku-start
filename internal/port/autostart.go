package port

import "context"

// AutostartSpec is what a platform autostart implementation needs.
type AutostartSpec struct {
	Label      string
	Binary     string
	ConfigPath string
	LogPath    string
}

// Autostart registers the daemon to start at login. macOS uses a LaunchAgent,
// Windows uses the per-user Run key.
type Autostart interface {
	Install(ctx context.Context, spec AutostartSpec) error
	// Start launches the daemon now. macOS already starts it during Install;
	// Windows needs it because writing a Run key only affects future logins.
	Start(ctx context.Context, spec AutostartSpec) error
	Uninstall(ctx context.Context, spec AutostartSpec) error
	Status(ctx context.Context, spec AutostartSpec) (bool, string)
	// Describe returns the generated definition (plist, registry command) for
	// `kuku install --dry-run`.
	Describe(spec AutostartSpec) (string, error)
}
