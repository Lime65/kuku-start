package open

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Lime65/kuku-start/internal/core"
)

type fakeRunner struct {
	mu      sync.Mutex
	calls   [][]string
	results []error
	stderr  string
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) ([]byte, []byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, append([]string{name}, args...))
	var err error
	if len(f.results) > 0 {
		err = f.results[0]
		f.results = f.results[1:]
	}
	return nil, []byte(f.stderr), err
}

func (f *fakeRunner) argv() [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([][]string(nil), f.calls...)
}

func target(t *testing.T, bundle, path, url string, args []string) core.Target {
	t.Helper()
	tg, err := core.NewTarget(bundle, path, url, args)
	if err != nil {
		t.Fatal(err)
	}
	return tg
}

func TestLaunchArgs(t *testing.T) {
	appPath := filepath.Join(t.TempDir(), "X.app")
	tests := []struct {
		name   string
		target core.Target
		want   []string
	}{
		{"bundle", target(t, "com.apple.Safari", "", "", nil), []string{openPath, "-b", "com.apple.Safari"}},
		{"bundle args", target(t, "com.google.Chrome", "", "", []string{"--incognito"}), []string{openPath, "-b", "com.google.Chrome", "--args", "--incognito"}},
		{"path", target(t, "", appPath, "", nil), []string{openPath, "-a", appPath}},
		{"url", target(t, "", "", "https://example.com/x", nil), []string{openPath, "https://example.com/x"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &fakeRunner{}
			l := NewWithRunner(r, time.Millisecond)
			if err := l.Launch(context.Background(), tt.target); err != nil {
				t.Fatal(err)
			}
			got := r.argv()
			if len(got) != 1 {
				t.Fatalf("calls = %d", len(got))
			}
			if strings.Join(got[0], "\x00") != strings.Join(tt.want, "\x00") {
				t.Fatalf("argv = %v, want %v", got[0], tt.want)
			}
		})
	}
}

func TestLaunchRetriesOnce(t *testing.T) {
	r := &fakeRunner{results: []error{errors.New("launchservices not ready"), nil}}
	l := NewWithRunner(r, time.Millisecond)
	if err := l.Launch(context.Background(), target(t, "com.apple.Safari", "", "", nil)); err != nil {
		t.Fatalf("retry did not recover: %v", err)
	}
	if got := len(r.argv()); got != 2 {
		t.Fatalf("calls = %d, want 2", got)
	}
}

func TestLaunchErrorIncludesStderr(t *testing.T) {
	r := &fakeRunner{
		results: []error{errors.New("exit status 1"), errors.New("exit status 1")},
		stderr:  "Unable to find application named 'Nope'\n",
	}
	l := NewWithRunner(r, time.Millisecond)
	err := l.Launch(context.Background(), target(t, "com.example.Nope", "", "", nil))
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "Unable to find application") {
		t.Fatalf("stderr missing from error: %v", err)
	}
	var le *Error
	if !errors.As(err, &le) {
		t.Fatalf("error type = %T", err)
	}
}

func TestLaunchStopsWhenContextCancelled(t *testing.T) {
	r := &fakeRunner{results: []error{errors.New("boom"), nil}}
	l := NewWithRunner(r, time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := l.Launch(ctx, target(t, "com.apple.Safari", "", "", nil))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if got := len(r.argv()); got != 1 {
		t.Fatalf("calls = %d, want 1 (no retry after cancel)", got)
	}
}
