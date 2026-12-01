package core

import (
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
)

// TargetKind distinguishes how a binding launches something.
type TargetKind uint8

// Target kinds.
const (
	TargetAppBundle TargetKind = iota + 1 // LaunchServices bundle identifier
	TargetAppPath                         // absolute path to a .app
	TargetURL                             // http(s) URL
)

// launchablePathSuffixes are the application bundle / executable extensions we
// accept for path targets. .app covers macOS, the rest Windows.
var launchablePathSuffixes = []string{".app", ".exe", ".lnk", ".bat", ".cmd", ".com"}

func launchablePath(path string) bool {
	lower := strings.ToLower(path)
	for _, suffix := range launchablePathSuffixes {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}
	return false
}

// bundleIDPattern mirrors the character set Apple accepts for bundle
// identifiers closely enough to catch typos, without rejecting valid odd ones.
var bundleIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*(\.[A-Za-z0-9_-]+)+$`)

// Target is the thing a hotkey launches.
type Target struct {
	Kind  TargetKind
	Value string
	Args  []string
}

// NewTarget validates and builds a target. Exactly one of bundle/path/url must
// be non-empty; kind is derived from which one is set.
func NewTarget(bundle, path, rawURL string, args []string) (Target, error) {
	set := 0
	for _, v := range []string{bundle, path, rawURL} {
		if v != "" {
			set++
		}
	}
	if set != 1 {
		return Target{}, fmt.Errorf("exactly one of app, path or url is required")
	}
	if len(args) > 0 && rawURL != "" {
		return Target{}, fmt.Errorf("args cannot be combined with url targets")
	}

	switch {
	case bundle != "":
		if !bundleIDPattern.MatchString(bundle) {
			return Target{}, fmt.Errorf("%q is not a valid bundle identifier (expected e.g. com.apple.Safari)", bundle)
		}
		return Target{Kind: TargetAppBundle, Value: bundle, Args: args}, nil
	case path != "":
		if !filepath.IsAbs(path) {
			return Target{}, fmt.Errorf("path %q must be absolute", path)
		}
		if !launchablePath(path) {
			return Target{}, fmt.Errorf("path %q must point to an application (.app) or executable (.exe/.lnk/.bat/.cmd/.com)", path)
		}
		return Target{Kind: TargetAppPath, Value: filepath.Clean(path), Args: args}, nil
	default:
		u, err := url.Parse(rawURL)
		if err != nil {
			return Target{}, fmt.Errorf("invalid url %q: %w", rawURL, err)
		}
		if u.Scheme != "http" && u.Scheme != "https" {
			return Target{}, fmt.Errorf("url %q must use http or https", rawURL)
		}
		if u.Host == "" {
			return Target{}, fmt.Errorf("url %q has no host", rawURL)
		}
		return Target{Kind: TargetURL, Value: rawURL}, nil
	}
}

// String renders the target for logs and `kuku list`.
func (t Target) String() string {
	switch t.Kind {
	case TargetAppBundle:
		return "app:" + t.Value
	case TargetAppPath:
		return "path:" + t.Value
	case TargetURL:
		return "url:" + t.Value
	default:
		return "?"
	}
}

// Label is a short human description used by the CLI.
func (t Target) Label() string {
	switch t.Kind {
	case TargetAppBundle:
		return t.Value
	case TargetAppPath:
		return filepath.Base(t.Value)
	default:
		return t.Value
	}
}

// NewTargetFromValue infers the target kind from a single human-typed value:
// an http(s) scheme is a URL, an absolute path is an app bundle, anything else
// is a bundle identifier. It exists for the TUI, where a kind selector would
// be one more field to fill in, and for `kuku add --to`.
func NewTargetFromValue(value string, args []string) (Target, error) {
	v := strings.TrimSpace(value)
	switch {
	case v == "":
		return Target{}, fmt.Errorf("empty target")
	case strings.HasPrefix(v, "http://"), strings.HasPrefix(v, "https://"):
		return NewTarget("", "", v, nil)
	case filepath.IsAbs(v):
		return NewTarget("", v, "", args)
	default:
		return NewTarget(v, "", "", args)
	}
}
