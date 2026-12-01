package tui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/Lime65/kuku-start/internal/core"
)

type fakeStore struct {
	cfg     core.Config
	saves   int
	saveErr error
}

func (f *fakeStore) Path() string { return "/tmp/kuku-tui-test.toml" }
func (f *fakeStore) Load(context.Context) (core.Config, error) {
	return f.cfg, nil
}
func (f *fakeStore) Save(_ context.Context, cfg core.Config) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	f.cfg = cfg
	f.saves++
	return nil
}

func testConfig(t *testing.T, pairs ...[2]string) core.Config {
	t.Helper()
	cfg := core.Config{Version: core.CurrentVersion, Options: core.DefaultOptions()}
	for _, p := range pairs {
		chord, err := core.ParseChord(p[0])
		if err != nil {
			t.Fatal(err)
		}
		target, err := core.NewTargetFromValue(p[1], nil)
		if err != nil {
			t.Fatal(err)
		}
		cfg.Bindings = append(cfg.Bindings, core.Binding{Chord: chord, Target: target})
	}
	return cfg
}

func newModel(t *testing.T, cfg core.Config) (*Model, *fakeStore) {
	t.Helper()
	store := &fakeStore{cfg: cfg}
	m := New(context.Background(), Deps{Store: store})
	if m.fatal != "" {
		t.Fatalf("model fatal: %s", m.fatal)
	}
	return m, store
}

func key(s string) tea.KeyMsg {
	switch s {
	case "enter":
		return tea.KeyMsg{Type: tea.KeyEnter}
	case "esc":
		return tea.KeyMsg{Type: tea.KeyEsc}
	case "tab":
		return tea.KeyMsg{Type: tea.KeyTab}
	case "shift+tab":
		return tea.KeyMsg{Type: tea.KeyShiftTab}
	default:
		return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
	}
}

func send(t *testing.T, m *Model, s string) *Model {
	t.Helper()
	next, _ := m.Update(key(s))
	nm, ok := next.(*Model)
	if !ok {
		t.Fatalf("Update returned %T", next)
	}
	return nm
}

func TestAddBinding(t *testing.T) {
	m, store := newModel(t, testConfig(t))
	m = send(t, m, "a")
	if m.mode != modeForm {
		t.Fatal("not in form mode")
	}
	m.inputs[0].SetValue("cmd+shift+g")
	m.inputs[1].SetValue("https://github.com")
	m = send(t, m, "enter")

	if store.saves != 1 {
		t.Fatalf("saves = %d", store.saves)
	}
	if m.mode != modeList {
		t.Fatalf("mode = %v, want list", m.mode)
	}
	if len(store.cfg.Bindings) != 1 {
		t.Fatalf("bindings = %d", len(store.cfg.Bindings))
	}
	if got := store.cfg.Bindings[0].Target.Kind; got != core.TargetURL {
		t.Fatalf("target kind = %v", got)
	}
	if m.toast == "" {
		t.Fatal("no toast after save")
	}
}

func TestAddRejectsInvalidHotkey(t *testing.T) {
	m, store := newModel(t, testConfig(t))
	m = send(t, m, "a")
	m.inputs[0].SetValue("o")
	m.inputs[1].SetValue("com.apple.Safari")
	m = send(t, m, "enter")

	if m.mode != modeForm || m.formErr == "" {
		t.Fatalf("invalid hotkey accepted: mode=%v err=%q", m.mode, m.formErr)
	}
	if store.saves != 0 {
		t.Fatal("invalid binding was saved")
	}
}

func TestAddRejectsDuplicate(t *testing.T) {
	m, store := newModel(t, testConfig(t, [2]string{"cmd+shift+o", "com.apple.Safari"}))
	m = send(t, m, "a")
	m.inputs[0].SetValue("cmd+shift+o")
	m.inputs[1].SetValue("com.apple.TextEdit")
	send(t, m, "enter")

	if m.formErr == "" || !strings.Contains(m.formErr, "duplicate") {
		t.Fatalf("duplicate not rejected: %q", m.formErr)
	}
	if store.saves != 0 {
		t.Fatal("duplicate was saved")
	}
}

func TestEditBinding(t *testing.T) {
	m, store := newModel(t, testConfig(t, [2]string{"cmd+shift+o", "com.apple.Safari"}))
	m = send(t, m, "e")
	if got := m.inputs[0].Value(); got != "cmd+shift+o" {
		t.Fatalf("prefill hotkey = %q", got)
	}
	m.inputs[1].SetValue("com.apple.TextEdit")
	send(t, m, "enter")

	if store.saves != 1 {
		t.Fatalf("saves = %d", store.saves)
	}
	if got := store.cfg.Bindings[0].Target.Value; got != "com.apple.TextEdit" {
		t.Fatalf("target = %q", got)
	}
}

func TestDeleteBinding(t *testing.T) {
	m, store := newModel(t, testConfig(t,
		[2]string{"cmd+shift+o", "com.apple.Safari"},
		[2]string{"cmd+shift+t", "com.apple.TextEdit"},
	))
	m = send(t, m, "d")
	if m.mode != modeConfirm {
		t.Fatal("delete did not ask for confirmation")
	}
	m = send(t, m, "n")
	if store.saves != 0 || len(store.cfg.Bindings) != 2 {
		t.Fatal("cancel deleted a binding")
	}

	m = send(t, m, "d")
	send(t, m, "y")
	if store.saves != 1 {
		t.Fatalf("saves = %d", store.saves)
	}
	if len(store.cfg.Bindings) != 1 || store.cfg.Bindings[0].Chord.String() != "cmd+shift+t" {
		t.Fatalf("wrong binding removed: %+v", store.cfg.Bindings)
	}
}

func TestHelpToggle(t *testing.T) {
	m, _ := newModel(t, testConfig(t))
	m = send(t, m, "?")
	if m.mode != modeHelp {
		t.Fatal("help not shown")
	}
	m = send(t, m, "x")
	if m.mode != modeList {
		t.Fatal("help did not close")
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("short", 10); got != "short" {
		t.Fatalf("got %q", got)
	}
	if got := truncate("abcdefghij", 5); got != "abcd…" {
		t.Fatalf("got %q", got)
	}
}

func TestViewsRender(t *testing.T) {
	m, _ := newModel(t, testConfig(t, [2]string{"cmd+shift+o", "com.apple.Safari"}))
	if view := m.View(); !strings.Contains(view, "cmd+shift+o") || !strings.Contains(view, "kuku") {
		t.Fatalf("list view missing content:\n%s", view)
	}
	m = send(t, m, "a")
	if view := m.View(); !strings.Contains(view, "add binding") {
		t.Fatalf("form view missing heading:\n%s", view)
	}
	m = send(t, m, "esc")
	m = send(t, m, "?")
	if view := m.View(); !strings.Contains(view, "move selection") {
		t.Fatalf("help view missing content:\n%s", view)
	}
	m = send(t, m, "x")
	m = send(t, m, "d")
	if view := m.View(); !strings.Contains(view, "Delete") {
		t.Fatalf("confirm view missing content:\n%s", view)
	}
}

func TestStatusUnavailable(t *testing.T) {
	m, _ := newModel(t, testConfig(t, [2]string{"cmd+shift+o", "com.apple.Safari"}))
	if !m.statusUnavailable {
		t.Fatal("missing control channel should mark status unavailable")
	}
	if line := m.daemonLine(); !strings.Contains(line, "unavailable") {
		t.Fatalf("daemon line = %q", line)
	}
	if state, _ := m.stateFor(m.cfg.Bindings[0]); state != "—" {
		t.Fatalf("state = %q, want a dash", state)
	}

	m.deps.Running = func() bool { return true }
	if line := m.daemonLine(); !strings.Contains(line, "running") {
		t.Fatalf("daemon line with live lock = %q", line)
	}
}
