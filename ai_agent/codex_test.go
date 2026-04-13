package ai_agent

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

func newCodexAgent() *CodexAgent {
	ca := Agent(CODEX)
	return activateCodexAgent(ca).(*CodexAgent)
}

func TestCodexAgentName(t *testing.T) {
	c := newCodexAgent()
	if c.Name() != "Codex" {
		t.Errorf("Name() = %q", c.Name())
	}
}

func TestCodexAgentConfiguredAgent(t *testing.T) {
	c := newCodexAgent()
	ca := c.ConfiguredAgent()
	if ca.Binary != "codex" {
		t.Errorf("Binary = %q, want %q", ca.Binary, "codex")
	}
}

func TestCodexListMcpServersEmpty(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	c := newCodexAgent()
	servers, err := c.ListMcpServers()
	if err != nil {
		t.Fatalf("ListMcpServers() error: %v", err)
	}
	if len(servers) != 0 {
		t.Errorf("expected 0 servers, got %d", len(servers))
	}
}

func TestCodexListMcpServersFromFile(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	codexDir := filepath.Join(tmpDir, ".codex")
	os.MkdirAll(codexDir, 0755)

	cfg := map[string]interface{}{
		"mcp_servers": map[string]interface{}{
			"remote-srv": map[string]interface{}{
				"url": "https://mcp.example.com",
				"headers": map[string]interface{}{
					"Authorization": "Bearer tok",
				},
			},
			"local-srv": map[string]interface{}{
				"command": "npx",
				"args":    []interface{}{"mcp-server", "--port", "3000"},
			},
		},
	}
	data, _ := toml.Marshal(cfg)
	os.WriteFile(filepath.Join(codexDir, "config.toml"), data, 0644)

	c := newCodexAgent()
	servers, err := c.ListMcpServers()
	if err != nil {
		t.Fatalf("ListMcpServers() error: %v", err)
	}
	if len(servers) != 2 {
		t.Fatalf("expected 2 servers, got %d", len(servers))
	}

	found := make(map[string]*McpServer)
	for _, s := range servers {
		found[s.Name] = s
	}
	if s, ok := found["remote-srv"]; !ok {
		t.Error("missing remote-srv")
	} else {
		if s.Type != HTTP {
			t.Errorf("remote-srv type = %q", s.Type)
		}
		if len(s.HttpHeaders) == 0 {
			t.Error("expected headers on remote-srv")
		}
	}
	if s, ok := found["local-srv"]; !ok {
		t.Error("missing local-srv")
	} else if s.Type != STDIN {
		t.Errorf("local-srv type = %q", s.Type)
	}
}

func TestCodexAddMcpServerHTTP(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	c := newCodexAgent()
	server := &McpServer{
		Name:        "test-http",
		Type:        HTTP,
		Url:         "https://test.example.com",
		HttpHeaders: []HttpHeader{{HeaderName: "X-Key", HeaderContent: "val"}},
	}
	err := c.AddMcpServer("test-http", server)
	if err != nil {
		t.Fatalf("AddMcpServer() error: %v", err)
	}

	servers, err := c.ListMcpServers()
	if err != nil {
		t.Fatalf("ListMcpServers() error: %v", err)
	}
	if len(servers) != 1 {
		t.Fatalf("expected 1 server, got %d", len(servers))
	}
}

func TestCodexAddMcpServerStdin(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	c := newCodexAgent()
	server := &McpServer{Name: "test-stdio", Type: STDIN, Command: "npx mcp-server"}
	err := c.AddMcpServer("test-stdio", server)
	if err != nil {
		t.Fatalf("AddMcpServer(stdin) error: %v", err)
	}

	servers, err := c.ListMcpServers()
	if err != nil {
		t.Fatalf("ListMcpServers() error: %v", err)
	}
	if len(servers) != 1 {
		t.Fatalf("expected 1 server, got %d", len(servers))
	}
	if servers[0].Type != STDIN {
		t.Errorf("type = %q", servers[0].Type)
	}
}

func TestCodexAddMcpServerEmptyName(t *testing.T) {
	c := newCodexAgent()
	server := &McpServer{Name: "", Type: HTTP, Url: "https://x.com"}
	err := c.AddMcpServer("", server)
	if err == nil {
		t.Error("expected error for empty name")
	}
}

func TestCodexAddMcpServerEmptyCommand(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	c := newCodexAgent()
	server := &McpServer{Name: "bad", Type: STDIN, Command: "  "}
	err := c.AddMcpServer("bad", server)
	if err == nil {
		t.Error("expected error for empty command")
	}
}

func TestCodexAddMcpServerUnsupportedType(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	c := newCodexAgent()
	server := &McpServer{Name: "bad", Type: McpServerType("grpc")}
	err := c.AddMcpServer("bad", server)
	if err == nil {
		t.Error("expected error for unsupported type")
	}
}

func TestCodexListMcpServersBadTOML(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	codexDir := filepath.Join(tmpDir, ".codex")
	os.MkdirAll(codexDir, 0755)
	os.WriteFile(filepath.Join(codexDir, "config.toml"), []byte("{{{{bad"), 0644)

	c := newCodexAgent()
	_, err := c.ListMcpServers()
	if err == nil {
		t.Error("expected error for bad TOML")
	}
}

func TestCodexListMcpServersNoMcpKey(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	codexDir := filepath.Join(tmpDir, ".codex")
	os.MkdirAll(codexDir, 0755)
	cfg := map[string]interface{}{
		"other": "value",
	}
	data, _ := toml.Marshal(cfg)
	os.WriteFile(filepath.Join(codexDir, "config.toml"), data, 0644)

	c := newCodexAgent()
	servers, err := c.ListMcpServers()
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(servers) != 0 {
		t.Errorf("expected 0, got %d", len(servers))
	}
}
