//go:build !darwin

package control

import (
	"net"
	"os"
)

// peerUID has no portable equivalent outside macOS; the socket already lives
// in a 0700 directory, so treat the current user as the peer.
func peerUID(net.Conn) (uint32, error) {
	//nolint:gosec // a Unix UID always fits in uint32
	return uint32(os.Getuid()), nil
}
