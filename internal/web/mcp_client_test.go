package web

import (
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
)

// mcpClient connects the SDK's client to srv, which must need no login.
func mcpClient(t *testing.T, srv *Server) *mcp.ClientSession {
	t.Helper()
	web := httptest.NewServer(srv)
	t.Cleanup(web.Close)
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: web.URL + mcpPath}, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// callTool decodes the answer of a tool into out. For a tool error it returns the text instead.
func callTool(t *testing.T, session *mcp.ClientSession, name string, args map[string]any, out any) (toolError string) {
	t.Helper()
	res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	require.NoError(t, err)
	require.NotEmpty(t, res.Content)
	text, ok := res.Content[0].(*mcp.TextContent)
	require.True(t, ok)
	if res.IsError {
		return text.Text
	}
	require.NoError(t, json.Unmarshal([]byte(text.Text), out))
	return ""
}
