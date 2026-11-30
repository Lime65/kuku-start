package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/Lime65/kuku-start/internal/port"
)

// requestTimeout bounds a single command; launches are not part of the control
// path, so nothing here should ever be slow.
const requestTimeout = 3 * time.Second

// Server exposes a port.Controller on a Unix socket.
type Server struct {
	path string
	ctrl port.Controller
	log  *slog.Logger

	mu        sync.Mutex
	ln        net.Listener
	closeOnce sync.Once
}

// NewServer builds a server for the given socket path.
func NewServer(path string, ctrl port.Controller, log *slog.Logger) *Server {
	if log == nil {
		log = slog.Default()
	}
	return &Server{path: path, ctrl: ctrl, log: log}
}

// Serve listens and handles connections until ctx is cancelled. Only one
// request/response happens per connection.
func (s *Server) Serve(ctx context.Context) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return fmt.Errorf("create control dir: %w", err)
	}
	if err := removeStaleSocket(s.path); err != nil {
		return err
	}

	ln, err := net.Listen("unix", s.path)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", s.path, err)
	}
	if err := os.Chmod(s.path, 0o600); err != nil {
		_ = ln.Close()
		_ = os.Remove(s.path)
		return fmt.Errorf("chmod socket: %w", err)
	}
	s.mu.Lock()
	s.ln = ln
	s.mu.Unlock()
	defer func() {
		_ = ln.Close()
		_ = os.Remove(s.path)
	}()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("accept: %w", err)
		}
		go s.handle(conn)
	}
}

// Close stops the listener and removes the socket. Safe to call twice.
func (s *Server) Close() error {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		ln := s.ln
		s.mu.Unlock()
		if ln != nil {
			_ = ln.Close()
		}
		_ = os.Remove(s.path)
	})
	return nil
}

func (s *Server) handle(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(requestTimeout))

	uid, err := peerUID(conn)
	if err != nil {
		s.log.Warn("control: cannot read peer credentials", "err", err)
		_ = json.NewEncoder(conn).Encode(Response{Error: "permission denied"})
		return
	}
	//nolint:gosec // a macOS UID always fits in uint32
	if uid != uint32(os.Getuid()) {
		s.log.Warn("control: rejected connection from another user", "uid", uid)
		_ = json.NewEncoder(conn).Encode(Response{Error: "permission denied"})
		return
	}

	var req request
	if err := json.NewDecoder(io.LimitReader(conn, maxMessage)).Decode(&req); err != nil {
		_ = json.NewEncoder(conn).Encode(Response{Error: "malformed request"})
		return
	}
	if err := json.NewEncoder(conn).Encode(s.dispatch(req)); err != nil {
		s.log.Debug("control: write response failed", "err", err)
	}
}

func (s *Server) dispatch(req request) Response {
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()

	switch req.Cmd {
	case CmdStatus:
		st, err := s.ctrl.Status(ctx)
		if err != nil {
			return Response{Error: err.Error()}
		}
		return Response{OK: true, Status: &st}
	case CmdReload:
		if err := s.ctrl.Reload(ctx); err != nil {
			return Response{Error: err.Error()}
		}
		return Response{OK: true}
	case CmdPause:
		if err := s.ctrl.SetPaused(ctx, true); err != nil {
			return Response{Error: err.Error()}
		}
		return Response{OK: true}
	case CmdResume:
		if err := s.ctrl.SetPaused(ctx, false); err != nil {
			return Response{Error: err.Error()}
		}
		return Response{OK: true}
	case CmdPing:
		return Response{OK: true}
	default:
		return Response{Error: fmt.Sprintf("unknown command %q", req.Cmd)}
	}
}

// removeStaleSocket removes a socket left behind by a crashed daemon, but
// refuses to steal one that something is still listening on.
func removeStaleSocket(path string) error {
	if _, err := os.Lstat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("stat control socket: %w", err)
	}
	conn, err := net.DialTimeout("unix", path, 200*time.Millisecond)
	if err == nil {
		_ = conn.Close()
		return fmt.Errorf("another process is already listening on %s", path)
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("remove stale control socket: %w", err)
	}
	return nil
}
