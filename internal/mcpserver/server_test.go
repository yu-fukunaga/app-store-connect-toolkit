package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// connect wires a real MCP client to the server over in-memory pipes, so the
// test exercises the same JSON-RPC path Claude uses.
func connect(t *testing.T) *mcp.ClientSession {
	t.Helper()
	return connectWith(t, Config{Version: "test"})
}

// connectWith is connect with a chosen Config.
func connectWith(t *testing.T, cfg Config) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	serverT, clientT := mcp.NewInMemoryTransports()

	ss, err := New(cfg).Connect(ctx, serverT, nil)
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
	if names := toolNames(res.Tools); names != "auth_status,echo,get_testflight_crash_log,get_xcode_cloud_logs,get_xcode_cloud_run,list_app_store_versions,list_apps,list_beta_groups,list_builds,list_customer_reviews,list_review_submissions,list_testflight_feedback,list_xcode_cloud_runs,list_xcode_cloud_workflows" {
		t.Fatalf("tools = %s", names)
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

// toolNames lists the tool names, sorted, joined with commas.
func toolNames(tools []*mcp.Tool) string {
	names := make([]string, 0, len(tools))
	for _, tool := range tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	return strings.Join(names, ",")
}

func TestAuthStatusWithoutConfig(t *testing.T) {
	cfg := Config{Version: "test", ASCUnavailable: errors.New("credentials not configured")}
	res, err := connectWith(t, cfg).CallTool(context.Background(), &mcp.CallToolParams{Name: "auth_status"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError {
		t.Fatal("want a tool error when the API is not configured")
	}
	text := res.Content[0].(*mcp.TextContent).Text
	if !strings.Contains(text, "credentials not configured") {
		t.Fatalf("the reason was not passed on: %q", text)
	}
}
