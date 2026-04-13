package ai_agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func newCopilotAgent() *CopilotAgent {
	ca := Agent(COPILOT)
	return activateCopilotAgent(ca).(*CopilotAgent)
}

func TestCopilotAgentName(t *testing.T) {
	c := newCopilotAgent()
	if c.Name() != "Github Copilot" {
		t.Errorf("Name() = %q", c.Name())
	}
}

func TestCopilotAgentConfiguredAgent(t *testing.T) {
	c := newCopilotAgent()
	ca := c.ConfiguredAgent()
	if ca.Binary != "copilot" {
		t.Errorf("Binary = %q, want %q", ca.Binary, "copilot")
	}
}

func TestCopilotListMcpServersEmpty(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	c := newCopilotAgent()
	servers, err := c.ListMcpServers()
	if err != nil {
		t.Fatalf("ListMcpServers() error: %v", err)
	}
	if len(servers) != 0 {
		t.Errorf("expected 0 servers, got %d", len(servers))
	}
}

func TestCopilotListMcpServersFromFile(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	copilotDir := filepath.Join(tmpDir, ".copilot")
	os.MkdirAll(copilotDir, 0755)

	cfg := copilotMcpConfig{
		Servers: map[string]copilotMcpServerEntry{
			"remote-srv": {Type: "http", URL: "https://mcp.example.com", Tools: "*"},
			"local-srv":  {Command: "node", Args: []string{"server.js"}},
		},
	}
	data, _ := json.MarshalIndent(cfg, "", "  ")
	os.WriteFile(filepath.Join(copilotDir, "mcp-config.json"), data, 0644)

	c := newCopilotAgent()
	servers, err := c.ListMcpServers()
	if err != nil {
		t.Fatalf("ListMcpServers() error: %v", err)
	}
	if len(servers) != 2 {
		t.Fatalf("expected 2 servers, got %d", len(servers))
	}
}

func TestCopilotAddMcpServerHTTP(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	c := newCopilotAgent()
	server := &McpServer{
		Name:        "http-test",
		Type:        HTTP,
		Url:         "https://test.example.com",
		HttpHeaders: []HttpHeader{{HeaderName: "X-Key", HeaderContent: "val"}},
	}
	err := c.AddMcpServer("http-test", server)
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
	if servers[0].Url != "https://test.example.com" {
		t.Errorf("url = %q", servers[0].Url)
	}
}

func TestCopilotAddMcpServerStdin(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	c := newCopilotAgent()
	server := &McpServer{Name: "stdio-test", Type: STDIN, Command: "npx mcp-server"}
	err := c.AddMcpServer("stdio-test", server)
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

func TestCopilotAddMcpServerEmptyName(t *testing.T) {
	c := newCopilotAgent()
	server := &McpServer{Name: "", Type: HTTP, Url: "https://test.example.com"}
	err := c.AddMcpServer("", server)
	if err == nil {
		t.Error("expected error for empty name")
	}
}

func TestCopilotAddMcpServerEmptyCommand(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	c := newCopilotAgent()
	server := &McpServer{Name: "bad", Type: STDIN, Command: ""}
	err := c.AddMcpServer("bad", server)
	if err == nil {
		t.Error("expected error for empty stdin command")
	}
}

func TestCopilotAddMcpServerUnsupportedType(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	c := newCopilotAgent()
	server := &McpServer{Name: "bad", Type: McpServerType("grpc")}
	err := c.AddMcpServer("bad", server)
	if err == nil {
		t.Error("expected error for unsupported type")
	}
}

func TestCopilotListMcpServersBadJSON(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	copilotDir := filepath.Join(tmpDir, ".copilot")
	os.MkdirAll(copilotDir, 0755)
	os.WriteFile(filepath.Join(copilotDir, "mcp-config.json"), []byte("{bad"), 0644)

	c := newCopilotAgent()
	_, err := c.ListMcpServers()
	if err == nil {
		t.Error("expected error for bad JSON")
	}
}

func TestCopilotListMcpServersNullServers(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	copilotDir := filepath.Join(tmpDir, ".copilot")
	os.MkdirAll(copilotDir, 0755)
	os.WriteFile(filepath.Join(copilotDir, "mcp-config.json"), []byte(`{}`), 0644)

	c := newCopilotAgent()
	servers, err := c.ListMcpServers()
	if err != nil {
		t.Fatalf("error: %v", err)
	}
	if len(servers) != 0 {
		t.Errorf("expected 0 servers, got %d", len(servers))
	}
}
