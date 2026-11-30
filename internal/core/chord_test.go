package core

import (
	"errors"
	"strings"
	"testing"
)

func TestParseChordCanonical(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"cmd+shift+o", "cmd+shift+o"},
		{"Shift+Cmd+O", "cmd+shift+o"},
		{"  cmd + shift + o  ", "cmd+shift+o"},
		{"⌘⇧O", "cmd+shift+o"},
		{"⌘+⇧+O", "cmd+shift+o"},
		{"ctrl+alt+t", "ctrl+opt+t"},
		{"option+control+f12", "ctrl+opt+f12"},
		{"cmd+cmd+cmd+k", "cmd+k"},
		{"cmd+leftbracket", "cmd+leftbracket"},
		{"cmd+space", "cmd+space"},
	}
	for _, tt := range tests {
		got, err := ParseChord(tt.in)
		if err != nil {
			t.Errorf("ParseChord(%q) error = %v", tt.in, err)
			continue
		}
		if got.String() != tt.want {
			t.Errorf("ParseChord(%q) = %q, want %q", tt.in, got.String(), tt.want)
		}
	}
}

func TestParseChordRejects(t *testing.T) {
	tests := []string{
		"",
		"   ",
		"o",              // no modifier
		"shift",          // modifier only
		"cmd+",           // trailing separator
		"cmd++o",         // empty token
		"cmd+shift",      // no key
		"hyper+o",        // unknown modifier
		"cmd+unknownkey", // unknown key
		"cmd+⌘",          // glyph is not a key
	}
	for _, in := range tests {
		if got, err := ParseChord(in); err == nil {
			t.Errorf("ParseChord(%q) = %q, want error", in, got.String())
		}
	}
}

func TestChordRoundTrip(t *testing.T) {
	for _, k := range AllKeys() {
		c := Chord{Mods: ModCmd | ModCtrl | ModOpt | ModShift, Key: k}
		parsed, err := ParseChord(c.String())
		if err != nil {
			t.Fatalf("round trip %q: %v", c.String(), err)
		}
		if parsed != c {
			t.Fatalf("round trip %q = %+v, want %+v", c.String(), parsed, c)
		}
	}
}

func TestAllKeysComplete(t *testing.T) {
	// 26 letters + 10 digits + 20 function keys + 24 named keys.
	if got, want := len(AllKeys()), 81; got != want {
		t.Fatalf("len(AllKeys()) = %d, want %d", got, want)
	}
	for _, k := range []Key{"a", "z", "0", "9", "f1", "f20", "space", "pagedown", "grave"} {
		if !ValidKey(k) {
			t.Errorf("ValidKey(%q) = false", k)
		}
	}
	if ValidKey("f21") || ValidKey("") {
		t.Error("invalid key accepted")
	}
}

func TestModifierString(t *testing.T) {
	if got := (ModCmd | ModShift).String(); got != "cmd+shift" {
		t.Errorf("got %q", got)
	}
	if got := (ModCtrl | ModOpt | ModShift | ModCmd).String(); got != "cmd+ctrl+opt+shift" {
		t.Errorf("got %q", got)
	}
	if got := Modifier(0).String(); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestValidateConfig(t *testing.T) {
	base := func() Config {
		return Config{
			Version: CurrentVersion,
			Options: DefaultOptions(),
			Bindings: []Binding{{
				Chord:  MustParseChord("cmd+shift+o"),
				Target: mustTarget(t, "com.apple.Safari", "", "", nil),
			}},
		}
	}

	if err := base().Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}

	dup := base()
	dup.Bindings = append(dup.Bindings, Binding{
		Chord:  MustParseChord("shift+cmd+o"),
		Target: mustTarget(t, "com.apple.TextEdit", "", "", nil),
	})
	err := dup.Validate()
	if !errors.Is(err, ErrValidation) || !strings.Contains(err.Error(), "duplicate hotkey") {
		t.Fatalf("duplicate not reported: %v", err)
	}

	future := base()
	future.Version = CurrentVersion + 1
	if err := future.Validate(); err == nil {
		t.Fatal("future version accepted")
	}

	badTimeout := base()
	badTimeout.Options.LaunchTimeout = 0
	if err := badTimeout.Validate(); err == nil {
		t.Fatal("zero timeout accepted")
	}

	badFeedback := base()
	badFeedback.Options.Feedback = "beep"
	if err := badFeedback.Validate(); err == nil {
		t.Fatal("bad feedback accepted")
	}
}

func mustTarget(t *testing.T, bundle, path, url string, args []string) Target {
	t.Helper()
	tg, err := NewTarget(bundle, path, url, args)
	if err != nil {
		t.Fatalf("NewTarget: %v", err)
	}
	return tg
}
