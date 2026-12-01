//go:build darwin

package cli

import (
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	autostartdarwin "github.com/Lime65/kuku-start/internal/adapter/autostart/darwin"
	"github.com/Lime65/kuku-start/internal/adapter/feedback"
	"github.com/Lime65/kuku-start/internal/adapter/hotkey/carbon"
	"github.com/Lime65/kuku-start/internal/adapter/launch/open"
	"github.com/Lime65/kuku-start/internal/platform"
	"github.com/Lime65/kuku-start/internal/port"
)

func newLauncher() port.Launcher { return open.New() }

func newNotifier() port.Notifier { return feedback.New() }

func newRegistrar(log *slog.Logger) (port.HotkeyRegistrar, error) { return carbon.New(log) }

func runHotkeyLoop() error { return carbon.RunMainLoop() }

func stopHotkeyLoop() {}

func newAutostart() (port.Autostart, error) {
	plist, err := platform.PlistPath()
	if err != nil {
		return nil, err
	}
	return autostartdarwin.New(plist), nil
}

func shutdownSignals() []os.Signal { return []os.Signal{os.Interrupt, syscall.SIGTERM} }

func notifyReload(ch chan<- os.Signal) { signal.Notify(ch, syscall.SIGHUP) }

func stopReload(ch chan<- os.Signal) { signal.Stop(ch) }
