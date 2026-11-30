//go:build darwin

// Package carbon registers global hotkeys through the Carbon Event Manager.
//
// Why Carbon and not CGEventTap: RegisterEventHotKey needs no Accessibility or
// Input Monitoring permission, which keeps the tool zero-authorisation. The
// trade-off is that only modifier+key chords can be registered (no bare keys,
// no sequences); that is exactly the product's requirement.
//
// Threading: InstallEventHandler and RegisterEventHotKey are called from the
// main thread (the CLI locks the main goroutine to it). Events are delivered by
// RunApplicationEventLoop, which must also run on the main thread. The Carbon
// callback does O(1) work and hands the user callback to a worker goroutine, so
// a slow launch can never stall the event loop.
//
//nolint:gosec // FFI boundary: unsafe.Pointer and OSStatus narrowing are required here.
package carbon

import (
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/Lime65/kuku-start/internal/core"
	"github.com/Lime65/kuku-start/internal/port"
)

const (
	kEventClassKeyboard     = 0x6B657962 // 'keyb'
	kEventHotKeyPressed     = 5
	kEventParamDirectObject = 0x2D2D2D2D // '----'
	typeEventHotKeyID       = 0x686B6964 // 'hkid'
	hotkeySignature         = 0x6B756B75 // 'kuku'

	// eventHotKeyExistsErr is returned when an exclusive registration collides.
	// We register non-exclusively, so in practice this only shows up when
	// another tool did the opposite; it is still worth a precise message.
	eventHotKeyExistsErr  = -9878
	eventHotKeyInvalidErr = -9879
)

var (
	// ErrConflict means another process owns the chord exclusively.
	ErrConflict = errors.New("hotkey is registered exclusively by another application")
	// ErrClosed means the registrar was closed.
	ErrClosed   = errors.New("hotkey registrar is closed")
	errNoTarget = errors.New("no Carbon application event target (is this a graphical session?)")
)

// Carbon framework symbols, resolved once per process.
type api struct {
	registerEventHotKey     uintptr
	unregisterEventHotKey   uintptr
	getApplicationTarget    uintptr
	installEventHandler     uintptr
	getEventParameter       uintptr
	runApplicationEventLoop uintptr
}

var shared struct {
	once sync.Once
	api  *api
	err  error
}

func loadAPI() (*api, error) {
	shared.once.Do(func() {
		handle, err := purego.Dlopen(
			"/System/Library/Frameworks/Carbon.framework/Carbon",
			purego.RTLD_LAZY|purego.RTLD_GLOBAL,
		)
		if err != nil {
			shared.err = fmt.Errorf("load Carbon framework: %w", err)
			return
		}
		a := &api{}
		symbols := []struct {
			name string
			dst  *uintptr
		}{
			{"RegisterEventHotKey", &a.registerEventHotKey},
			{"UnregisterEventHotKey", &a.unregisterEventHotKey},
			{"GetApplicationEventTarget", &a.getApplicationTarget},
			{"InstallEventHandler", &a.installEventHandler},
			{"GetEventParameter", &a.getEventParameter},
			// Not declared for 64-bit in the SDK headers, but the symbol exists
			// in HIToolbox and is the only loop that dispatches Carbon hotkey
			// events (CFRunLoopRun does not; verified empirically).
			{"RunApplicationEventLoop", &a.runApplicationEventLoop},
		}
		for _, s := range symbols {
			sym, err := purego.Dlsym(handle, s.name)
			if err != nil {
				shared.err = fmt.Errorf("resolve Carbon symbol %s: %w", s.name, err)
				return
			}
			*s.dst = sym
		}
		shared.api = a
	})
	return shared.api, shared.err
}

// RunMainLoop blocks the calling thread (which must be the main thread)
// dispatching Carbon events forever, invoking registered hotkeys as they fire.
// It returns an error only when the framework cannot be loaded.
func RunMainLoop() error {
	a, err := loadAPI()
	if err != nil {
		return err
	}
	purego.SyscallN(a.runApplicationEventLoop)
	return nil
}

type eventTypeSpec struct {
	eventClass uint32
	eventKind  uint32
}

// hotkeyEventType must stay alive for the lifetime of the installed handler.
var hotkeyEventType = eventTypeSpec{
	eventClass: kEventClassKeyboard,
	eventKind:  kEventHotKeyPressed,
}

type entry struct {
	ref  uintptr
	fire func()
}

// Registrar owns the Carbon handler and every registered hotkey.
type Registrar struct {
	api *api
	log *slog.Logger

	callback   uintptr
	handlerRef uintptr
	queue      chan func()
	quit       chan struct{}
	closeOnce  sync.Once
	installed  bool
	closed     atomic.Bool

	mu     sync.RWMutex
	byID   map[uint32]*entry
	nextID uint32
}

// New creates a registrar. It does not touch Carbon until the first Register,
// so constructing it is cheap and cannot fail for session reasons.
func New(log *slog.Logger) (*Registrar, error) {
	a, err := loadAPI()
	if err != nil {
		return nil, err
	}
	if log == nil {
		log = slog.Default()
	}
	r := &Registrar{
		api:   a,
		log:   log,
		queue: make(chan func(), 64),
		quit:  make(chan struct{}),
		byID:  make(map[uint32]*entry),
	}
	r.callback = purego.NewCallback(r.handleEvent)
	go r.dispatch()
	return r, nil
}

// Register installs chord and returns a handle that unregisters it. fire is
// invoked on a dedicated goroutine, never on the Carbon event loop.
//
// Must be called from the main thread before RunMainLoop.
func (r *Registrar) Register(chord core.Chord, fire func()) (port.Registration, error) {
	if fire == nil {
		return nil, errors.New("nil hotkey callback")
	}
	keyCode, ok := virtualKeyCode(chord.Key)
	if !ok {
		return nil, fmt.Errorf("no macOS virtual key code for %q", chord.Key)
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed.Load() {
		return nil, ErrClosed
	}
	if !r.installed {
		if err := r.installHandler(); err != nil {
			return nil, err
		}
		r.installed = true
	}

	r.nextID++
	id := r.nextID
	// EventHotKeyID is a homogeneous 8-byte struct passed in one integer
	// register on both arm64 and amd64; packing it keeps purego (which has no
	// struct-by-value support) ABI-correct.
	packed := uintptr(uint64(hotkeySignature) | uint64(id)<<32)

	var ref uintptr
	status, _, _ := purego.SyscallN(
		r.api.registerEventHotKey,
		uintptr(keyCode),
		uintptr(carbonModifiers(chord.Mods)),
		packed,
		r.appTarget(),
		0,
		uintptr(unsafe.Pointer(&ref)),
	)
	if code := osStatus(status); code != 0 {
		switch code {
		case eventHotKeyExistsErr:
			return nil, fmt.Errorf("%w: %s", ErrConflict, chord)
		case eventHotKeyInvalidErr:
			return nil, fmt.Errorf("macOS rejected hotkey %s (invalid combination)", chord)
		default:
			return nil, fmt.Errorf("RegisterEventHotKey(%s) failed: OSStatus %d", chord, code)
		}
	}

	r.byID[id] = &entry{ref: ref, fire: fire}
	return &registration{r: r, id: id}, nil
}

// Close unregisters everything and stops the worker goroutine. It is safe to
// call more than once.
func (r *Registrar) Close() error {
	r.closeOnce.Do(func() {
		r.closed.Store(true)
		r.mu.Lock()
		for id, e := range r.byID {
			r.unregisterLocked(id, e.ref)
		}
		r.byID = make(map[uint32]*entry)
		r.mu.Unlock()
		close(r.quit)
	})
	return nil
}

func (r *Registrar) installHandler() error {
	target := r.appTarget()
	if target == 0 {
		return errNoTarget
	}
	var ref uintptr
	status, _, _ := purego.SyscallN(
		r.api.installEventHandler,
		target,
		r.callback,
		1,
		uintptr(unsafe.Pointer(&hotkeyEventType)),
		0,
		uintptr(unsafe.Pointer(&ref)),
	)
	if code := osStatus(status); code != 0 {
		return fmt.Errorf("InstallEventHandler failed: OSStatus %d", code)
	}
	r.handlerRef = ref
	return nil
}

func (r *Registrar) appTarget() uintptr {
	target, _, _ := purego.SyscallN(r.api.getApplicationTarget)
	return target
}

// handleEvent runs on the Carbon event loop (main thread). Keep it minimal.
func (r *Registrar) handleEvent(_, event, _ uintptr) uintptr {
	var id struct {
		Signature uint32
		ID        uint32
	}
	status, _, _ := purego.SyscallN(
		r.api.getEventParameter,
		event,
		uintptr(kEventParamDirectObject),
		uintptr(typeEventHotKeyID),
		0,
		unsafe.Sizeof(id),
		0,
		uintptr(unsafe.Pointer(&id)),
	)
	if code := osStatus(status); code != 0 {
		r.log.Warn("carbon: GetEventParameter failed", "osstatus", code)
		return 0
	}
	if id.Signature != hotkeySignature {
		return 0
	}

	r.mu.RLock()
	e := r.byID[id.ID]
	r.mu.RUnlock()
	if e == nil {
		return 0
	}
	select {
	case r.queue <- e.fire:
	default:
		r.log.Warn("carbon: event queue full, dropping hotkey press")
	}
	return 0
}

func (r *Registrar) dispatch() {
	for {
		select {
		case <-r.quit:
			return
		case fn := <-r.queue:
			r.invoke(fn)
		}
	}
}

func (r *Registrar) invoke(fn func()) {
	defer func() {
		if v := recover(); v != nil {
			r.log.Error("hotkey handler panicked", "panic", v)
		}
	}()
	fn()
}

func (r *Registrar) unregisterLocked(id uint32, ref uintptr) {
	if ref == 0 {
		return
	}
	status, _, _ := purego.SyscallN(r.api.unregisterEventHotKey, ref)
	if code := osStatus(status); code != 0 {
		r.log.Warn("carbon: UnregisterEventHotKey failed", "osstatus", code)
	}
	delete(r.byID, id)
}

func (r *Registrar) unregister(id uint32) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	e, ok := r.byID[id]
	if !ok {
		return nil
	}
	r.unregisterLocked(id, e.ref)
	return nil
}

type registration struct {
	r  *Registrar
	id uint32
}

func (g *registration) Close() error {
	return g.r.unregister(g.id)
}

// osStatus normalises a uintptr return into a signed 32-bit OSStatus. The upper
// half of the register is unspecified for 32-bit returns.
func osStatus(v uintptr) int32 { return int32(uint32(v)) }
