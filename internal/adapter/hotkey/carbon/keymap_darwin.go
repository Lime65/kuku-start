//go:build darwin

package carbon

import "github.com/Lime65/kuku-start/internal/core"

// Carbon modifier masks (CarbonEvents.h: cmdKey, shiftKey, optionKey,
// controlKey). These are not the same bits as NSEvent flags.
const (
	cmdKeyMask     uint32 = 1 << 8
	shiftKeyMask   uint32 = 1 << 9
	optionKeyMask  uint32 = 1 << 11
	controlKeyMask uint32 = 1 << 12
)

func carbonModifiers(m core.Modifier) uint32 {
	var out uint32
	if m&core.ModCmd != 0 {
		out |= cmdKeyMask
	}
	if m&core.ModShift != 0 {
		out |= shiftKeyMask
	}
	if m&core.ModOpt != 0 {
		out |= optionKeyMask
	}
	if m&core.ModCtrl != 0 {
		out |= controlKeyMask
	}
	return out
}

// keyCodes maps logical keys to Carbon virtual key codes (kVK_*). macOS matches
// hotkeys on the physical key, so a non-US layout still triggers the same
// position; that is documented behaviour, not a bug.
var keyCodes = map[core.Key]uint16{
	"a": 0x00, "s": 0x01, "d": 0x02, "f": 0x03, "h": 0x04, "g": 0x05,
	"z": 0x06, "x": 0x07, "c": 0x08, "v": 0x09, "b": 0x0B, "q": 0x0C,
	"w": 0x0D, "e": 0x0E, "r": 0x0F, "y": 0x10, "t": 0x11,
	"1": 0x12, "2": 0x13, "3": 0x14, "4": 0x15, "6": 0x16, "5": 0x17,
	"9": 0x19, "7": 0x1A, "8": 0x1C, "0": 0x1D,
	"o": 0x1F, "u": 0x20, "i": 0x22, "p": 0x23, "l": 0x25, "j": 0x26,
	"k": 0x28, "n": 0x2D, "m": 0x2E,

	"return": 0x24, "tab": 0x30, "space": 0x31, "delete": 0x33,
	"esc": 0x35, "forwarddelete": 0x75,
	"left": 0x7B, "right": 0x7C, "down": 0x7D, "up": 0x7E,
	"home": 0x73, "end": 0x77, "pageup": 0x74, "pagedown": 0x79,

	"equal": 0x18, "minus": 0x1B, "rightbracket": 0x1E, "leftbracket": 0x21,
	"quote": 0x27, "semicolon": 0x29, "backslash": 0x2A, "comma": 0x2B,
	"slash": 0x2C, "period": 0x2F, "grave": 0x32,

	"f1": 0x7A, "f2": 0x78, "f3": 0x63, "f4": 0x76, "f5": 0x60,
	"f6": 0x61, "f7": 0x62, "f8": 0x64, "f9": 0x65, "f10": 0x6D,
	"f11": 0x67, "f12": 0x6F, "f13": 0x69, "f14": 0x6B, "f15": 0x71,
	"f16": 0x6A, "f17": 0x40, "f18": 0x4F, "f19": 0x50, "f20": 0x5A,
}

func virtualKeyCode(k core.Key) (uint16, bool) {
	code, ok := keyCodes[k]
	return code, ok
}
