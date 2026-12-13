package mcpserver

import (
	"context"
	"errors"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// AuthStatusOutput is the structured result of the auth_status tool.
type AuthStatusOutput struct {
	KeyID       string `json:"key_id" jsonschema:"ID of the App Store Connect API key that signed the request"`
	AppsVisible int    `json:"apps_visible" jsonschema:"number of apps this key can see"`
}

// addAuthStatus registers auth_status. No credentials are read until the
// tool is called.
func addAuthStatus(s *mcp.Server, cfg Config) {
	mcp.AddTool(s, &mcp.Tool{
		Name:        "auth_status",
		Description: "Check that the App Store Connect API key works by making one read-only request, and report how many apps it can see.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, AuthStatusOutput, error) {
		if cfg.ASC == nil {
			if cfg.ASCUnavailable != nil {
				return nil, AuthStatusOutput{}, cfg.ASCUnavailable
			}
			return nil, AuthStatusOutput{}, errors.New("the App Store Connect API is not configured")
		}
		st, err := cfg.ASC.CheckAuth(ctx)
		if err != nil {
			return nil, AuthStatusOutput{}, err
		}
		return nil, AuthStatusOutput{KeyID: st.KeyID, AppsVisible: st.AppsVisible}, nil
	})
}
