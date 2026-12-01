package app

import (
	"context"
	"fmt"
	"os"

	"github.com/Lime65/kuku-start/internal/core"
	"github.com/Lime65/kuku-start/internal/port"
)

// CheckStatus is the severity of one diagnostic result.
type CheckStatus string

// Check statuses.
const (
	CheckOK   CheckStatus = "ok"
	CheckWarn CheckStatus = "warn"
	CheckFail CheckStatus = "fail"
	CheckSkip CheckStatus = "skip"
)

// Check is one line of `kuku doctor` output.
type Check struct {
	Name   string
	Status CheckStatus
	Detail string
}

// DoctorDeps are the environment probes the doctor needs. Everything is
// injected so diagnostics stay testable and the app package remains free of
// launchd/CLI imports.
type DoctorDeps struct {
	Store         port.Store
	Catalog       port.Catalog // optional
	Registrar     port.HotkeyRegistrar
	DaemonRunning bool
	Autostart     func(context.Context) (bool, string) // optional
	LookupEnv     func(string) string
}

// Diagnose runs every check. It never returns an error: problems are data.
func Diagnose(ctx context.Context, deps DoctorDeps) []Check {
	lookupEnv := deps.LookupEnv
	if lookupEnv == nil {
		lookupEnv = os.Getenv
	}

	checks := make([]Check, 0, 6)
	cfg, cfgErr := deps.Store.Load(ctx)
	if cfgErr != nil {
		checks = append(checks, Check{"config", CheckFail, fmt.Sprintf("%s: %v", deps.Store.Path(), cfgErr)})
	} else {
		checks = append(checks, Check{"config", CheckOK, fmt.Sprintf("%d binding(s) in %s", len(cfg.Bindings), deps.Store.Path())})
	}

	if cfgErr == nil && deps.Catalog != nil {
		checks = append(checks, checkTargets(ctx, cfg, deps.Catalog))
	}

	if deps.DaemonRunning {
		checks = append(checks, Check{"daemon", CheckOK, "running"})
	} else {
		checks = append(checks, Check{"daemon", CheckWarn, "not running (hotkeys are inactive)"})
	}

	if deps.Autostart != nil {
		loaded, detail := deps.Autostart(ctx)
		switch {
		case loaded && deps.DaemonRunning:
			checks = append(checks, Check{"autostart", CheckOK, "loaded, " + detail})
		case loaded:
			checks = append(checks, Check{"autostart", CheckWarn, "loaded but daemon is not running (" + detail + ")"})
		default:
			checks = append(checks, Check{"autostart", CheckWarn, "not installed; run `kuku install`"})
		}
	}

	if v := lookupEnv("SSH_CONNECTION"); v != "" {
		checks = append(checks, Check{"session", CheckWarn, "SSH session: macOS only delivers hotkeys to a logged-in graphical session"})
	} else {
		checks = append(checks, Check{"session", CheckOK, "graphical session"})
	}

	if cfgErr == nil && deps.Registrar != nil {
		if deps.DaemonRunning {
			checks = append(checks, Check{"hotkeys", CheckSkip, "daemon holds the hotkeys; probe skipped"})
		} else {
			checks = append(checks, probeHotkeys(cfg, deps.Registrar))
		}
	}

	return checks
}

func checkTargets(ctx context.Context, cfg core.Config, catalog port.Catalog) Check {
	var missing []string
	for _, b := range cfg.Bindings {
		switch b.Target.Kind {
		case core.TargetAppPath:
			if _, err := os.Stat(b.Target.Value); err != nil {
				missing = append(missing, fmt.Sprintf("%s -> %s (missing path)", b.Chord, b.Target.Value))
			}
		case core.TargetAppBundle:
			found, err := catalog.Find(ctx, b.Target.Value)
			exact := false
			for _, a := range found {
				if a.BundleID == b.Target.Value {
					exact = true
					break
				}
			}
			if err != nil || !exact {
				missing = append(missing, fmt.Sprintf("%s -> %s (bundle not found)", b.Chord, b.Target.Value))
			}
		}
	}
	if len(missing) > 0 {
		detail := "unresolved: " + joinLimited(missing, 3)
		return Check{"targets", CheckWarn, detail}
	}
	return Check{"targets", CheckOK, fmt.Sprintf("%d target(s) resolvable", len(cfg.Bindings))}
}

func probeHotkeys(cfg core.Config, reg port.HotkeyRegistrar) Check {
	var failed []string
	for _, b := range cfg.Bindings {
		r, err := reg.Register(b.Chord, func() {})
		if err != nil {
			failed = append(failed, fmt.Sprintf("%s: %v", b.Chord, err))
			continue
		}
		_ = r.Close()
	}
	if len(failed) > 0 {
		return Check{"hotkeys", CheckFail, joinLimited(failed, 3)}
	}
	return Check{"hotkeys", CheckOK, fmt.Sprintf("%d chord(s) accepted by the system", len(cfg.Bindings))}
}

func joinLimited(items []string, limit int) string {
	out := ""
	for i, s := range items {
		if i == limit {
			out += fmt.Sprintf(" (+%d more)", len(items)-limit)
			break
		}
		if i > 0 {
			out += "; "
		}
		out += s
	}
	return out
}
