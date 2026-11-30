package core

import (
	"sort"
	"strconv"
)

// Key is a logical, platform independent key name. The Carbon adapter owns the
// mapping from these names to macOS virtual key codes.
type Key string

// Named keys. Letters, digits and F-keys are validated by buildKeys.
const (
	KeySpace        Key = "space"
	KeyTab          Key = "tab"
	KeyReturn       Key = "return"
	KeyEsc          Key = "esc"
	KeyDelete       Key = "delete"
	KeyForwardDel   Key = "forwarddelete"
	KeyLeft         Key = "left"
	KeyRight        Key = "right"
	KeyUp           Key = "up"
	KeyDown         Key = "down"
	KeyHome         Key = "home"
	KeyEnd          Key = "end"
	KeyPageUp       Key = "pageup"
	KeyPageDown     Key = "pagedown"
	KeyMinus        Key = "minus"
	KeyEqual        Key = "equal"
	KeyLeftBracket  Key = "leftbracket"
	KeyRightBracket Key = "rightbracket"
	KeySemicolon    Key = "semicolon"
	KeyQuote        Key = "quote"
	KeyComma        Key = "comma"
	KeyPeriod       Key = "period"
	KeySlash        Key = "slash"
	KeyBackslash    Key = "backslash"
	KeyGrave        Key = "grave"
)

// keyNames is the complete set of keys accepted in a hotkey. Keeping this list
// explicit (instead of accepting arbitrary strings) makes typos fail loudly.
var keyNames = buildKeys()

func buildKeys() map[Key]struct{} {
	set := make(map[Key]struct{}, 96)
	for _, k := range []Key{
		KeySpace, KeyTab, KeyReturn, KeyEsc, KeyDelete, KeyForwardDel,
		KeyLeft, KeyRight, KeyUp, KeyDown, KeyHome, KeyEnd,
		KeyPageUp, KeyPageDown,
		KeyMinus, KeyEqual, KeyLeftBracket, KeyRightBracket, KeySemicolon,
		KeyQuote, KeyComma, KeyPeriod, KeySlash, KeyBackslash, KeyGrave,
	} {
		set[k] = struct{}{}
	}
	for r := 'a'; r <= 'z'; r++ {
		set[Key(string(r))] = struct{}{}
	}
	for r := '0'; r <= '9'; r++ {
		set[Key(string(r))] = struct{}{}
	}
	for i := 1; i <= 20; i++ {
		set[Key("f"+strconv.Itoa(i))] = struct{}{}
	}
	return set
}

// ValidKey reports whether k is a supported key name.
func ValidKey(k Key) bool {
	_, ok := keyNames[k]
	return ok
}

// AllKeys returns every supported key name, sorted, for help output and TUI
// pickers.
func AllKeys() []Key {
	out := make([]Key, 0, len(keyNames))
	for k := range keyNames {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
