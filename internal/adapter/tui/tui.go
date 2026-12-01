// Package tui is the optional terminal editor for the binding list. It edits
// the config file through port.Store and asks the daemon to reload through
// injected functions, so it never depends on the control adapter directly.
package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/Lime65/kuku-start/internal/core"
	"github.com/Lime65/kuku-start/internal/port"
)

type mode int

const (
	modeList mode = iota
	modeForm
	modeConfirm
	modeHelp
)

var (
	titleStyle = lipgloss.NewStyle().Bold(true)
	dimStyle   = lipgloss.NewStyle().Faint(true)
	errStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("9"))
	okStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("10"))
	warnStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("11"))
	selStyle   = lipgloss.NewStyle().Reverse(true)
	labelStyle = lipgloss.NewStyle().Bold(true).Width(8)
)

// Deps are the TUI's collaborators. Status/reload are optional: without them
// the editor still works, it just cannot show daemon state.
type Deps struct {
	Store        port.Store
	LoadStatus   func(context.Context) (port.Status, error)
	ReloadDaemon func(context.Context) error
	// Running is used when the control channel is unavailable (Windows): the
	// single-instance lock still tells us whether the daemon is alive.
	Running func() bool
}

// Model is the bubbletea model.
type Model struct {
	deps Deps
	cfg  core.Config

	status            *port.Status
	statusErr         string
	statusUnavailable bool

	mode    mode
	cursor  int
	confirm int
	editing int // -1 when adding
	inputs  []textinput.Model
	focus   int
	formErr string
	toast   string
	fatal   string
}

// New loads the config and daemon status, then returns a ready model.
func New(ctx context.Context, deps Deps) *Model {
	m := &Model{deps: deps, editing: -1}
	if deps.Store == nil {
		m.fatal = "no configuration store"
	} else if cfg, err := deps.Store.Load(ctx); err != nil {
		m.fatal = err.Error()
	} else {
		m.cfg = cfg
	}
	m.inputs = newInputs()
	m.refreshStatus(ctx)
	return m
}

func newInputs() []textinput.Model {
	mk := func(placeholder string, limit int) textinput.Model {
		ti := textinput.New()
		ti.Placeholder = placeholder
		ti.CharLimit = limit
		ti.Width = 52
		ti.Prompt = ""
		return ti
	}
	return []textinput.Model{
		mk("required, e.g. cmd+shift+o", 64),
		mk("com.apple.Safari, /Applications/X.app, https://…", 256),
		mk("optional, space separated", 256),
	}
}

func (m *Model) refreshStatus(ctx context.Context) {
	if m.deps.LoadStatus == nil {
		m.status = nil
		m.statusUnavailable = true
		m.statusErr = ""
		return
	}
	m.statusUnavailable = false
	st, err := m.deps.LoadStatus(ctx)
	if err != nil {
		m.status = nil
		m.statusErr = err.Error()
		return
	}
	m.status = &st
	m.statusErr = ""
}

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd { return nil }

// Update implements tea.Model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		width := msg.Width - 20
		if width < 20 {
			width = 20
		}
		for i := range m.inputs {
			m.inputs[i].Width = width
		}
		return m, nil
	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		return m, tea.Quit
	}
	if m.fatal != "" {
		if msg.String() == "q" || msg.String() == "esc" {
			return m, tea.Quit
		}
		return m, nil
	}

	switch m.mode {
	case modeHelp:
		m.mode = modeList
		return m, nil
	case modeConfirm:
		return m.handleConfirm(msg)
	case modeForm:
		return m.handleForm(msg)
	default:
		return m.handleList(msg)
	}
}

func (m *Model) handleList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q":
		return m, tea.Quit
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < len(m.cfg.Bindings)-1 {
			m.cursor++
		}
	case "a":
		m.startForm(-1)
	case "e", "enter":
		if len(m.cfg.Bindings) > 0 {
			m.startForm(m.cursor)
		}
	case "d":
		if len(m.cfg.Bindings) > 0 {
			m.confirm = m.cursor
			m.mode = modeConfirm
		}
	case "r":
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		m.reloadDaemon(ctx)
		m.refreshStatus(ctx)
	case "?":
		m.mode = modeHelp
	}
	return m, nil
}

func (m *Model) handleConfirm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "y", "Y":
		idx := m.confirm
		if idx >= 0 && idx < len(m.cfg.Bindings) {
			candidate := m.cfg
			candidate.Bindings = slices.Delete(slices.Clone(m.cfg.Bindings), idx, idx+1)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			if err := m.deps.Store.Save(ctx, candidate); err != nil {
				cancel()
				m.toast = "delete failed: " + err.Error()
				m.mode = modeList
				return m, nil
			}
			m.cfg = candidate
			m.reloadDaemon(ctx)
			m.refreshStatus(ctx)
			cancel()
			if m.cursor >= len(m.cfg.Bindings) {
				m.cursor = len(m.cfg.Bindings) - 1
			}
			if m.cursor < 0 {
				m.cursor = 0
			}
		}
		m.mode = modeList
	case "n", "N", "esc":
		m.mode = modeList
	}
	return m, nil
}

func (m *Model) handleForm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = modeList
		m.formErr = ""
	case "tab":
		m.moveFocus(1)
	case "shift+tab":
		m.moveFocus(-1)
	case "enter":
		m.submit()
	default:
		var cmd tea.Cmd
		m.inputs[m.focus], cmd = m.inputs[m.focus].Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m *Model) moveFocus(delta int) {
	m.focus = (m.focus + delta + len(m.inputs)) % len(m.inputs)
	for i := range m.inputs {
		if i == m.focus {
			m.inputs[i].Focus()
		} else {
			m.inputs[i].Blur()
		}
	}
}

func (m *Model) startForm(index int) {
	m.mode = modeForm
	m.editing = index
	m.formErr = ""
	m.toast = ""
	m.focus = 0

	for i := range m.inputs {
		m.inputs[i].SetValue("")
		m.inputs[i].Blur()
	}
	if index >= 0 && index < len(m.cfg.Bindings) {
		b := m.cfg.Bindings[index]
		m.inputs[0].SetValue(b.Chord.String())
		m.inputs[1].SetValue(b.Target.Value)
		m.inputs[2].SetValue(strings.Join(b.Target.Args, " "))
	}
	m.inputs[0].Focus()
}

func (m *Model) submit() {
	chord, err := core.ParseChord(strings.TrimSpace(m.inputs[0].Value()))
	if err != nil {
		m.formErr = err.Error()
		return
	}
	target, err := core.NewTargetFromValue(strings.TrimSpace(m.inputs[1].Value()), strings.Fields(m.inputs[2].Value()))
	if err != nil {
		m.formErr = err.Error()
		return
	}

	candidate := m.cfg
	candidate.Bindings = slices.Clone(m.cfg.Bindings)
	binding := core.Binding{Chord: chord, Target: target}
	if m.editing >= 0 && m.editing < len(candidate.Bindings) {
		candidate.Bindings[m.editing] = binding
	} else {
		candidate.Bindings = append(candidate.Bindings, binding)
	}
	if err := candidate.Validate(); err != nil {
		m.formErr = strings.TrimPrefix(err.Error(), "invalid configuration:\n  - ")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := m.deps.Store.Save(ctx, candidate); err != nil {
		m.formErr = err.Error()
		return
	}
	m.cfg = candidate
	m.mode = modeList
	if m.cursor >= len(m.cfg.Bindings) {
		m.cursor = len(m.cfg.Bindings) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	m.reloadDaemon(ctx)
	m.refreshStatus(ctx)
}

func (m *Model) reloadDaemon(ctx context.Context) {
	if m.deps.ReloadDaemon == nil {
		m.toast = "saved"
		return
	}
	if err := m.deps.ReloadDaemon(ctx); err != nil {
		m.toast = "saved, but daemon reload failed: " + err.Error()
		return
	}
	m.toast = "saved and reloaded"
}

// View implements tea.Model.
func (m *Model) View() string {
	if m.fatal != "" {
		return fmt.Sprintf("%s\n\n%s\n\n%s\n",
			titleStyle.Render("kuku"),
			errStyle.Render("cannot load config: "+m.fatal),
			dimStyle.Render("q quit"),
		)
	}
	switch m.mode {
	case modeForm:
		return m.viewForm()
	case modeHelp:
		return m.viewHelp()
	case modeConfirm:
		return m.viewConfirm()
	default:
		return m.viewList()
	}
}

func (m *Model) viewList() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s  %s\n", titleStyle.Render("kuku"), m.daemonLine())
	fmt.Fprintf(&b, "%s\n\n", dimStyle.Render(m.deps.Store.Path()))

	if len(m.cfg.Bindings) == 0 {
		b.WriteString(dimStyle.Render("no bindings yet — press a to add one"))
		b.WriteString("\n")
	} else {
		fmt.Fprintf(&b, "  %-16s %-40s %s\n", "HOTKEY", "TARGET", "STATE")
		for i, binding := range m.cfg.Bindings {
			state, style := m.stateFor(binding)
			line := fmt.Sprintf("%-16s %-40s %s",
				truncate(binding.Chord.String(), 16),
				truncate(binding.Target.String(), 40),
				style.Render(state))
			if i == m.cursor {
				b.WriteString(selStyle.Render("▸ " + line))
			} else {
				b.WriteString("  " + line)
			}
			b.WriteString("\n")
		}
	}

	b.WriteString("\n")
	if m.toast != "" {
		b.WriteString(okStyle.Render(m.toast))
		b.WriteString("\n")
	}
	b.WriteString(dimStyle.Render("↑/↓ move · a add · e edit · d delete · r reload daemon · ? help · q quit"))
	b.WriteString("\n")
	return b.String()
}

func (m *Model) viewForm() string {
	heading := "add binding"
	if m.editing >= 0 {
		heading = "edit binding"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s  %s\n\n", titleStyle.Render("kuku"), heading)

	labels := []string{"hotkey", "target", "args"}
	for i := range m.inputs {
		label := labelStyle.Render(labels[i])
		line := fmt.Sprintf("%s %s", label, m.inputs[i].View())
		if i == m.focus {
			line = "▸ " + line
		} else {
			line = "  " + line
		}
		b.WriteString(line)
		b.WriteString("\n")
	}
	b.WriteString("\n")
	if m.formErr != "" {
		b.WriteString(errStyle.Render(m.formErr))
		b.WriteString("\n\n")
	}
	b.WriteString(dimStyle.Render("target is inferred: absolute path · http(s) URL · otherwise a bundle id"))
	b.WriteString("\n")
	b.WriteString(dimStyle.Render("tab next · enter save · esc cancel"))
	b.WriteString("\n")
	return b.String()
}

func (m *Model) viewConfirm() string {
	name := ""
	if m.confirm >= 0 && m.confirm < len(m.cfg.Bindings) {
		name = m.cfg.Bindings[m.confirm].Chord.String()
	}
	return fmt.Sprintf("%s\n\nDelete %s?  %s\n",
		titleStyle.Render("kuku"),
		titleStyle.Render(name),
		dimStyle.Render("y confirm · n cancel"),
	)
}

func (m *Model) viewHelp() string {
	lines := []string{
		titleStyle.Render("kuku — keys"),
		"",
		"  ↑/↓, j/k   move selection",
		"  a          add a binding",
		"  e, enter   edit selected binding",
		"  d          delete selected binding",
		"  r          ask the daemon to reload",
		"  ?          this help",
		"  q          quit",
		"",
		"  In the form: tab moves focus, enter saves, esc cancels.",
		"  Targets: /path/to/App.app, https://…, or a bundle id.",
		"",
		dimStyle.Render("press any key to go back"),
	}
	return strings.Join(lines, "\n") + "\n"
}

func (m *Model) daemonLine() string {
	if m.statusUnavailable {
		if m.deps.Running != nil && m.deps.Running() {
			return warnStyle.Render("daemon: running (status unavailable)")
		}
		return warnStyle.Render("daemon: status unavailable")
	}
	if m.statusErr != "" || m.status == nil {
		return warnStyle.Render("daemon: not running")
	}
	line := fmt.Sprintf("daemon: pid %d", m.status.PID)
	if m.status.Paused {
		line += " [paused]"
	}
	return okStyle.Render(line)
}

func (m *Model) stateFor(b core.Binding) (string, lipgloss.Style) {
	if m.statusUnavailable || m.statusErr != "" || m.status == nil {
		return "—", dimStyle
	}
	for _, sb := range m.status.Bindings {
		if sb.Hotkey != b.Chord.String() {
			continue
		}
		if !sb.Registered {
			return "FAILED", errStyle
		}
		return "ok", okStyle
	}
	return "not applied", warnStyle
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n <= 1 {
		return string(r[:n])
	}
	return string(r[:n-1]) + "…"
}

// Run starts the TUI until the user quits.
func Run(ctx context.Context, deps Deps) error {
	m := New(ctx, deps)
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithContext(ctx))
	_, err := p.Run()
	return err
}
