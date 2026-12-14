// Command asc is both a CLI and an MCP server:
//
//	asc echo [--upper] <text>   run the sample logic from the terminal
//	asc mcp                     serve MCP over stdio (started by Claude)
//	asc mcp --dev               the same, restarting on each new install
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"syscall"

	"github.com/yu-fukunaga/app-store-connect-toolkit/internal/echo"
	"github.com/yu-fukunaga/app-store-connect-toolkit/internal/mcpserver"
)

// version comes from the build, so the Git tag is the only place it is set:
// v0.2.0 for `go install …/cmd/asc@v0.2.0` or a build of that tagged commit,
// a pseudo-version such as v0.2.1-0.20261213…-abcdef123456 for a later
// commit (+dirty with uncommitted changes).
var version = buildVersion()

func buildVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" {
		return "(devel)"
	}
	return info.Main.Version
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "asc:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		usage(stderr)
		return errors.New("missing command")
	}
	switch args[0] {
	case "echo":
		return runEcho(args[1:], stdout)
	case "mcp":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
		dev := fs.Bool("dev", false, "restart the server whenever the asc binary is reinstalled")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if fs.NArg() > 0 {
			return fmt.Errorf("mcp: unexpected argument %q (flags start with -, as in --dev)", fs.Arg(0))
		}
		if *dev {
			return runDevProxy(ctx, stdout, stderr)
		}
		return mcpserver.Serve(ctx, mcpConfig(version, os.Getenv(envOpItemID)))
	case "version":
		_, _ = fmt.Fprintln(stdout, version)
		return nil
	case "-h", "--help", "help":
		usage(stdout)
		return nil
	default:
		usage(stderr)
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func runEcho(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("echo", flag.ContinueOnError)
	upper := fs.Bool("upper", false, "convert to upper case")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return errors.New("echo: text is required")
	}
	_, _ = fmt.Fprintln(stdout, echo.Echo(strings.Join(fs.Args(), " "), *upper))
	return nil
}

func usage(w io.Writer) {
	_, _ = fmt.Fprint(w, `usage: asc <command>

commands:
  echo [--upper] <text>   print the text (sample command)
  mcp [--dev]             run as an MCP server over stdio; --dev restarts it
                          whenever asc is reinstalled (make install)
  version                 print the version
`)
}
