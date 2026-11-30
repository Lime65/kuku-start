// Command kuku is the CLI and daemon entry point.
//
// main locks the goroutine to the main OS thread before anything else: Carbon
// hotkeys are delivered by RunApplicationEventLoop, which must run there.
package main

import (
	"os"
	"runtime"

	"github.com/Lime65/kuku-start/internal/cli"
)

func main() {
	runtime.LockOSThread()
	os.Exit(cli.Execute())
}
