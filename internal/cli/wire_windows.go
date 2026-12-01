//go:build windows

package cli

import (
	"log/slog"
	"os"

	autostartwindows "github.com/Lime65/kuku-start/internal/adapter/autostart/windows"
	"github.com/Lime65/kuku-start/internal/adapter/feedback"
	winkey "github.com/Lime65/kuku-start/internal/adapter/hotkey/windows"
	winlaunch "github.com/Lime65/kuku-start/internal/adapter/launch/windows"
	"github.com/Lime65/kuku-start/internal/port"
)

func newLauncher() port.Launcher { return winlaunch.New() }

func newNotifier() port.Notifier { return feedback.New() }

func newRegistrar(log *slog.Logger) (port.HotkeyRegistrar, error) { return winkey.New(log) }

func runHotkeyLoop() error { return winkey.RunMainLoop() }

func stopHotkeyLoop() { winkey.StopMainLoop() }

func newAutostart() (port.Autostart, error) { return autostartwindows.New("kuku-start"), nil }

func shutdownSignals() []os.Signal { return []os.Signal{os.Interrupt} }

func notifyReload(chan<- os.Signal) {}

func stopReload(chan<- os.Signal) {}
