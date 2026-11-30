package core

import (
	"fmt"
	"strings"
)

// Modifier is a bit set of chord modifiers.
type Modifier uint8

// Modifier bits, combined with |.
const (
	ModCmd Modifier = 1 << iota
	ModCtrl
	ModOpt
	ModShift
)

// String renders the set in the canonical order cmd, ctrl, opt, shift.
func (m Modifier) String() string {
	var parts []string
	for _, p := range []struct {
		bit  Modifier
		name string
	}{{ModCmd, "cmd"}, {ModCtrl, "ctrl"}, {ModOpt, "opt"}, {ModShift, "shift"}} {
		if m&p.bit != 0 {
			parts = append(parts, p.name)
		}
	}
	return strings.Join(parts, "+")
}

// Chord is a modifier set plus one main key.
type Chord struct {
	Mods Modifier
	Key  Key
}

// String returns the canonical form, which is also what duplicate detection
// and the config file use.
func (c Chord) String() string {
	if c.Mods == 0 {
		return string(c.Key)
	}
	return c.Mods.String() + "+" + string(c.Key)
}

// IsZero reports whether the chord is unset.
func (c Chord) IsZero() bool { return c.Mods == 0 && c.Key == "" }

var modifierAliases = map[string]Modifier{
	"cmd": ModCmd, "command": ModCmd, "meta": ModCmd, "⌘": ModCmd,
	"ctrl": ModCtrl, "control": ModCtrl, "⌃": ModCtrl,
	"opt": ModOpt, "option": ModOpt, "alt": ModOpt, "⌥": ModOpt,
	"shift": ModShift, "⇧": ModShift,
}

var keyAliases = map[string]Key{
	"escape": KeyEsc, "enter": KeyReturn, "return": KeyReturn,
	"del": KeyDelete, "backspace": KeyDelete, "delete": KeyDelete,
	"spacebar": KeySpace, "space": KeySpace,
	"pgup": KeyPageUp, "pgdn": KeyPageDown,
	"arrowleft": KeyLeft, "arrowright": KeyRight,
	"arrowup": KeyUp, "arrowdown": KeyDown,
}

// ParseChord accepts forms like "cmd+shift+o", "Shift+Cmd+O", "⌘⇧O" and
// "ctrl+alt+t", and returns the canonical representation.
func ParseChord(s string) (Chord, error) {
	original := strings.TrimSpace(s)
	if original == "" {
		return Chord{}, fmt.Errorf("empty hotkey")
	}

	// Normalise glyph style combinations ("⌘⇧O", "⌘+⇧+O") into token form.
	normalised := original
	if strings.ContainsAny(original, "⌘⌃⌥⇧") {
		normalised = strings.NewReplacer(
			"⌘", "cmd+", "⌃", "ctrl+", "⌥", "opt+", "⇧", "shift+",
		).Replace(original)
		// "⌘+⇧+O" becomes "cmd++shift++O" after symbol expansion.
		for strings.Contains(normalised, "++") {
			normalised = strings.ReplaceAll(normalised, "++", "+")
		}
		normalised = strings.Trim(normalised, "+")
	}

	parts := strings.Split(normalised, "+")
	tokens := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.ToLower(strings.TrimSpace(p))
		if p == "" {
			return Chord{}, fmt.Errorf("empty modifier or key in %q", original)
		}
		tokens = append(tokens, p)
	}
	if len(tokens) < 2 {
		return Chord{}, fmt.Errorf("%q: a hotkey needs at least one modifier and one key", original)
	}

	var mods Modifier
	for _, tok := range tokens[:len(tokens)-1] {
		m, ok := modifierAliases[tok]
		if !ok {
			return Chord{}, fmt.Errorf("%q: unknown modifier %q", original, tok)
		}
		mods |= m
	}

	last := tokens[len(tokens)-1]
	if _, isMod := modifierAliases[last]; isMod {
		return Chord{}, fmt.Errorf("%q: missing main key after modifiers", original)
	}
	key := Key(last)
	if alias, ok := keyAliases[last]; ok {
		key = alias
	}
	if !ValidKey(key) {
		return Chord{}, fmt.Errorf("%q: unknown key %q", original, last)
	}
	if mods == 0 {
		return Chord{}, fmt.Errorf("%q: a hotkey needs at least one modifier", original)
	}

	return Chord{Mods: mods, Key: key}, nil
}

// MustParseChord is for tests, defaults and fixtures only.
func MustParseChord(s string) Chord {
	c, err := ParseChord(s)
	if err != nil {
		panic(err)
	}
	return c
}
