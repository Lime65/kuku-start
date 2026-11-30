package app

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/Lime65/kuku-start/internal/core"
	"github.com/Lime65/kuku-start/internal/port"
)

func testConfig(t *testing.T, pairs ...[2]string) core.Config {
	t.Helper()
	cfg := core.Config{Version: core.CurrentVersion, Options: core.DefaultOptions()}
	for _, p := range pairs {
		chord, err := core.ParseChord(p[0])
		if err != nil {
			t.Fatalf("chord %q: %v", p[0], err)
		}
		target, err := core.NewTarget(p[1], "", "", nil)
		if err != nil {
			t.Fatalf("target %q: %v", p[1], err)
		}
		cfg.Bindings = append(cfg.Bindings, core.Binding{Chord: chord, Target: target})
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("test config invalid: %v", err)
	}
	return cfg
}

type fakeStore struct {
	mu  sync.Mutex
	cfg core.Config
	err error
}

func (f *fakeStore) Path() string { return "/tmp/kuku-test.toml" }
func (f *fakeStore) Load(context.Context) (core.Config, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return core.Config{}, f.err
	}
	return f.cfg, nil
}
func (f *fakeStore) Save(_ context.Context, cfg core.Config) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cfg = cfg
	return nil
}
func (f *fakeStore) set(cfg core.Config) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cfg = cfg
}

type fakeRegistrar struct {
	mu     sync.Mutex
	active map[core.Chord]func()
	fail   map[core.Chord]error
	closed bool
}

func newFakeRegistrar() *fakeRegistrar {
	return &fakeRegistrar{active: map[core.Chord]func(){}, fail: map[core.Chord]error{}}
}

func (f *fakeRegistrar) Register(ch core.Chord, fire func()) (port.Registration, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.fail[ch]; err != nil {
		return nil, err
	}
	f.active[ch] = fire
	return &fakeRegistration{f: f, ch: ch}, nil
}

func (f *fakeRegistrar) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	f.active = map[core.Chord]func(){}
	return nil
}

func (f *fakeRegistrar) fire(t *testing.T, chord string) {
	t.Helper()
	ch, err := core.ParseChord(chord)
	if err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	fn := f.active[ch]
	f.mu.Unlock()
	if fn == nil {
		t.Fatalf("hotkey %q is not registered", chord)
	}
	fn()
}

func (f *fakeRegistrar) has(chord string) bool {
	ch, err := core.ParseChord(chord)
	if err != nil {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.active[ch]
	return ok
}

func (f *fakeRegistrar) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.active)
}

type fakeRegistration struct {
	f  *fakeRegistrar
	ch core.Chord
}

func (r *fakeRegistration) Close() error {
	r.f.mu.Lock()
	defer r.f.mu.Unlock()
	delete(r.f.active, r.ch)
	return nil
}

type launchCall struct {
	target      core.Target
	hasDeadline bool
}

type fakeLauncher struct {
	mu    sync.Mutex
	calls []launchCall
	block bool
}

func (f *fakeLauncher) Launch(ctx context.Context, t core.Target) error {
	_, hasDeadline := ctx.Deadline()
	if f.block {
		<-ctx.Done()
		return ctx.Err()
	}
	f.mu.Lock()
	f.calls = append(f.calls, launchCall{target: t, hasDeadline: hasDeadline})
	f.mu.Unlock()
	return nil
}

func (f *fakeLauncher) snapshot() []launchCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]launchCall(nil), f.calls...)
}

func newTestDaemon(store port.Store, reg port.HotkeyRegistrar, launcher port.Launcher) *Daemon {
	return New(Deps{
		Store:     store,
		Registrar: reg,
		Launcher:  launcher,
		Logger:    slog.New(slog.NewTextHandler(testWriter{}, &slog.HandlerOptions{Level: slog.LevelError})),
	})
}

type testWriter struct{}

func (testWriter) Write(p []byte) (int, error) { return len(p), nil }

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestStartRegistersAndLaunches(t *testing.T) {
	store := &fakeStore{cfg: testConfig(t, [2]string{"cmd+shift+o", "com.apple.Safari"})}
	reg := newFakeRegistrar()
	launcher := &fakeLauncher{}
	d := newTestDaemon(store, reg, launcher)

	if err := d.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()

	if !reg.has("cmd+shift+o") {
		t.Fatal("binding was not registered")
	}
	reg.fire(t, "cmd+shift+o")
	waitFor(t, "launch", func() bool { return len(launcher.snapshot()) == 1 })

	call := launcher.snapshot()[0]
	if call.target.Kind != core.TargetAppBundle || call.target.Value != "com.apple.Safari" {
		t.Fatalf("unexpected target: %+v", call.target)
	}
	if !call.hasDeadline {
		t.Fatal("launch context had no deadline")
	}
}

func TestDedupeRepeatedPresses(t *testing.T) {
	store := &fakeStore{cfg: testConfig(t, [2]string{"cmd+shift+o", "com.apple.Safari"})}
	reg := newFakeRegistrar()
	launcher := &fakeLauncher{}
	d := newTestDaemon(store, reg, launcher)
	if err := d.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()

	reg.fire(t, "cmd+shift+o")
	waitFor(t, "first launch", func() bool { return len(launcher.snapshot()) == 1 })
	reg.fire(t, "cmd+shift+o")
	time.Sleep(350 * time.Millisecond)
	if got := len(launcher.snapshot()); got != 1 {
		t.Fatalf("dedupe failed: %d launches", got)
	}
	reg.fire(t, "cmd+shift+o")
	waitFor(t, "second launch", func() bool { return len(launcher.snapshot()) == 2 })
}

func TestReloadAddsAndRemoves(t *testing.T) {
	store := &fakeStore{cfg: testConfig(t, [2]string{"cmd+shift+o", "com.apple.Safari"})}
	reg := newFakeRegistrar()
	launcher := &fakeLauncher{}
	d := newTestDaemon(store, reg, launcher)
	if err := d.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()

	store.set(testConfig(t, [2]string{"cmd+shift+t", "com.apple.TextEdit"}))
	if err := d.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	if reg.has("cmd+shift+o") {
		t.Fatal("old binding still registered")
	}
	if !reg.has("cmd+shift+t") {
		t.Fatal("new binding not registered")
	}
	reg.fire(t, "cmd+shift+t")
	waitFor(t, "launch", func() bool { return len(launcher.snapshot()) == 1 })
	if got := launcher.snapshot()[0].target.Value; got != "com.apple.TextEdit" {
		t.Fatalf("target = %q", got)
	}
}

func TestReloadAppliesPartialOnFailure(t *testing.T) {
	store := &fakeStore{cfg: testConfig(t, [2]string{"cmd+shift+o", "com.apple.Safari"})}
	reg := newFakeRegistrar()
	launcher := &fakeLauncher{}
	d := newTestDaemon(store, reg, launcher)
	if err := d.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()

	conflict, _ := core.ParseChord("cmd+shift+x")
	reg.fail[conflict] = errors.New("conflict")
	store.set(testConfig(t,
		[2]string{"cmd+shift+o", "com.apple.Safari"},
		[2]string{"cmd+shift+x", "com.apple.TextEdit"},
	))
	if err := d.Reload(context.Background()); err != nil {
		t.Fatalf("reload should apply the working bindings: %v", err)
	}
	if !reg.has("cmd+shift+o") {
		t.Fatal("previous binding lost")
	}
	if reg.has("cmd+shift+x") {
		t.Fatal("failed binding was registered")
	}
	if got := len(d.Config().Bindings); got != 2 {
		t.Fatalf("config not applied: %d bindings", got)
	}

	status, err := d.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var failed *port.BindingStatus
	for i := range status.Bindings {
		if status.Bindings[i].Hotkey == "cmd+shift+x" {
			failed = &status.Bindings[i]
		}
	}
	if failed == nil || failed.Registered || failed.Error == "" {
		t.Fatalf("failure not surfaced in status: %+v", status.Bindings)
	}
}

func TestPauseStopsDispatch(t *testing.T) {
	store := &fakeStore{cfg: testConfig(t, [2]string{"cmd+shift+o", "com.apple.Safari"})}
	reg := newFakeRegistrar()
	launcher := &fakeLauncher{}
	d := newTestDaemon(store, reg, launcher)
	if err := d.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()

	if err := d.SetPaused(context.Background(), true); err != nil {
		t.Fatal(err)
	}
	reg.fire(t, "cmd+shift+o")
	time.Sleep(150 * time.Millisecond)
	if got := len(launcher.snapshot()); got != 0 {
		t.Fatalf("paused daemon launched %d time(s)", got)
	}

	if err := d.SetPaused(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond) // clear the dedupe window
	reg.fire(t, "cmd+shift+o")
	waitFor(t, "launch after resume", func() bool { return len(launcher.snapshot()) == 1 })
}

func TestStatusReportsBindings(t *testing.T) {
	store := &fakeStore{cfg: testConfig(t,
		[2]string{"cmd+shift+o", "com.apple.Safari"},
		[2]string{"cmd+shift+t", "com.apple.TextEdit"},
	)}
	reg := newFakeRegistrar()
	bad, _ := core.ParseChord("cmd+shift+t")
	reg.fail[bad] = errors.New("denied")
	d := newTestDaemon(store, reg, &fakeLauncher{})
	if err := d.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()

	status, err := d.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if status.PID == 0 || status.ConfigPath == "" || len(status.Bindings) != 2 {
		t.Fatalf("unexpected status: %+v", status)
	}
	if status.Bindings[0].Hotkey != "cmd+shift+o" || !status.Bindings[0].Registered {
		t.Fatalf("first binding: %+v", status.Bindings[0])
	}
	if status.Bindings[1].Registered || status.Bindings[1].Error == "" {
		t.Fatalf("failed binding: %+v", status.Bindings[1])
	}
}

func TestReloadRejectsInvalidConfig(t *testing.T) {
	store := &fakeStore{cfg: testConfig(t, [2]string{"cmd+shift+o", "com.apple.Safari"})}
	reg := newFakeRegistrar()
	d := newTestDaemon(store, reg, &fakeLauncher{})
	if err := d.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()

	store.err = errors.New("bad toml")
	if err := d.Reload(context.Background()); err == nil {
		t.Fatal("invalid config reload succeeded")
	}
	if !reg.has("cmd+shift+o") {
		t.Fatal("bindings lost after invalid reload")
	}
}

func TestLaunchTimeoutFromConfig(t *testing.T) {
	cfg := testConfig(t, [2]string{"cmd+shift+o", "com.apple.Safari"})
	cfg.Options.LaunchTimeout = 150 * time.Millisecond
	store := &fakeStore{cfg: cfg}
	reg := newFakeRegistrar()
	launcher := &fakeLauncher{block: true}
	d := newTestDaemon(store, reg, launcher)
	if err := d.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Close() }()

	reg.fire(t, "cmd+shift+o")
	time.Sleep(400 * time.Millisecond)
	if d.workerCtx.Err() != nil {
		t.Fatal("worker context was cancelled by timed out launch")
	}
}

func TestCloseUnregistersAll(t *testing.T) {
	store := &fakeStore{cfg: testConfig(t,
		[2]string{"cmd+shift+o", "com.apple.Safari"},
		[2]string{"cmd+shift+t", "com.apple.TextEdit"},
	)}
	reg := newFakeRegistrar()
	d := newTestDaemon(store, reg, &fakeLauncher{})
	if err := d.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := reg.count(); got != 2 {
		t.Fatalf("registered %d, want 2", got)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if got := reg.count(); got != 0 {
		t.Fatalf("still registered after Close: %d", got)
	}
}
