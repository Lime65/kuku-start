//go:build windows

// Package windows registers global hotkeys with RegisterHotKey.
//
// Registrations are bound to a message-only window rather than to the calling
// thread, so hotkeys added by a config reload (which runs on a watcher
// goroutine) are still delivered to the main message loop.
//
//nolint:gosec // FFI boundary: unsafe pointers and WPARAM/OSStatus narrowing are required here.
package windows

import (
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/Lime65/kuku-start/internal/core"
	"github.com/Lime65/kuku-start/internal/port"
)

const (
	wmHotKey = 0x0312
	wmQuit   = 0x0012

	modAlt      = 0x0001
	modControl  = 0x0002
	modShift    = 0x0004
	modWin      = 0x0008
	modNoRepeat = 0x4000

	errHotkeyAlreadyRegistered = syscall.Errno(1409)

	hWndMessage = ^uintptr(2) // (HWND)-3, message-only window
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procRegisterHotKey     = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey   = user32.NewProc("UnregisterHotKey")
	procGetMessage         = user32.NewProc("GetMessageW")
	procDispatchMessage    = user32.NewProc("DispatchMessageW")
	procPostThreadMessage  = user32.NewProc("PostThreadMessageW")
	procRegisterClassEx    = user32.NewProc("RegisterClassExW")
	procCreateWindowEx     = user32.NewProc("CreateWindowExW")
	procDefWindowProc      = user32.NewProc("DefWindowProcW")
	procGetCurrentThreadID = kernel32.NewProc("GetCurrentThreadId")
	procGetModuleHandle    = kernel32.NewProc("GetModuleHandleW")
)

var (
	// ErrConflict means another process owns the chord.
	ErrConflict = errors.New("hotkey is already registered by another application")
	// ErrClosed means the registrar was closed.
	ErrClosed = errors.New("hotkey registrar is closed")
)

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      struct{ x, y int32 }
	private uint32
}

// Registrar owns the message window and every registered hotkey.
type Registrar struct {
	log *slog.Logger

	hwnd      uintptr
	threadID  uint32
	callback  uintptr
	className *uint16
	queue     chan func()
	quit      chan struct{}
	closeOnce sync.Once
	closed    atomic.Bool

	mu     sync.RWMutex
	byID   map[uint32]func()
	nextID uint32
}

var current atomic.Pointer[Registrar]

// New creates the registrar and its message-only window. Must be called from
// the thread that will later run RunMainLoop.
func New(log *slog.Logger) (*Registrar, error) {
	if log == nil {
		log = slog.Default()
	}
	r := &Registrar{
		log:   log,
		queue: make(chan func(), 64),
		quit:  make(chan struct{}),
		byID:  make(map[uint32]func()),
	}
	threadID, _, _ := procGetCurrentThreadID.Call()
	r.threadID = uint32(threadID)

	r.callback = windows.NewCallback(r.wndProc)
	if err := r.createMessageWindow(); err != nil {
		return nil, err
	}
	current.Store(r)
	go r.runQueue()
	return r, nil
}

func (r *Registrar) createMessageWindow() error {
	className, err := windows.UTF16PtrFromString("kuku-start-hotkey")
	if err != nil {
		return err
	}
	r.className = className

	hInstance, _, _ := procGetModuleHandle.Call(0)
	class := wndClassEx{
		cbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		lpfnWndProc:   r.callback,
		hInstance:     hInstance,
		lpszClassName: className,
	}
	atom, _, callErr := procRegisterClassEx.Call(uintptr(unsafe.Pointer(&class)))
	if atom == 0 {
		return fmt.Errorf("RegisterClassExW: %v", callErr)
	}

	hwnd, _, callErr := procCreateWindowEx.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		0, 0, 0, 0, 0, 0,
		hWndMessage,
		0, hInstance, 0,
	)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW: %v", callErr)
	}
	r.hwnd = hwnd
	return nil
}

// wndProc runs on the message loop thread for every window message.
func (r *Registrar) wndProc(hwnd, msg, wparam, lparam uintptr) uintptr {
	if msg == wmHotKey {
		r.dispatch(uint32(wparam))
		return 0
	}
	ret, _, _ := procDefWindowProc.Call(hwnd, msg, wparam, lparam)
	return ret
}

// Register installs chord. It is safe to call from any goroutine.
func (r *Registrar) Register(chord core.Chord, fire func()) (port.Registration, error) {
	if fire == nil {
		return nil, errors.New("nil hotkey callback")
	}
	if r.closed.Load() {
		return nil, ErrClosed
	}
	vk, ok := virtualKey(chord.Key)
	if !ok {
		return nil, fmt.Errorf("no Windows virtual key for %q", chord.Key)
	}

	r.mu.Lock()
	r.nextID++
	id := r.nextID
	r.mu.Unlock()

	okFlag, _, callErr := procRegisterHotKey.Call(
		r.hwnd,
		uintptr(id),
		uintptr(winModifiers(chord.Mods)|modNoRepeat),
		uintptr(vk),
	)
	if okFlag == 0 {
		if errors.Is(callErr, errHotkeyAlreadyRegistered) {
			return nil, fmt.Errorf("%w: %s", ErrConflict, chord)
		}
		return nil, fmt.Errorf("RegisterHotKey(%s): %v", chord, callErr)
	}

	r.mu.Lock()
	r.byID[id] = fire
	r.mu.Unlock()
	return &registration{r: r, id: id}, nil
}

// Close unregisters everything and stops the dispatcher.
func (r *Registrar) Close() error {
	r.closeOnce.Do(func() {
		r.closed.Store(true)
		r.mu.Lock()
		for id := range r.byID {
			_, _, _ = procUnregisterHotKey.Call(r.hwnd, uintptr(id))
		}
		r.byID = make(map[uint32]func())
		r.mu.Unlock()
		close(r.quit)
	})
	return nil
}

func (r *Registrar) dispatch(id uint32) {
	r.mu.RLock()
	fire := r.byID[id]
	r.mu.RUnlock()
	if fire == nil {
		return
	}
	select {
	case r.queue <- fire:
	default:
		r.log.Warn("hotkey queue full, dropping press")
	}
}

func (r *Registrar) runQueue() {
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

// RunMainLoop pumps Windows messages until StopMainLoop or WM_QUIT.
func RunMainLoop() error {
	r := current.Load()
	if r == nil {
		return errors.New("hotkey registrar is not initialized")
	}
	for {
		var m winMsg
		ret, _, callErr := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) == -1 {
			return fmt.Errorf("GetMessageW: %v", callErr)
		}
		if ret == 0 {
			return nil
		}
		_, _, _ = procDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// StopMainLoop asks the message loop to exit.
func StopMainLoop() {
	r := current.Load()
	if r == nil || r.threadID == 0 {
		return
	}
	_, _, _ = procPostThreadMessage.Call(uintptr(r.threadID), wmQuit, 0, 0)
}

type registration struct {
	r  *Registrar
	id uint32
}

func (g *registration) Close() error {
	g.r.mu.Lock()
	defer g.r.mu.Unlock()
	if _, ok := g.r.byID[g.id]; !ok {
		return nil
	}
	_, _, _ = procUnregisterHotKey.Call(g.r.hwnd, uintptr(g.id))
	delete(g.r.byID, g.id)
	return nil
}
