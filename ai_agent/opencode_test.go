package ai_agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func newOpenCodeAgent() *OpenCodeAgent {
	ca := Agent(OPENCODE)
	return activateOpenCodeAgent(ca).(*OpenCodeAgent)
}

func TestOpenCodeAgentName(t *testing.T) {
	c := newOpenCodeAgent()
	if c.Name() != "Open Code" {
		t.Errorf("Name() = %q", c.Name())
	}
}

func TestOpenCodeAgentConfiguredAgent(t *testing.T) {
	c := newOpenCodeAgent()
	ca := c.ConfiguredAgent()
	if ca.Binary != "opencode" {
		t.Errorf("Binary = %q, want %q", ca.Binary, "opencode")
	}
}

func TestOpenCodeListMcpServersEmpty(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	c := newOpenCodeAgent()
	servers, err := c.ListMcpServers()
	if err != nil {
		t.Fatalf("ListMcpServers() error: %v", err)
	}
	if len(servers) != 0 {
		t.Errorf("expected 0 servers, got %d", len(servers))
	}
}

func TestOpenCodeListMcpServersFromFile(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	cfgDir := filepath.Join(tmpDir, ".config", "opencode")
	os.MkdirAll(cfgDir, 0755)

	cfg := map[string]interface{}{
		"mcp": map[string]interface{}{
			"remote-srv": map[string]interface{}{
				"type": "remote",
				"url":  "https://mcp.example.com",
				"headers": map[string]interface{}{
					"Authorization": "Bearer tok",
				},
			},
			"local-srv": map[string]interface{}{
				"type":    "local",
				"command": []interface{}{"npx", "mcp-server", "--port", "3000"},
			},
		},
	}
	data, _ := json.MarshalIndent(cfg, "", "  ")
	os.WriteFile(filepath.Join(cfgDir, "opencode.json"), data, 0644)

	c := newOpenCodeAgent()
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
		if s.Url != "https://mcp.example.com" {
			t.Errorf("url = %q", s.Url)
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

func TestOpenCodeAddMcpServerHTTP(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	c := newOpenCodeAgent()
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

func TestOpenCodeAddMcpServerStdin(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	c := newOpenCodeAgent()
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
}

func TestOpenCodeAddMcpServerEmptyName(t *testing.T) {
	c := newOpenCodeAgent()
	server := &McpServer{Name: "", Type: HTTP, Url: "https://x.com"}
	err := c.AddMcpServer("", server)
	if err == nil {
		t.Error("expected error for empty name")
	}
}

func TestOpenCodeAddMcpServerEmptyCommand(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	c := newOpenCodeAgent()
	server := &McpServer{Name: "bad", Type: STDIN, Command: "  "}
	err := c.AddMcpServer("bad", server)
	if err == nil {
		t.Error("expected error for empty command")
	}
}

func TestOpenCodeAddMcpServerUnsupportedType(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	c := newOpenCodeAgent()
	server := &McpServer{Name: "bad", Type: McpServerType("grpc")}
	err := c.AddMcpServer("bad", server)
	if err == nil {
		t.Error("expected error for unsupported type")
	}
}

func TestOpenCodeListMcpServersBadJSON(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	cfgDir := filepath.Join(tmpDir, ".config", "opencode")
	os.MkdirAll(cfgDir, 0755)
	os.WriteFile(filepath.Join(cfgDir, "opencode.json"), []byte("{bad"), 0644)

	c := newOpenCodeAgent()
	_, err := c.ListMcpServers()
	if err == nil {
		t.Error("expected error for bad JSON")
	}
}

func TestOpenCodeListMcpServersNoMcpKey(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	cfgDir := filepath.Join(tmpDir, ".config", "opencode")
	os.MkdirAll(cfgDir, 0755)
	os.WriteFile(filepath.Join(cfgDir, "opencode.json"), []byte(`{"other": true}`), 0644)

	c := newOpenCodeAgent()
	servers, err := c.ListMcpServers()
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(servers) != 0 {
		t.Errorf("expected 0, got %d", len(servers))
	}
}
