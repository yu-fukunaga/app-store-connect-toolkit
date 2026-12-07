package mcpserver

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// connect wires a real MCP client to the server over in-memory pipes, so the
// test exercises the same JSON-RPC path Claude uses.
func connect(t *testing.T) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	serverT, clientT := mcp.NewInMemoryTransports()

	ss, err := New("test").Connect(ctx, serverT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ss.Close() })

	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func TestServerInfo(t *testing.T) {
	info := connect(t).InitializeResult().ServerInfo
	if info.Title != "App Store Connect" {
		t.Fatalf("title = %q", info.Title)
	}
}

func TestListTools(t *testing.T) {
	cs := connect(t)
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Tools) != 1 || res.Tools[0].Name != "echo" {
		t.Fatalf("unexpected tools: %+v", res.Tools)
	}
}

func TestEcho(t *testing.T) {
	cs := connect(t)
	cases := []struct {
		name string
		args map[string]any
		want string
	}{
		{"plain", map[string]any{"text": "hello"}, "hello"},
		{"upper", map[string]any{"text": "hello", "upper": true}, "HELLO"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "echo", Arguments: c.args})
			if err != nil {
				t.Fatal(err)
			}
			if res.IsError {
				t.Fatalf("tool returned error: %+v", res.Content)
			}
			raw, _ := json.Marshal(res.StructuredContent)
			var out EchoOutput
			if err := json.Unmarshal(raw, &out); err != nil {
				t.Fatal(err)
			}
			if out.Text != c.want {
				t.Fatalf("got %q, want %q", out.Text, c.want)
			}
		})
	}
}

// The SDK reports invalid input as a tool error (IsError=true), not as a
// protocol error, so the model can read the message and retry.
func TestEchoRejectsMissingText(t *testing.T) {
	cs := connect(t)
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "echo", Arguments: map[string]any{}})
	if err != nil {
		t.Fatalf("expected a tool error result, got protocol error: %v", err)
	}
	if !res.IsError {
		t.Fatal("expected IsError for missing required 'text'")
	}
}
