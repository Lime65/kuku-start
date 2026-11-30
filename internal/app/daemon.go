// Package app contains the application service: it owns the lifecycle of the
// daemon (load, register, dispatch, reload, shutdown) and depends only on the
// port interfaces, never on macOS APIs directly.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/Lime65/kuku-start/internal/core"
	"github.com/Lime65/kuku-start/internal/port"
)

// workerCount bounds concurrent launches. Two is enough for human key presses
// and keeps a hung `open` from blocking every other hotkey.
const workerCount = 2

// jobQueueSize bounds pending launches; beyond that presses are dropped (and
// logged) instead of queueing unbounded work.
const jobQueueSize = 32

// Deps are the daemon's collaborators.
type Deps struct {
	Store     port.Store
	Watcher   port.Watcher // optional
	Registrar port.HotkeyRegistrar
	Launcher  port.Launcher
	Notifier  port.Notifier // optional
	Logger    *slog.Logger
	// Version is reported over the control socket.
	Version string
	// DedupeWindow merges repeated presses of the same chord. Zero disables it.
	DedupeWindow time.Duration
}

// Daemon is the running hotkey service.
type Daemon struct {
	deps   Deps
	log    *slog.Logger
	dedupe time.Duration

	jobs      chan job
	workerCtx context.Context
	cancel    context.CancelFunc
	wg        sync.WaitGroup

	watchCancel context.CancelFunc

	mu        sync.Mutex
	cfg       core.Config
	active    map[core.Chord]port.Registration
	failed    map[core.Chord]string
	lastFired map[core.Chord]time.Time
	startedAt time.Time
	paused    bool
	started   bool
	closed    bool
	closeOnce sync.Once
}

type job struct {
	chord   core.Chord
	target  core.Target
	timeout time.Duration
}

// New builds a daemon. Call Start to load config and register hotkeys.
func New(deps Deps) *Daemon {
	log := deps.Logger
	if log == nil {
		log = slog.Default()
	}
	dedupe := deps.DedupeWindow
	if dedupe == 0 {
		dedupe = 250 * time.Millisecond
	}
	return &Daemon{
		deps:      deps,
		log:       log,
		dedupe:    dedupe,
		jobs:      make(chan job, jobQueueSize),
		active:    make(map[core.Chord]port.Registration),
		failed:    make(map[core.Chord]string),
		lastFired: make(map[core.Chord]time.Time),
	}
}

// Start loads the config and installs every binding. Individual registration
// failures (a chord owned by another app, a reserved system shortcut) are
// logged, recorded in Status, and skipped: one bad binding must not disable the
// whole tool.
func (d *Daemon) Start(ctx context.Context) error {
	cfg, err := d.deps.Store.Load(ctx)
	if err != nil {
		return err
	}

	d.mu.Lock()
	if d.started {
		d.mu.Unlock()
		return errors.New("daemon already started")
	}
	d.started = true
	d.startedAt = time.Now()
	d.cfg = cfg
	d.workerCtx, d.cancel = context.WithCancel(ctx)
	d.mu.Unlock()

	for i := 0; i < workerCount; i++ {
		d.wg.Add(1)
		go d.worker()
	}

	failures := 0
	for _, b := range cfg.Bindings {
		if err := d.registerBinding(b.Chord); err != nil {
			failures++
			d.recordFailure(b.Chord, err)
			d.log.Error("cannot register hotkey", "hotkey", b.Chord.String(), "err", err)
		}
	}
	d.log.Info("daemon started",
		"config", d.deps.Store.Path(),
		"bindings", len(cfg.Bindings),
		"registered", len(cfg.Bindings)-failures,
		"failed", failures,
		"version", d.deps.Version,
	)

	if cfg.Options.ReloadOnChange && d.deps.Watcher != nil {
		d.startWatcher(ctx)
	}
	return nil
}

func (d *Daemon) startWatcher(ctx context.Context) {
	watchCtx, cancel := context.WithCancel(ctx)
	d.mu.Lock()
	d.watchCancel = cancel
	d.mu.Unlock()

	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		err := d.deps.Watcher.Watch(watchCtx, func() {
			if err := d.Reload(context.Background()); err != nil {
				d.log.Error("config reload rejected", "err", err)
				return
			}
			d.log.Info("config reloaded")
		})
		if err != nil && watchCtx.Err() == nil {
			d.log.Error("config watcher stopped", "err", err)
		}
	}()
}

// Reload applies a new config. Registration failures are per-binding: a chord
// macOS refuses is recorded in Status and the remaining bindings still apply.
// Only a config that fails to load or validate leaves the previous bindings
// untouched.
func (d *Daemon) Reload(ctx context.Context) error {
	cfg, err := d.deps.Store.Load(ctx)
	if err != nil {
		return err
	}

	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return errors.New("daemon closed")
	}

	added, failed := 0, 0
	for _, b := range cfg.Bindings {
		if _, exists := d.active[b.Chord]; exists {
			continue
		}
		if err := d.registerLocked(b.Chord); err != nil {
			d.failed[b.Chord] = err.Error()
			failed++
			d.log.Warn("cannot register hotkey", "hotkey", b.Chord.String(), "err", err)
			continue
		}
		delete(d.failed, b.Chord)
		added++
	}

	removed := 0
	for ch := range d.active {
		if _, keep := cfg.BindingByChord(ch); !keep {
			if err := d.active[ch].Close(); err != nil {
				d.log.Warn("unregister failed", "hotkey", ch.String(), "err", err)
			}
			delete(d.active, ch)
			removed++
		}
	}
	for ch := range d.failed {
		if _, keep := cfg.BindingByChord(ch); !keep {
			delete(d.failed, ch)
		}
	}

	d.cfg = cfg
	d.log.Info("bindings updated",
		"added", added,
		"removed", removed,
		"failed", failed,
		"total", len(cfg.Bindings),
	)
	return nil
}

// registerBinding registers outside the lock; used during Start.
func (d *Daemon) registerBinding(ch core.Chord) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.registerLocked(ch)
}

func (d *Daemon) registerLocked(ch core.Chord) error {
	chord := ch
	reg, err := d.deps.Registrar.Register(chord, func() { d.handle(chord) })
	if err != nil {
		return err
	}
	d.active[chord] = reg
	return nil
}

func (d *Daemon) recordFailure(ch core.Chord, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.failed[ch] = err.Error()
}

// handle runs on the registrar's worker goroutine. It must not block: the
// launch itself happens on the daemon workers.
func (d *Daemon) handle(chord core.Chord) {
	d.mu.Lock()
	if d.closed || d.paused {
		d.mu.Unlock()
		return
	}
	binding, ok := d.cfg.BindingByChord(chord)
	if !ok {
		d.mu.Unlock()
		return
	}
	now := time.Now()
	if last, seen := d.lastFired[chord]; seen && now.Sub(last) < d.dedupe {
		d.mu.Unlock()
		return
	}
	d.lastFired[chord] = now
	timeout := d.cfg.Options.LaunchTimeout
	d.mu.Unlock()

	select {
	case d.jobs <- job{chord: chord, target: binding.Target, timeout: timeout}:
	default:
		d.log.Warn("launch queue full, dropping press", "hotkey", chord.String())
	}
}

func (d *Daemon) worker() {
	defer d.wg.Done()
	for {
		select {
		case <-d.workerCtx.Done():
			return
		case j := <-d.jobs:
			d.launch(j)
		}
	}
}

func (d *Daemon) launch(j job) {
	ctx, cancel := context.WithTimeout(d.workerCtx, j.timeout)
	defer cancel()

	if err := d.deps.Launcher.Launch(ctx, j.target); err != nil {
		d.log.Error("launch failed", "hotkey", j.chord.String(), "target", j.target.String(), "err", err)
		return
	}
	d.log.Info("launched", "hotkey", j.chord.String(), "target", j.target.String())

	if d.deps.Notifier != nil && d.feedbackEnabled() {
		if err := d.deps.Notifier.Play(); err != nil {
			d.log.Debug("feedback failed", "err", err)
		}
	}
}

func (d *Daemon) feedbackEnabled() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.cfg.Options.Feedback == core.FeedbackSound
}

// Status implements port.Controller. It is a consistent snapshot: the daemon
// lock is held for the whole traversal.
func (d *Daemon) Status(ctx context.Context) (port.Status, error) {
	if err := ctx.Err(); err != nil {
		return port.Status{}, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()

	st := port.Status{
		PID:        os.Getpid(),
		Version:    d.deps.Version,
		ConfigPath: d.deps.Store.Path(),
		Paused:     d.paused,
		StartedAt:  d.startedAt,
	}
	if !d.startedAt.IsZero() {
		st.UptimeSec = int64(time.Since(d.startedAt).Seconds())
	}
	for _, b := range d.cfg.Bindings {
		_, registered := d.active[b.Chord]
		st.Bindings = append(st.Bindings, port.BindingStatus{
			Hotkey:     b.Chord.String(),
			Target:     b.Target.String(),
			Registered: registered,
			Error:      d.failed[b.Chord],
		})
	}
	return st, nil
}

// SetPaused implements port.Controller. While paused, presses are ignored;
// the TUI uses this so editing a hotkey cannot launch the app it is bound to.
func (d *Daemon) SetPaused(ctx context.Context, paused bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	d.mu.Lock()
	changed := d.paused != paused
	d.paused = paused
	d.mu.Unlock()
	if changed {
		d.log.Info("pause state changed", "paused", paused)
	}
	return nil
}

// Close unregisters everything and stops workers and the watcher. It is safe
// to call more than once and from any goroutine.
func (d *Daemon) Close() error {
	d.closeOnce.Do(func() {
		d.mu.Lock()
		d.closed = true
		cancelWatch := d.watchCancel
		regs := make([]port.Registration, 0, len(d.active))
		for _, r := range d.active {
			regs = append(regs, r)
		}
		d.active = map[core.Chord]port.Registration{}
		cancelWorkers := d.cancel
		d.mu.Unlock()

		for _, r := range regs {
			_ = r.Close()
		}
		if cancelWatch != nil {
			cancelWatch()
		}
		if cancelWorkers != nil {
			cancelWorkers()
		}
		d.wg.Wait()
	})
	return nil
}

// Config returns a snapshot of the active configuration.
func (d *Daemon) Config() core.Config {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.cfg
}

var _ port.Controller = (*Daemon)(nil)

func (d *Daemon) String() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return fmt.Sprintf("kuku daemon (pid %d, %d bindings)", os.Getpid(), len(d.cfg.Bindings))
}
