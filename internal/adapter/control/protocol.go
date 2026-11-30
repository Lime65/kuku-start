package control

import "github.com/Lime65/kuku-start/internal/port"

// maxMessage bounds both directions; a request is one small JSON object.
const maxMessage = 64 << 10

type request struct {
	Cmd string `json:"cmd"`
}

// Response is the single reply to a request.
type Response struct {
	OK     bool         `json:"ok"`
	Error  string       `json:"error,omitempty"`
	Status *port.Status `json:"status,omitempty"`
}
