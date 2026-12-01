//go:build !windows

package control

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Lime65/kuku-start/internal/port"
)

type fakeController struct {
	mu      sync.Mutex
	status  port.Status
	reloads int
	paused  bool
	err     error
}

func (f *fakeController) Status(context.Context) (port.Status, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status, f.err
}

func (f *fakeController) Reload(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reloads++
	return f.err
}

func (f *fakeController) SetPaused(_ context.Context, paused bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.paused = paused
	return f.err
}

func startServer(t *testing.T) (string, *fakeController) {
	t.Helper()
	dir, err := os.MkdirTemp("", "kuku-ctl-")
	if err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(dir, "run.sock")
	ctrl := &fakeController{status: port.Status{
		PID:        4242,
		Version:    "test",
		ConfigPath: "/tmp/config.toml",
		Bindings: []port.BindingStatus{
			{Hotkey: "cmd+shift+o", Target: "app:com.apple.Safari", Registered: true},
		},
	}}
	srv := NewServer(sock, ctrl, slog.New(slog.DiscardHandler))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		_ = srv.Serve(ctx)
		close(done)
	}()

	deadline := time.Now().Add(3 * time.Second)
	for {
		if _, err := os.Stat(sock); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("server did not create the socket")
		}
		time.Sleep(10 * time.Millisecond)
	}

	t.Cleanup(func() {
		cancel()
		_ = srv.Close()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("server did not stop")
		}
		_ = os.RemoveAll(dir)
	})
	return sock, ctrl
}

func TestStatusRoundTrip(t *testing.T) {
	sock, _ := startServer(t)
	st, err := Status(context.Background(), sock)
	if err != nil {
		t.Fatal(err)
	}
	if st.PID != 4242 || st.Version != "test" || len(st.Bindings) != 1 {
		t.Fatalf("status = %+v", st)
	}
	if !st.Bindings[0].Registered {
		t.Fatalf("binding = %+v", st.Bindings[0])
	}
}

func TestReloadAndPause(t *testing.T) {
	sock, ctrl := startServer(t)
	if err := Reload(context.Background(), sock); err != nil {
		t.Fatal(err)
	}
	if err := SetPaused(context.Background(), sock, true); err != nil {
		t.Fatal(err)
	}
	if err := SetPaused(context.Background(), sock, false); err != nil {
		t.Fatal(err)
	}
	ctrl.mu.Lock()
	defer ctrl.mu.Unlock()
	if ctrl.reloads != 1 {
		t.Fatalf("reloads = %d", ctrl.reloads)
	}
	if ctrl.paused {
		t.Fatal("pause/resume did not reach the controller")
	}
}

func TestUnknownCommand(t *testing.T) {
	sock, _ := startServer(t)
	_, err := Call(context.Background(), sock, "explode")
	if err == nil || !strings.Contains(err.Error(), "unknown command") {
		t.Fatalf("err = %v", err)
	}
}

func TestSocketPermissions(t *testing.T) {
	sock, _ := startServer(t)
	info, err := os.Stat(sock)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("socket mode = %o, want 600", got)
	}
}

func TestNotRunning(t *testing.T) {
	path := filepath.Join(t.TempDir(), "absent.sock")
	_, err := Call(context.Background(), path, CmdStatus)
	if !errors.Is(err, ErrNotRunning) {
		t.Fatalf("err = %v, want ErrNotRunning", err)
	}
}

func TestSecondServerRefused(t *testing.T) {
	sock, _ := startServer(t)
	if err := NewServer(sock, &fakeController{}, nil).Serve(context.Background()); err == nil {
		t.Fatal("second server on the same socket was allowed")
	}
}

func TestControllerErrorPropagates(t *testing.T) {
	sock, ctrl := startServer(t)
	ctrl.mu.Lock()
	ctrl.err = errors.New("boom")
	ctrl.mu.Unlock()
	if _, err := Status(context.Background(), sock); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v", err)
	}
}
