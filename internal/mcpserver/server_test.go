package mcpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/imankhadiv/f9s/internal/config"
)

func TestNewServerRejectsAllowWritesForReadOnlyContext(t *testing.T) {
	cfg := &config.Config{
		CurrentContext: "prod",
		Contexts: map[string]config.Context{
			"prod": {
				URL:      "http://localhost:8081",
				ReadOnly: true,
			},
		},
	}

	srv, err := newServer(cfg, "", "test", true)
	if err == nil {
		t.Fatal("expected read-only context with --allow-writes to be rejected")
	}
	if srv != nil {
		t.Fatal("expected no server when write policy is contradictory")
	}
	for _, want := range []string{`context "prod"`, "readOnly: true", "--allow-writes"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
}

func TestNewServerWriteCapability(t *testing.T) {
	for _, tt := range []struct {
		name        string
		readOnly    bool
		allowWrites bool
		wantWrites  bool
	}{
		{name: "default is read only"},
		{name: "flag enables writes", allowWrites: true, wantWrites: true},
		{name: "context policy without flag", readOnly: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &config.Config{
				CurrentContext: "test",
				Contexts: map[string]config.Context{
					"test": {URL: "http://localhost:8081", ReadOnly: tt.readOnly},
				},
			}
			srv, err := newServer(cfg, "", "test", tt.allowWrites)
			if err != nil {
				t.Fatal(err)
			}
			got := srv.ListTools()
			for _, name := range []string{"trigger_savepoint", "stop_with_savepoint", "cancel_job"} {
				_, exists := got[name]
				if exists != tt.wantWrites {
					t.Errorf("tool %q present=%v, want %v", name, exists, tt.wantWrites)
				}
			}
			if _, exists := got["list_jobs"]; !exists {
				t.Error("read tool list_jobs must always be registered")
			}
		})
	}
}

func TestNewServerUnknownContext(t *testing.T) {
	cfg := &config.Config{
		CurrentContext: "test",
		Contexts:       map[string]config.Context{"test": {URL: "http://localhost:8081"}},
	}
	if _, err := newServer(cfg, "nope", "test", false); err == nil {
		t.Fatal("expected an error for an unknown context")
	}
}

// callTool drives a tools/call through the server's JSON-RPC entry point and
// returns the decoded result.
func callTool(t *testing.T, srv *server.MCPServer, name, args string) mcp.CallToolResult {
	t.Helper()
	msg := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"` + name + `","arguments":` + args + `}}`
	resp := srv.HandleMessage(context.Background(), json.RawMessage(msg))
	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	var env struct {
		Result mcp.CallToolResult `json:"result"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return env.Result
}

func resultText(r mcp.CallToolResult) string {
	var sb strings.Builder
	for _, c := range r.Content {
		if tc, ok := c.(mcp.TextContent); ok {
			sb.WriteString(tc.Text)
		}
	}
	return sb.String()
}

func newFlinkBackedServer(t *testing.T, handler http.HandlerFunc) *server.MCPServer {
	t.Helper()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	cfg := &config.Config{
		CurrentContext: "test",
		Contexts:       map[string]config.Context{"test": {URL: ts.URL}},
	}
	srv, err := newServer(cfg, "", "test", false)
	if err != nil {
		t.Fatal(err)
	}
	return srv
}

func TestToolCallReturnsClusterData(t *testing.T) {
	srv := newFlinkBackedServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/jobs/overview" {
			_, _ = w.Write([]byte(`{"jobs":[{"jid":"abc123","name":"wordcount","state":"RUNNING"}]}`))
			return
		}
		http.NotFound(w, r)
	})
	res := callTool(t, srv, "list_jobs", `{}`)
	if res.IsError {
		t.Fatalf("unexpected tool error: %s", resultText(res))
	}
	if txt := resultText(res); !strings.Contains(txt, "wordcount") {
		t.Errorf("result %q does not mention the job", txt)
	}
}

func TestToolCallMissingRequiredParam(t *testing.T) {
	srv := newFlinkBackedServer(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("no REST call expected, got %s", r.URL.Path)
	})
	res := callTool(t, srv, "get_job", `{}`)
	if !res.IsError {
		t.Fatalf("expected an error result, got %q", resultText(res))
	}
	if !strings.Contains(resultText(res), "jid") {
		t.Errorf("error %q should name the missing parameter", resultText(res))
	}
}

func TestToolCallClusterErrorIsToolError(t *testing.T) {
	srv := newFlinkBackedServer(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	})
	res := callTool(t, srv, "list_jobs", `{}`)
	if !res.IsError {
		t.Fatalf("expected an error result, got %q", resultText(res))
	}
}
