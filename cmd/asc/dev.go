package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"

	"github.com/yu-fukunaga/app-store-connect-toolkit/internal/devproxy"
)

// runDevProxy serves MCP through a proxy that runs `asc mcp` from the
// installed binary as a child and restarts it when that binary changes.
func runDevProxy(ctx context.Context, stdout, stderr io.Writer) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	p := &devproxy.Proxy{
		Command: func() *exec.Cmd {
			cmd := exec.CommandContext(ctx, exe, "mcp") // #nosec G204 -- our own binary
			cmd.Stderr = stderr
			return cmd
		},
		Changed: devproxy.Watch(ctx, exe, time.Second),
		In:      os.Stdin,
		Out:     stdout,
		Log: func(format string, args ...any) {
			_, _ = fmt.Fprintf(stderr, "asc mcp --dev: "+format+"\n", args...)
		},
	}
	return p.Run(ctx)
}
