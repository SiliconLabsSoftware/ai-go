package ai_agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SiliconLabsSoftware/util-go/w_go"
)

func newDummyAgent() *DummyAgent {
	ca := Agent(DUMMY)
	return &DummyAgent{name: "Village idiot", configuredAgent: ca}
}

func feedbackStyle() *w_go.FeedbackStyle {
	return &w_go.FeedbackStyle{NoEmoji: true, Quiet: true}
}

func TestDummyAgentName(t *testing.T) {
	d := newDummyAgent()
	if d.Name() != "Village idiot" {
		t.Errorf("Name() = %q, want %q", d.Name(), "Village idiot")
	}
}

func TestDummyAgentVersion(t *testing.T) {
	d := newDummyAgent()
	v, err := d.Version()
	if err != nil {
		t.Fatalf("Version() error: %v", err)
	}
	if v != "0.0.1" {
		t.Errorf("Version() = %q, want %q", v, "0.0.1")
	}
}

func TestDummyAgentConfiguredAgent(t *testing.T) {
	d := newDummyAgent()
	ca := d.ConfiguredAgent()
	if ca.Name == "" {
		t.Error("ConfiguredAgent().Name is empty")
	}
}

func TestDummyAgentSetup(t *testing.T) {
	d := newDummyAgent()
	err := d.Setup(feedbackStyle())
	if err != nil {
		t.Fatalf("Setup() error: %v", err)
	}
}

func TestDummyAgentAskQuestionScoring(t *testing.T) {
	d := newDummyAgent()
	answer, err := d.Prompt("Please start with a string 'FINAL SCORE:' and give a number", "", feedbackStyle())
	if err != nil {
		t.Fatalf("AskQuestion() error: %v", err)
	}
	if !strings.Contains(answer, "FINAL SCORE:") {
		t.Errorf("expected FINAL SCORE in answer, got: %s", answer)
	}
}

func TestDummyAgentAskQuestionGeneral(t *testing.T) {
	d := newDummyAgent()
	answer, err := d.Prompt("What is 2+2?", "", feedbackStyle())
	if err != nil {
		t.Fatalf("AskQuestion() error: %v", err)
	}
	if answer == "" {
		t.Error("expected non-empty answer")
	}
}

func TestDummyAgentRunTaskInADirectory(t *testing.T) {
	d := newDummyAgent()
	answer, err := d.Prompt("do something", "/tmp", feedbackStyle())
	if err != nil {
		t.Fatalf("RunTaskInADirectory() error: %v", err)
	}
	if answer == "" {
		t.Error("expected non-empty answer")
	}
}

func TestDummyAgentMcpServerLifecycle(t *testing.T) {
	tmpDir := t.TempDir()
	mcpPath := filepath.Join(tmpDir, "mcp.json")

	origHome := os.Getenv("HOME")
	t.Setenv("HOME", tmpDir)
	defer os.Setenv("HOME", origHome)

	viDir := filepath.Join(tmpDir, ".villageidiot")
	if err := os.MkdirAll(viDir, 0755); err != nil {
		t.Fatal(err)
	}

	d := newDummyAgent()

	servers, err := d.ListMcpServers()
	if err != nil {
		t.Fatalf("ListMcpServers() error: %v", err)
	}
	if len(servers) != 0 {
		t.Errorf("expected 0 servers initially, got %d", len(servers))
	}

	httpServer := &McpServer{
		Name: "test-http",
		Type: HTTP,
		Url:  "https://example.com/mcp",
		HttpHeaders: []HttpHeader{
			{HeaderName: "Authorization", HeaderContent: "Bearer tok123"},
		},
	}
	err = d.AddMcpServer("test-http", httpServer)
	if err != nil {
		t.Fatalf("AddMcpServer(http) error: %v", err)
	}

	stdinServer := &McpServer{
		Name:    "test-stdin",
		Type:    STDIN,
		Command: "npx mcp-server",
	}
	err = d.AddMcpServer("test-stdin", stdinServer)
	if err != nil {
		t.Fatalf("AddMcpServer(stdin) error: %v", err)
	}

	servers, err = d.ListMcpServers()
	if err != nil {
		t.Fatalf("ListMcpServers() after add error: %v", err)
	}
	if len(servers) != 2 {
		t.Errorf("expected 2 servers, got %d", len(servers))
	}

	foundHTTP, foundSTDIN := false, false
	for _, s := range servers {
		switch s.Name {
		case "test-http":
			foundHTTP = true
			if s.Type != HTTP {
				t.Errorf("test-http type = %q, want %q", s.Type, HTTP)
			}
			if s.Url != "https://example.com/mcp" {
				t.Errorf("test-http url = %q", s.Url)
			}
		case "test-stdin":
			foundSTDIN = true
			if s.Type != STDIN {
				t.Errorf("test-stdin type = %q, want %q", s.Type, STDIN)
			}
		}
	}
	if !foundHTTP {
		t.Error("test-http server not found")
	}
	if !foundSTDIN {
		t.Error("test-stdin server not found")
	}

	data, err := os.ReadFile(mcpPath)
	if err == nil {
		var cfg villageIdiotMcpConfig
		if err := json.Unmarshal(data, &cfg); err == nil {
			if len(cfg.McpServers) != 2 {
				t.Errorf("JSON file has %d servers, want 2", len(cfg.McpServers))
			}
		}
	}
}

func TestDummyAgentAddMcpServerEmptyName(t *testing.T) {
	d := newDummyAgent()
	server := &McpServer{Name: "", Type: HTTP, Url: "https://example.com"}
	err := d.AddMcpServer("", server)
	if err == nil {
		t.Error("expected error for empty MCP server name")
	}
}

func TestDummyAgentAddMcpServerUnsupportedType(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	viDir := filepath.Join(tmpDir, ".villageidiot")
	os.MkdirAll(viDir, 0755)

	d := newDummyAgent()
	server := &McpServer{Name: "bad", Type: McpServerType("websocket")}
	err := d.AddMcpServer("bad", server)
	if err == nil {
		t.Error("expected error for unsupported type")
	}
}

func TestDummyAgentListMcpServersBadJSON(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpDir)
	viDir := filepath.Join(tmpDir, ".villageidiot")
	os.MkdirAll(viDir, 0755)
	os.WriteFile(filepath.Join(viDir, "mcp.json"), []byte("{invalid json"), 0644)

	d := newDummyAgent()
	_, err := d.ListMcpServers()
	if err == nil {
		t.Error("expected error for invalid JSON")
	}
}
