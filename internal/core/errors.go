// Package core holds the pure domain model of kuku-start: chords, bindings,
// targets and configuration validation. It deliberately has no knowledge of
// macOS, Carbon, TOML, or any I/O, so it is fully unit-testable everywhere.
package core

import "errors"

// ErrValidation marks configuration problems. The CLI maps it to exit code 2.
var ErrValidation = errors.New("invalid configuration")

// ErrUnsupportedPlatform is returned by adapters that cannot work off macOS.
var ErrUnsupportedPlatform = errors.New("unsupported platform")
