package mcpserver

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/yu-fukunaga/app-store-connect-toolkit/internal/ascapi"
)

type handlerTransport struct{ h http.HandlerFunc }

func (ht handlerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	ht.h(rec, r)
	return rec.Result(), nil
}

// fakeASC returns a client that signs with a throwaway key and sends its
// requests to handler instead of Apple.
func fakeASC(t *testing.T, handler http.HandlerFunc) *ascapi.Client {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	c := ascapi.New(ascapi.NewTokenSource(func(context.Context) (ascapi.Credentials, error) {
		return ascapi.Credentials{KeyID: "KEY", IssuerID: "issuer", PrivateKey: append([]byte(nil), pemBytes...)}, nil
	}, nil))
	c.BaseURL = "https://asc.test"
	c.HTTP = &http.Client{Transport: handlerTransport{handler}}
	return c
}

func callTool(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestReadToolsWithoutConfig(t *testing.T) {
	cs := connectWith(t, Config{Version: "test", ASCUnavailable: errors.New("credentials not configured")})
	calls := map[string]map[string]any{
		"list_apps":                  {},
		"list_builds":                {"app_id": "1"},
		"list_xcode_cloud_runs":      {"app_id": "1"},
		"get_xcode_cloud_run":        {"run_id": "r"},
		"list_customer_reviews":      {"app_id": "1"},
		"list_xcode_cloud_workflows": {"app_id": "1"},
		"list_app_store_versions":    {"app_id": "1"},
		"list_review_submissions":    {"app_id": "1"},
		"list_beta_groups":           {"app_id": "1"},
		"list_testflight_feedback":   {"app_id": "1"},
		"get_testflight_crash_log":   {"report_id": "c"},
		"get_xcode_cloud_logs":       {"action_id": "a"},
	}
	for name, args := range calls {
		res := callTool(t, cs, name, args)
		if !res.IsError || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "credentials not configured") {
			t.Errorf("%s: want the configuration error, got %+v", name, res.Content)
		}
	}
}

func TestListAppsTool(t *testing.T) {
	asc := fakeASC(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/apps" || r.URL.Query().Get("limit") != "5" {
			t.Errorf("request %s", r.URL)
		}
		_, _ = w.Write([]byte(`{"data":[{"type":"apps","id":"111","attributes":{"name":"Alpha","bundleId":"com.example.alpha"}}],"links":{}}`))
	})
	res := callTool(t, connectWith(t, Config{Version: "test", ASC: asc}), "list_apps", map[string]any{"limit": 5})
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
	raw, _ := json.Marshal(res.StructuredContent)
	var out ListAppsOutput
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Apps) != 1 || out.Apps[0].BundleID != "com.example.alpha" || out.More {
		t.Fatalf("out = %+v", out)
	}
}

func TestReadToolReportsBadInput(t *testing.T) {
	asc := fakeASC(t, func(http.ResponseWriter, *http.Request) {
		t.Error("no request expected")
	})
	cs := connectWith(t, Config{Version: "test", ASC: asc})
	if res := callTool(t, cs, "list_builds", map[string]any{"app_id": "../v1/users"}); !res.IsError {
		t.Fatal("a bad app ID was accepted")
	}
	if res := callTool(t, cs, "list_apps", map[string]any{"limit": 500}); !res.IsError {
		t.Fatal("a limit over 200 was accepted")
	}
	if res := callTool(t, cs, "list_xcode_cloud_runs", map[string]any{}); !res.IsError {
		t.Fatal("list_xcode_cloud_runs ran with neither app_id nor workflow_id")
	}
}

func TestListRunsByWorkflow(t *testing.T) {
	asc := fakeASC(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/ciWorkflows/wf-1/buildRuns" {
			t.Errorf("request %s", r.URL)
		}
		_, _ = w.Write([]byte(`{"data":[{"type":"ciBuildRuns","id":"run-1","attributes":{"number":9}}],"links":{}}`))
	})
	res := callTool(t, connectWith(t, Config{Version: "test", ASC: asc}), "list_xcode_cloud_runs", map[string]any{"workflow_id": "wf-1"})
	if res.IsError {
		t.Fatalf("tool error: %+v", res.Content)
	}
	raw, _ := json.Marshal(res.StructuredContent)
	var out ListBuildRunsOutput
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Runs) != 1 || out.Runs[0].Number != 9 {
		t.Fatalf("out = %+v", out)
	}
}
