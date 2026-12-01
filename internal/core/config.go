package core

import (
	"fmt"
	"strings"
	"time"
)

// CurrentVersion is the config schema version this binary understands.
const CurrentVersion = 1

// Feedback selects the optional launch sound.
type Feedback string

// Feedback values.
const (
	FeedbackNone  Feedback = "none"
	FeedbackSound Feedback = "sound"
)

// Options are the global settings from the [options] table.
type Options struct {
	Feedback       Feedback
	ReloadOnChange bool
	LaunchTimeout  time.Duration
}

// DefaultOptions returns the settings used when the [options] table is absent.
func DefaultOptions() Options {
	return Options{
		Feedback:       FeedbackNone,
		ReloadOnChange: true,
		LaunchTimeout:  5 * time.Second,
	}
}

// Binding pairs a hotkey with a launch target.
type Binding struct {
	Chord  Chord
	Target Target
}

// Config is the fully parsed and validated configuration: every chord and
// target is already typed, so consumers never re-parse strings.
type Config struct {
	Version  int
	Options  Options
	Bindings []Binding
}

// Validate checks invariants that do not depend on the environment (the doctor
// command checks existence, conflicts and launchd state). All problems are
// reported together so the user can fix the file in one pass.
func (c Config) Validate() error {
	var problems []string

	if c.Version < 1 {
		problems = append(problems, "version must be >= 1")
	} else if c.Version > CurrentVersion {
		problems = append(problems, fmt.Sprintf("version %d is newer than supported version %d", c.Version, CurrentVersion))
	}
	switch c.Options.Feedback {
	case FeedbackNone, FeedbackSound:
	default:
		problems = append(problems, fmt.Sprintf("options.feedback: unknown value %q (want none or sound)", c.Options.Feedback))
	}
	if c.Options.LaunchTimeout < 100*time.Millisecond || c.Options.LaunchTimeout > 30*time.Second {
		problems = append(problems, fmt.Sprintf("options.launch_timeout: %s is outside 100ms..30s", c.Options.LaunchTimeout))
	}

	seen := make(map[string]int, len(c.Bindings))
	for i, b := range c.Bindings {
		where := fmt.Sprintf("bindings[%d]", i)
		if b.Chord.IsZero() {
			problems = append(problems, where+": missing hotkey")
			continue
		}
		canonical := b.Chord.String()
		if first, dup := seen[canonical]; dup {
			problems = append(problems, fmt.Sprintf("duplicate hotkey %q at bindings[%d] and bindings[%d]", canonical, first, i))
		} else {
			seen[canonical] = i
		}
		if b.Target.Kind == 0 {
			problems = append(problems, where+": missing target")
		} else if err := validateTarget(b.Target); err != nil {
			problems = append(problems, where+": "+err.Error())
		}
	}

	if len(problems) > 0 {
		return fmt.Errorf("%w:\n  - %s", ErrValidation, strings.Join(problems, "\n  - "))
	}
	return nil
}

func validateTarget(t Target) error {
	switch t.Kind {
	case TargetAppBundle:
		if !bundleIDPattern.MatchString(t.Value) {
			return fmt.Errorf("invalid bundle identifier %q", t.Value)
		}
	case TargetAppPath:
		if !launchablePath(t.Value) {
			return fmt.Errorf("path %q must point to an application or executable", t.Value)
		}
	case TargetURL:
		if len(t.Args) > 0 {
			return fmt.Errorf("args cannot be combined with url targets")
		}
	default:
		return fmt.Errorf("unknown target kind %d", t.Kind)
	}
	return nil
}

// BindingByChord finds a binding by canonical chord.
func (c Config) BindingByChord(ch Chord) (Binding, bool) {
	for _, b := range c.Bindings {
		if b.Chord == ch {
			return b, true
		}
	}
	return Binding{}, false
}
