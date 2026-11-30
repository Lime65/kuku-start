// Package control implements the local control channel: a Unix domain socket
// speaking one JSON request per connection. It is how `kuku status`, `kuku
// reload`, pause/resume and the TUI talk to a running daemon without signals.
package control

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"time"

	"golang.org/x/sys/unix"

	"github.com/Lime65/kuku-start/internal/port"
)

// Commands accepted by the server.
const (
	CmdStatus = "status"
	CmdReload = "reload"
	CmdPause  = "pause"
	CmdResume = "resume"
	CmdPing   = "ping"
)

// ErrNotRunning means nothing is listening on the socket.
var ErrNotRunning = errors.New("daemon is not running")

// Call sends one command and returns the response. A transport failure or an
// `ok:false` reply is returned as an error; the response is still returned so
// callers can inspect a partial status if present.
func Call(ctx context.Context, socketPath, cmd string) (Response, error) {
	dialer := net.Dialer{Timeout: 2 * time.Second}
	conn, err := dialer.DialContext(ctx, "unix", socketPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, unix.ECONNREFUSED) {
			return Response{}, fmt.Errorf("%w (%s)", ErrNotRunning, socketPath)
		}
		return Response{}, fmt.Errorf("connect to daemon: %w", err)
	}
	defer func() { _ = conn.Close() }()

	deadline := time.Now().Add(3 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = conn.SetDeadline(deadline)

	if err := json.NewEncoder(conn).Encode(request{Cmd: cmd}); err != nil {
		return Response{}, fmt.Errorf("send %s: %w", cmd, err)
	}
	var resp Response
	if err := json.NewDecoder(io.LimitReader(conn, maxMessage)).Decode(&resp); err != nil {
		return Response{}, fmt.Errorf("read response: %w", err)
	}
	if !resp.OK {
		msg := resp.Error
		if msg == "" {
			msg = "daemon returned an error"
		}
		return resp, errors.New(msg)
	}
	return resp, nil
}

// Status asks the daemon for a snapshot.
func Status(ctx context.Context, socketPath string) (port.Status, error) {
	resp, err := Call(ctx, socketPath, CmdStatus)
	if err != nil {
		return port.Status{}, err
	}
	if resp.Status == nil {
		return port.Status{}, errors.New("daemon returned no status")
	}
	return *resp.Status, nil
}

// Reload asks the daemon to re-read the config.
func Reload(ctx context.Context, socketPath string) error {
	_, err := Call(ctx, socketPath, CmdReload)
	return err
}

// SetPaused pauses or resumes dispatch.
func SetPaused(ctx context.Context, socketPath string, paused bool) error {
	cmd := CmdResume
	if paused {
		cmd = CmdPause
	}
	_, err := Call(ctx, socketPath, cmd)
	return err
}
