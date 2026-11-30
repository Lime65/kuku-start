package cli

import (
	"github.com/Lime65/kuku-start/internal/adapter/feedback"
	"github.com/Lime65/kuku-start/internal/adapter/launch/open"
	"github.com/Lime65/kuku-start/internal/port"
)

// newLauncher and newNotifier keep adapter construction out of command bodies
// and make swapping implementations a one-line change.
func newLauncher() port.Launcher { return open.New() }

func newNotifier() port.Notifier { return feedback.New() }
