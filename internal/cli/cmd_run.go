package cli

import (
	"errors"
	"os"
	"os/signal"

	"github.com/spf13/cobra"

	"github.com/Lime65/kuku-start/internal/adapter/control"
	"github.com/Lime65/kuku-start/internal/app"
	"github.com/Lime65/kuku-start/internal/platform"
	"github.com/Lime65/kuku-start/internal/version"
)

func newRunCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "run",
		Short: "Run the hotkey daemon in the foreground (launchd runs this)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runDaemon(cmd)
		},
	}
}

func runDaemon(cmd *cobra.Command) error {
	ctx, stop := signal.NotifyContext(cmd.Context(), shutdownSignals()...)
	defer stop()

	logger := newLogger()
	store, cfgPath, err := newStore()
	if err != nil {
		return failf(exitError, "%v", err)
	}
	if _, err := store.Load(ctx); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return failf(exitUsage, "no config at %s; run `kuku init` first", cfgPath)
		}
		return failf(exitUsage, "%v", err)
	}

	lockPath, err := platform.LockPath()
	if err != nil {
		return failf(exitError, "%v", err)
	}
	lock, err := platform.AcquireLock(lockPath)
	if err != nil {
		if errors.Is(err, platform.ErrLocked) {
			if pid := platform.ReadPID(lockPath); pid > 0 {
				return failf(exitAlreadyRunning, "%v (pid %d)", err, pid)
			}
			return failf(exitAlreadyRunning, "%v", err)
		}
		return failf(exitError, "%v", err)
	}

	logger.Info("starting", "config", cfgPath, "pid", os.Getpid())

	registrar, err := newRegistrar(logger)
	if err != nil {
		_ = lock.Release()
		return failf(exitError, "%v", err)
	}

	daemon := app.New(app.Deps{
		Store:     store,
		Watcher:   store,
		Registrar: registrar,
		Launcher:  newLauncher(),
		Notifier:  newNotifier(),
		Logger:    logger,
		Version:   version.Version,
	})
	if err := daemon.Start(ctx); err != nil {
		_ = registrar.Close()
		_ = lock.Release()
		return failf(exitError, "%v", err)
	}

	// The control socket is a convenience, not a dependency: if it cannot be
	// created the hotkeys keep working and `kuku status` explains the failure.
	var controlServer *control.Server
	if control.Available() {
		if sockPath, sockErr := platform.SocketPath(); sockErr == nil {
			controlServer = control.NewServer(sockPath, daemon, logger)
			go func() {
				if err := controlServer.Serve(ctx); err != nil && ctx.Err() == nil {
					logger.Warn("control socket stopped", "err", err)
				}
			}()
		}
	}

	// SIGHUP is the manual reload path for scripts and for reload_on_change=false.
	hup := make(chan os.Signal, 1)
	notifyReload(hup)
	defer stopReload(hup)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-hup:
				if err := daemon.Reload(ctx); err != nil {
					logger.Error("reload failed", "err", err)
				} else {
					logger.Info("reloaded on SIGHUP")
				}
			}
		}
	}()

	// RunApplicationEventLoop never returns on its own, so cleanup happens here
	// and then the process exits. os.Exit is intentional: it is the only way to
	// leave a blocking Carbon loop without relying on thread-unsafe APIs.
	go func() {
		<-ctx.Done()
		logger.Info("shutting down")
		stopHotkeyLoop()
		if controlServer != nil {
			_ = controlServer.Close()
		}
		_ = daemon.Close()
		_ = registrar.Close()
		_ = lock.Release()
		os.Exit(exitOK)
	}()

	if err := runHotkeyLoop(); err != nil {
		_ = daemon.Close()
		_ = registrar.Close()
		_ = lock.Release()
		return failf(exitError, "%v", err)
	}
	// The Carbon loop only returns if it is stopped externally; clean up anyway.
	_ = daemon.Close()
	_ = registrar.Close()
	_ = lock.Release()
	return nil
}
