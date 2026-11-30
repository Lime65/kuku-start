// Package toml implements the configuration store and file watcher on top of
// TOML. It owns serialisation only: all business rules live in core.
package toml

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Lime65/kuku-start/internal/core"
	"github.com/pelletier/go-toml/v2"
)

// fileConfig is the on-disk shape. It is intentionally separate from
// core.Config so that file compatibility never forces domain churn.
type fileConfig struct {
	Version  int           `toml:"version"`
	Options  fileOptions   `toml:"options"`
	Bindings []fileBinding `toml:"bindings"`
}

type fileOptions struct {
	Feedback       string `toml:"feedback,omitempty"`
	ReloadOnChange *bool  `toml:"reload_on_change,omitempty"`
	LaunchTimeout  string `toml:"launch_timeout,omitempty"`
}

type fileBinding struct {
	Hotkey string   `toml:"hotkey"`
	App    string   `toml:"app,omitempty"`
	Path   string   `toml:"path,omitempty"`
	URL    string   `toml:"url,omitempty"`
	Args   []string `toml:"args,omitempty"`
}

const header = `# kuku-start configuration
# Edit by hand or with the kuku CLI.
# While "kuku run" is active, saved changes are picked up automatically.
# Docs: https://github.com/Lime65/kuku-start
`

// Decode parses and validates a TOML document into the domain model.
func Decode(data []byte) (core.Config, error) {
	var fc fileConfig
	dec := toml.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&fc); err != nil {
		return core.Config{}, fmt.Errorf("%w: %v", core.ErrValidation, err)
	}

	cfg := core.Config{
		Version: core.CurrentVersion,
		Options: core.DefaultOptions(),
	}
	if fc.Version != 0 {
		cfg.Version = fc.Version
	}
	if fc.Options.Feedback != "" {
		cfg.Options.Feedback = core.Feedback(fc.Options.Feedback)
	}
	if fc.Options.ReloadOnChange != nil {
		cfg.Options.ReloadOnChange = *fc.Options.ReloadOnChange
	}
	if fc.Options.LaunchTimeout != "" {
		d, err := time.ParseDuration(fc.Options.LaunchTimeout)
		if err != nil {
			return core.Config{}, fmt.Errorf("%w: options.launch_timeout: %v", core.ErrValidation, err)
		}
		cfg.Options.LaunchTimeout = d
	}

	var problems []string
	for i, fb := range fc.Bindings {
		chord, err := core.ParseChord(fb.Hotkey)
		if err != nil {
			problems = append(problems, fmt.Sprintf("bindings[%d].hotkey: %v", i, err))
			continue
		}
		target, err := core.NewTarget(fb.App, fb.Path, fb.URL, fb.Args)
		if err != nil {
			problems = append(problems, fmt.Sprintf("bindings[%d]: %v", i, err))
			continue
		}
		cfg.Bindings = append(cfg.Bindings, core.Binding{Chord: chord, Target: target})
	}
	if len(problems) > 0 {
		return core.Config{}, fmt.Errorf("%w:\n  - %s", core.ErrValidation, strings.Join(problems, "\n  - "))
	}
	if err := cfg.Validate(); err != nil {
		return core.Config{}, err
	}
	return cfg, nil
}

// Encode renders the domain model as a stable TOML document.
func Encode(cfg core.Config) ([]byte, error) {
	fc := fileConfig{
		Version: cfg.Version,
		Options: fileOptions{
			Feedback:      string(cfg.Options.Feedback),
			LaunchTimeout: cfg.Options.LaunchTimeout.String(),
		},
	}
	reload := cfg.Options.ReloadOnChange
	fc.Options.ReloadOnChange = &reload
	for _, b := range cfg.Bindings {
		fb := fileBinding{Hotkey: b.Chord.String(), Args: b.Target.Args}
		switch b.Target.Kind {
		case core.TargetAppBundle:
			fb.App = b.Target.Value
		case core.TargetAppPath:
			fb.Path = b.Target.Value
		case core.TargetURL:
			fb.URL = b.Target.Value
		}
		fc.Bindings = append(fc.Bindings, fb)
	}

	var buf bytes.Buffer
	buf.WriteString(header)
	buf.WriteString("\n")
	enc := toml.NewEncoder(&buf)
	if err := enc.Encode(fc); err != nil {
		return nil, fmt.Errorf("encode config: %w", err)
	}
	return buf.Bytes(), nil
}

// Store reads and writes the configuration file atomically.
type Store struct {
	path string
}

// NewStore returns a store for path.
func NewStore(path string) *Store { return &Store{path: path} }

// Path returns the configuration file location.
func (s *Store) Path() string { return s.path }

// Load reads, decodes and validates the file.
func (s *Store) Load(ctx context.Context) (core.Config, error) {
	if err := ctx.Err(); err != nil {
		return core.Config{}, err
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		return core.Config{}, fmt.Errorf("read config %s: %w", s.path, err)
	}
	cfg, err := Decode(data)
	if err != nil {
		return core.Config{}, fmt.Errorf("%s: %w", s.path, err)
	}
	return cfg, nil
}

// Save writes the file through a temporary file and an atomic rename, so a
// crash or a watcher event never observes a half-written config.
func (s *Store) Save(ctx context.Context, cfg core.Config) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	data, err := Encode(cfg)
	if err != nil {
		return err
	}
	return writeFileAtomic(s.path, data, 0o600)
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".config-*.toml")
	if err != nil {
		return fmt.Errorf("create temp config: %w", err)
	}
	tmpName := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}()
	if err := tmp.Chmod(perm); err != nil {
		return fmt.Errorf("chmod temp config: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("write temp config: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("sync temp config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp config: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace config: %w", err)
	}
	return nil
}
