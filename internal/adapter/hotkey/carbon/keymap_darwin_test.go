//go:build darwin

package carbon

import (
	"log/slog"
	"os"
	"runtime"
	"testing"

	"github.com/Lime65/kuku-start/internal/core"
)

func TestKeymapCoversAllCoreKeys(t *testing.T) {
	seen := make(map[uint16]core.Key, len(keyCodes))
	for _, k := range core.AllKeys() {
		code, ok := virtualKeyCode(k)
		if !ok {
			t.Errorf("no virtual key code for %q", k)
			continue
		}
		if prev, dup := seen[code]; dup {
			t.Errorf("key code 0x%02X shared by %q and %q", code, prev, k)
		}
		seen[code] = k
	}
}

func TestCarbonModifiers(t *testing.T) {
	all := carbonModifiers(core.ModCmd | core.ModCtrl | core.ModOpt | core.ModShift)
	want := cmdKeyMask | controlKeyMask | optionKeyMask | shiftKeyMask
	if all != want {
		t.Fatalf("modifiers = 0x%X, want 0x%X", all, want)
	}
	if got := carbonModifiers(0); got != 0 {
		t.Fatalf("zero modifiers = 0x%X", got)
	}
}

// TestRegisterUnregister exercises the real Carbon path: symbol loading, event
// handler installation, struct packing and unregistration. It cannot simulate
// a physical key press, but it proves the API calls and ABI work.
func TestRegisterUnregister(t *testing.T) {
	if testing.Short() || os.Getenv("CI") != "" {
		t.Skip("touches the real window server; skipped in short/CI runs")
	}
	runtime.LockOSThread()

	r, err := New(slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	chord, err := core.ParseChord("ctrl+opt+shift+f19")
	if err != nil {
		t.Fatal(err)
	}
	reg, err := r.Register(chord, func() {})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if err := reg.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	// Closing twice must be harmless.
	if err := reg.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("registrar Close: %v", err)
	}
	if _, err := r.Register(chord, func() {}); err != ErrClosed {
		t.Fatalf("Register after Close = %v, want ErrClosed", err)
	}
}
