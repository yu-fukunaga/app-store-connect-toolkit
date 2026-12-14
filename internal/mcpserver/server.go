// Package mcpserver exposes the toolkit's functionality as an MCP server.
package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/yu-fukunaga/app-store-connect-toolkit/internal/ascapi"
	"github.com/yu-fukunaga/app-store-connect-toolkit/internal/echo"
)

// EchoInput is the argument object of the echo tool. The SDK derives the
// tool's JSON Schema from this type: `json` gives the property name,
// `jsonschema` the description Claude reads, and `omitempty` marks it optional.
type EchoInput struct {
	Text  string `json:"text" jsonschema:"the text to echo back"`
	Upper bool   `json:"upper,omitempty" jsonschema:"convert the text to upper case"`
}

// EchoOutput is the structured result of the echo tool.
type EchoOutput struct {
	Text string `json:"text" jsonschema:"the echoed text"`
}

// Config is what the server is built from. The caller (cmd/asc) decides how
// the API client gets its credentials; this package never reads the
// environment or knows where keys are kept.
type Config struct {
	Version string
	// ASC is the App Store Connect client, or nil when it is not configured.
	ASC *ascapi.Client
	// ASCUnavailable says why ASC is nil. Tools that need the API return it,
	// so the server still starts and the other tools keep working.
	ASCUnavailable error
}

// New builds the MCP server with all tools registered.
func New(cfg Config) *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{
		Name:        "asc",
		Title:       "App Store Connect",
		Description: "Read App Store Connect and Xcode Cloud data.",
		Version:     cfg.Version,
	}, nil)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "echo",
		Description: "Return the given text unchanged (optionally upper-cased). A sample tool for checking the MCP connection.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(_ context.Context, _ *mcp.CallToolRequest, in EchoInput) (*mcp.CallToolResult, EchoOutput, error) {
		return nil, EchoOutput{Text: echo.Echo(in.Text, in.Upper)}, nil
	})

	addAuthStatus(s, cfg)
	addReadTools(s, cfg)

	return s
}

// Serve runs the server over stdio until the client disconnects or ctx ends.
// stdout carries the protocol, so never print anything else to it.
func Serve(ctx context.Context, cfg Config) error {
	return New(cfg).Run(ctx, &mcp.StdioTransport{})
}
