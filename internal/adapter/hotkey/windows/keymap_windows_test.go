//go:build windows

package windows

import (
	"testing"

	"github.com/Lime65/kuku-start/internal/core"
)

func TestKeymapCoversAllCoreKeys(t *testing.T) {
	seen := make(map[uint16]core.Key, len(keyCodes))
	for _, k := range core.AllKeys() {
		code, ok := virtualKey(k)
		if !ok {
			t.Errorf("no virtual key for %q", k)
			continue
		}
		if prev, dup := seen[code]; dup {
			t.Errorf("VK 0x%02X shared by %q and %q", code, prev, k)
		}
		seen[code] = k
	}
}

func TestWinModifiers(t *testing.T) {
	got := winModifiers(core.ModCmd | core.ModCtrl | core.ModOpt | core.ModShift)
	want := uint32(modWin | modControl | modAlt | modShift)
	if got != want {
		t.Fatalf("modifiers = 0x%X, want 0x%X", got, want)
	}
}
