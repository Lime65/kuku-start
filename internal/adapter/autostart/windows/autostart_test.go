//go:build windows

package windows

import (
	"strings"
	"testing"

	"github.com/Lime65/kuku-start/internal/port"
)

func TestCommandQuoting(t *testing.T) {
	spec := port.AutostartSpec{
		Binary:     `C:\Users\a\AppData\Roaming\kuku-start\bin\kuku.exe`,
		ConfigPath: `C:\Users\a\AppData\Roaming\kuku-start\config.toml`,
	}
	got := New("kuku-start").command(spec)
	want := `"C:\Users\a\AppData\Roaming\kuku-start\bin\kuku.exe" run --config "C:\Users\a\AppData\Roaming\kuku-start\config.toml"`
	if got != want {
		t.Fatalf("command = %q\nwant %q", got, want)
	}
	if strings.Contains(got, `\\`) {
		t.Fatal("command contains doubled backslashes")
	}
}
