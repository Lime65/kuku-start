package cli

import (
	"encoding/json"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/Lime65/kuku-start/internal/core"
	"github.com/Lime65/kuku-start/internal/platform"
)

func newValidateCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "validate",
		Short: "Validate the configuration file",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			store, path, err := newStore()
			if err != nil {
				return failf(exitError, "%v", err)
			}
			cfg, loadErr := store.Load(cmd.Context())

			if asJSON {
				result := struct {
					OK       bool   `json:"ok"`
					Path     string `json:"path"`
					Bindings int    `json:"bindings"`
					Error    string `json:"error,omitempty"`
				}{OK: loadErr == nil, Path: path}
				if loadErr != nil {
					result.Error = loadErr.Error()
				} else {
					result.Bindings = len(cfg.Bindings)
				}
				enc := json.NewEncoder(cmd.OutOrStdout())
				enc.SetIndent("", "  ")
				_ = enc.Encode(result)
			}

			if loadErr != nil {
				return failf(exitUsage, "%v", loadErr)
			}
			if !asJSON {
				fmt.Fprintf(cmd.OutOrStdout(), "OK: %d binding(s) in %s\n", len(cfg.Bindings), path)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print machine-readable output")
	return cmd
}

func newListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List configured hotkeys",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			store, path, err := newStore()
			if err != nil {
				return failf(exitError, "%v", err)
			}
			cfg, err := store.Load(cmd.Context())
			if err != nil {
				return failf(exitUsage, "%v", err)
			}

			bindings := slices.Clone(cfg.Bindings)
			slices.SortFunc(bindings, func(a, b core.Binding) int {
				return strings.Compare(a.Chord.String(), b.Chord.String())
			})

			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(tw, "HOTKEY\tTARGET\tARGS")
			for _, b := range bindings {
				args := strings.Join(b.Target.Args, " ")
				fmt.Fprintf(tw, "%s\t%s\t%s\n", b.Chord, b.Target.String(), args)
			}
			if err := tw.Flush(); err != nil {
				return failf(exitError, "%v", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "\n%d binding(s), config: %s\n", len(bindings), path)
			return nil
		},
	}
}

func newAddCmd() *cobra.Command {
	var (
		app  string
		path string
		url  string
		args []string
	)
	cmd := &cobra.Command{
		Use:   "add <hotkey> --app <bundle-id> | --path <app> | --url <url>",
		Short: "Add a binding",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, argv []string) error {
			chord, err := core.ParseChord(argv[0])
			if err != nil {
				return failf(exitUsage, "%v", err)
			}
			target, err := core.NewTarget(app, path, url, args)
			if err != nil {
				return failf(exitUsage, "%v", err)
			}
			if target.Kind == core.TargetAppBundle && runtime.GOOS == "windows" {
				return failf(exitUsage, "Windows does not have bundle identifiers; use --path with an .exe or .lnk")
			}

			store, cfgPath, err := newStore()
			if err != nil {
				return failf(exitError, "%v", err)
			}
			cfg, err := store.Load(cmd.Context())
			if err != nil {
				return failf(exitUsage, "%v", err)
			}
			if existing, ok := cfg.BindingByChord(chord); ok {
				return failf(exitConflict, "%s is already bound to %s", chord, existing.Target.String())
			}
			cfg.Bindings = append(cfg.Bindings, core.Binding{Chord: chord, Target: target})
			if err := store.Save(cmd.Context(), cfg); err != nil {
				return failf(exitError, "%v", err)
			}

			fmt.Fprintf(cmd.OutOrStdout(), "added %s -> %s\n", chord, target.String())
			lockPath, _ := platform.LockPath()
			switch {
			case lockPath != "" && platform.LockHeld(lockPath) && cfg.Options.ReloadOnChange:
				fmt.Fprintf(cmd.OutOrStdout(), "running daemon will pick this up automatically (%s)\n", cfgPath)
			case cfg.Options.ReloadOnChange:
				fmt.Fprintf(cmd.OutOrStdout(), "saved to %s; start the daemon with `kuku run`\n", cfgPath)
			default:
				fmt.Fprintln(cmd.OutOrStdout(), "reload_on_change is disabled; restart the daemon or send SIGHUP")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&app, "app", "", "bundle identifier, e.g. com.apple.Safari")
	cmd.Flags().StringVar(&path, "path", "", "absolute path to a .app bundle")
	cmd.Flags().StringVar(&url, "url", "", "http(s) URL to open")
	cmd.Flags().StringArrayVar(&args, "arg", nil, "argument passed to the application (repeatable)")
	return cmd
}

func newRemoveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "remove <hotkey>",
		Short: "Remove a binding",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, argv []string) error {
			chord, err := core.ParseChord(argv[0])
			if err != nil {
				return failf(exitUsage, "%v", err)
			}
			store, _, err := newStore()
			if err != nil {
				return failf(exitError, "%v", err)
			}
			cfg, err := store.Load(cmd.Context())
			if err != nil {
				return failf(exitUsage, "%v", err)
			}

			index := -1
			for i, b := range cfg.Bindings {
				if b.Chord == chord {
					index = i
					break
				}
			}
			if index < 0 {
				return failf(exitUsage, "%s is not bound", chord)
			}
			cfg.Bindings = append(cfg.Bindings[:index], cfg.Bindings[index+1:]...)
			if err := store.Save(cmd.Context(), cfg); err != nil {
				return failf(exitError, "%v", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "removed %s\n", chord)
			return nil
		},
	}
}
