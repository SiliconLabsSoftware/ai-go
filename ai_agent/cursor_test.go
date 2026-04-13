package ai_agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func newCursorAgent() *CursorAgent {
	ca := Agent(CURSOR)
	return activateCursorAgent(ca).(*CursorAgent)
}

func TestCursorAgentName(t *testing.T) {
	c := newCursorAgent()
	if c.Name() != "Cursor" {
		t.Errorf("Name() = %q, want %q", c.Name(), "Cursor")
	}
}

func TestCursorAgentConfiguredAgent(t *testing.T) {
	c := newCursorAgent()
	ca := c.ConfiguredAgent()
	if ca.Binary != "agent" {
		t.Errorf("Binary = %q, want %q", ca.Binary, "agent")
	}
}

func TestCursorListMcpServersEmpty(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	c := newCursorAgent()
	servers, err := c.ListMcpServers()
	if err != nil {
		t.Fatalf("ListMcpServers() error: %v", err)
	}
	if len(servers) != 0 {
		t.Errorf("expected 0 servers, got %d", len(servers))
	}
}

func TestCursorListMcpServersFromFile(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	cursorDir := filepath.Join(tmpDir, ".cursor")
	os.MkdirAll(cursorDir, 0755)

	cfg := cursorMcpConfig{
		McpServers: map[string]cursorMcpServerEntry{
			"silabs": {URL: "https://mcp.silabs.com"},
			"local":  {Command: "npx", Args: []string{"@local/mcp-server"}},
		},
	}
	data, _ := json.MarshalIndent(cfg, "", "  ")
	os.WriteFile(filepath.Join(cursorDir, "mcp.json"), data, 0644)

	c := newCursorAgent()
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
	if s, ok := found["silabs"]; !ok {
		t.Error("missing silabs server")
	} else if s.Type != HTTP || s.Url != "https://mcp.silabs.com" {
		t.Errorf("silabs server: type=%q url=%q", s.Type, s.Url)
	}
	if s, ok := found["local"]; !ok {
		t.Error("missing local server")
	} else if s.Type != STDIN {
		t.Errorf("local server type = %q, want stdin", s.Type)
	}
}

func TestCursorAddMcpServer(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	c := newCursorAgent()
	server := &McpServer{Name: "test-srv", Type: HTTP, Url: "https://test.example.com"}
	err := c.AddMcpServer("test-srv", server)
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

func TestCursorAddMcpServerStdin(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	c := newCursorAgent()
	server := &McpServer{Name: "stdio-srv", Type: STDIN, Command: "npx run-server"}
	err := c.AddMcpServer("stdio-srv", server)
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

func TestCursorAddMcpServerEmptyName(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	c := newCursorAgent()
	server := &McpServer{Name: "", Type: HTTP, Url: "https://test.example.com"}
	err := c.AddMcpServer("", server)
	if err == nil {
		t.Error("expected error for empty name")
	}
}

func TestCursorAddMcpServerUnsupportedType(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	c := newCursorAgent()
	server := &McpServer{Name: "bad", Type: McpServerType("websocket")}
	err := c.AddMcpServer("bad", server)
	if err == nil {
		t.Error("expected error for unsupported type")
	}
}

func TestCursorListMcpServersBadJSON(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	cursorDir := filepath.Join(tmpDir, ".cursor")
	os.MkdirAll(cursorDir, 0755)
	os.WriteFile(filepath.Join(cursorDir, "mcp.json"), []byte("not json"), 0644)

	c := newCursorAgent()
	_, err := c.ListMcpServers()
	if err == nil {
		t.Error("expected error for bad JSON")
	}
}

func TestCursorAddWithHeaders(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)

	c := newCursorAgent()
	server := &McpServer{
		Name: "with-hdrs",
		Type: HTTP,
		Url:  "https://test.example.com",
		HttpHeaders: []HttpHeader{
			{HeaderName: "Authorization", HeaderContent: "Bearer tok"},
		},
	}
	err := c.AddMcpServer("with-hdrs", server)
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
	if len(servers[0].HttpHeaders) != 1 {
		t.Fatalf("expected 1 header, got %d", len(servers[0].HttpHeaders))
	}
	if servers[0].HttpHeaders[0].HeaderContent != "Bearer tok" {
		t.Errorf("header content = %q", servers[0].HttpHeaders[0].HeaderContent)
	}
}
