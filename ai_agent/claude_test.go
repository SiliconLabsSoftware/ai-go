package ai_agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func newClaudeAgent() *ClaudeAgent {
	ca := Agent(CLAUDE)
	return activateClaudeAgent(ca).(*ClaudeAgent)
}

func TestClaudeAgentName(t *testing.T) {
	c := newClaudeAgent()
	if c.Name() != "Claude" {
		t.Errorf("Name() = %q", c.Name())
	}
}

func TestClaudeAgentConfiguredAgent(t *testing.T) {
	c := newClaudeAgent()
	ca := c.ConfiguredAgent()
	if ca.Binary != "claude" {
		t.Errorf("Binary = %q, want %q", ca.Binary, "claude")
	}
}

func TestClaudeListMcpServersEmpty(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	c := newClaudeAgent()
	servers, err := c.ListMcpServers()
	if err != nil {
		t.Fatalf("ListMcpServers() error: %v", err)
	}
	if len(servers) != 0 {
		t.Errorf("expected 0 servers, got %d", len(servers))
	}
}

func TestClaudeListMcpServersFromFile(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	cfg := map[string]interface{}{
		"mcpServers": map[string]interface{}{
			"http-srv": map[string]interface{}{
				"type": "http",
				"url":  "https://mcp.example.com",
				"headers": map[string]interface{}{
					"Authorization": "Bearer tok",
				},
			},
			"stdio-srv": map[string]interface{}{
				"type":    "stdio",
				"command": "npx",
				"args":    []string{"mcp-server"},
			},
		},
	}
	data, _ := json.MarshalIndent(cfg, "", "  ")
	os.WriteFile(filepath.Join(tmpDir, ".claude.json"), data, 0644)

	c := newClaudeAgent()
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
	if s, ok := found["http-srv"]; !ok {
		t.Error("missing http-srv")
	} else {
		if s.Type != HTTP {
			t.Errorf("http-srv type = %q", s.Type)
		}
		if len(s.HttpHeaders) != 1 {
			t.Errorf("expected 1 header, got %d", len(s.HttpHeaders))
		}
	}
	if s, ok := found["stdio-srv"]; !ok {
		t.Error("missing stdio-srv")
	} else if s.Type != STDIN {
		t.Errorf("stdio-srv type = %q", s.Type)
	}
}

func TestClaudeAddMcpServerHTTP(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	c := newClaudeAgent()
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

func TestClaudeAddMcpServerStdio(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	c := newClaudeAgent()
	server := &McpServer{Name: "test-stdio", Type: STDIN, Command: "npx mcp-srv"}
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

func TestClaudeAddMcpServerEmptyName(t *testing.T) {
	c := newClaudeAgent()
	server := &McpServer{Name: "", Type: HTTP, Url: "https://x.com"}
	err := c.AddMcpServer("", server)
	if err == nil {
		t.Error("expected error for empty name")
	}
}

func TestClaudeAddMcpServerEmptyCommand(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	c := newClaudeAgent()
	server := &McpServer{Name: "bad", Type: STDIN, Command: ""}
	err := c.AddMcpServer("bad", server)
	if err == nil {
		t.Error("expected error for empty command")
	}
}

func TestClaudeAddMcpServerUnsupportedType(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	c := newClaudeAgent()
	server := &McpServer{Name: "bad", Type: McpServerType("grpc")}
	err := c.AddMcpServer("bad", server)
	if err == nil {
		t.Error("expected error for unsupported type")
	}
}

func TestClaudeListMcpServersBadJSON(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	os.WriteFile(filepath.Join(tmpDir, ".claude.json"), []byte("{bad"), 0644)

	c := newClaudeAgent()
	_, err := c.ListMcpServers()
	if err == nil {
		t.Error("expected error for bad JSON")
	}
}

func TestClaudeListMcpServersNoMcpKey(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	os.WriteFile(filepath.Join(tmpDir, ".claude.json"), []byte(`{"other": true}`), 0644)

	c := newClaudeAgent()
	servers, err := c.ListMcpServers()
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(servers) != 0 {
		t.Errorf("expected 0 servers, got %d", len(servers))
	}
}

func TestClaudeInferReturnsEmpty(t *testing.T) {
	c := newClaudeAgent()
	answer, err := c.Prompt("test", "", feedbackStyle())
	if err != nil {
		t.Fatalf("AskQuestion() error: %v", err)
	}
	if answer != "" {
		t.Errorf("expected empty string, got %q", answer)
	}
}

func TestClaudeRunTaskInADirectory(t *testing.T) {
	c := newClaudeAgent()
	answer, err := c.Prompt("test", "/tmp", feedbackStyle())
	if err != nil {
		t.Fatalf("RunTaskInADirectory() error: %v", err)
	}
	if answer != "" {
		t.Errorf("expected empty string, got %q", answer)
	}
}
