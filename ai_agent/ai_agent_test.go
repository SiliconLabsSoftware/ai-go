/*
Copyright © 2026 Silicon Labs
Author: timotej.ecimovic@silabs.com
*/

package ai_agent

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/SiliconLabsSoftware/util-go/w_go"
	"github.com/pelletier/go-toml/v2"
)

// chdirRepoDotTest sets the process working directory to the repository's ".test/" directory
// (created if missing), for integration tests that run installs and CLIs.
func chdirRepoDotTest(t *testing.T) {
	t.Helper()
	_, file, _, ok := runtime.Caller(1)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(file), ".."))
	wd := filepath.Join(repoRoot, ".test")
	if err := os.MkdirAll(wd, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", wd, err)
	}
	t.Chdir(wd)
}

func feedbackStyle() *w_go.FeedbackStyle {
	return &w_go.FeedbackStyle{NoEmoji: true, Quiet: true}
}

func newDummyAgent() *DummyAgent {
	ca := Agent(DUMMY)
	return &DummyAgent{name: "Village idiot", agent: ca}
}

func newCursorAgent() *CursorAgent {
	ca := Agent(CURSOR)
	return activateCursorAgent(ca).(*CursorAgent)
}

func newCopilotAgent() *CopilotAgent {
	ca := Agent(COPILOT)
	return activateCopilotAgent(ca).(*CopilotAgent)
}

func newOpenCodeAgent() *OpenCodeAgent {
	ca := Agent(OPENCODE)
	return activateOpenCodeAgent(ca).(*OpenCodeAgent)
}

func newCodexAgent() *CodexAgent {
	ca := Agent(CODEX)
	return activateCodexAgent(ca).(*CodexAgent)
}

func newClaudeAgent() *ClaudeAgent {
	ca := Agent(CLAUDE)
	return activateClaudeAgent(ca).(*ClaudeAgent)
}

// TestAllAvailableAgentsSetupAndVersion activates each registered agent, runs Setup, then Version.
// It logs each reported version (use go test -v to see output). Setup may run installs or shell
// scripts (npm, curl installers), so this test needs network and appropriate tooling when not using the dummy agent.
// The working directory is the repository ".test/" directory for the whole test.
func TestAllAvailableAgentsSetupAndVersion(t *testing.T) {
	chdirRepoDotTest(t)

	f := &w_go.FeedbackStyle{NoEmoji: true, Quiet: true}

	for _, name := range AllEnabledAgents() {
		t.Run(name, func(t *testing.T) {
			ia, err := ActivateAgent(name)
			if err != nil {
				t.Fatalf("ActivateAgent(%q): %v", name, err)
			}
			if ia == nil {
				t.Fatal("ActivateAgent returned nil InstalledAgent")
			}

			if err := ia.Setup(f); err != nil {
				t.Fatalf("Setup(%q): %v", name, err)
			}

			ver, err := ia.Version()
			if err != nil {
				t.Fatalf("Version(%q): %v", name, err)
			}
			if strings.TrimSpace(ver) == "" {
				t.Errorf("Version(%q) returned empty string with no error", name)
			}

			t.Logf("agent %q (%s) version: %s", name, ia.Name(), ver)
		})
	}
}

func TestAppendBinaryLocationToGithubPath_skipsEmptyBinaryLocation(t *testing.T) {
	t.Setenv("GITHUB_PATH", t.TempDir()+"/pathfile")
	err := AppendBinaryLocationToGithubPath("test/path")
	if err != nil {
		t.Fatal(err)
	}
}

func TestAppendBinaryLocationToGithubPath_skipsWithoutEnv(t *testing.T) {
	t.Setenv("GITHUB_PATH", "")
	err := AppendBinaryLocationToGithubPath("/opt/bin")
	if err != nil {
		t.Fatal(err)
	}
}

func TestAppendBinaryLocationToGithubPath_appendsLine(t *testing.T) {
	dir := t.TempDir()
	pathFile := filepath.Join(dir, "github_path")
	if err := os.WriteFile(pathFile, []byte("existing\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GITHUB_PATH", pathFile)

	err := AppendBinaryLocationToGithubPath("/usr/local/extra")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(pathFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(data), "/usr/local/extra\n") {
		t.Fatalf("expected suffix /usr/local/extra\\n, got %q", string(data))
	}
}

func TestAppendBinaryLocationToGithubPath_appendsEachCall(t *testing.T) {
	dir := t.TempDir()
	pathFile := filepath.Join(dir, "github_path")
	line := "/same/path"
	if err := os.WriteFile(pathFile, []byte(line+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GITHUB_PATH", pathFile)

	if err := AppendBinaryLocationToGithubPath(line); err != nil {
		t.Fatal(err)
	}
	if err := AppendBinaryLocationToGithubPath(line); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(pathFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(data), line) != 3 {
		t.Fatalf("expected 3 occurrences (initial + 2 appends), got %q", string(data))
	}
}

func TestDefaultAgent(t *testing.T) {
	if got := DefaultAgent(); got != DUMMY {
		t.Errorf("DefaultAgent() = %q, want %q", got, DUMMY)
	}
}

func TestAgentReturnsKnownAgents(t *testing.T) {
	for _, name := range []string{CURSOR, COPILOT, CODEX, CLAUDE, OPENCODE, DUMMY} {
		ca := Agent(name)
		if ca.Name == "" {
			t.Errorf("Agent(%q) returned empty Name", name)
		}
		if ca.DocumentationUrl == "" {
			t.Errorf("Agent(%q) returned empty Url", name)
		}
	}
}

func TestAgentReturnsZeroValueForUnknown(t *testing.T) {
	ca := Agent("nonexistent-agent-9999")
	if ca.Name != "" {
		t.Errorf("Agent(unknown) returned non-empty Name: %q", ca.Name)
	}
}

func TestAllAvailableAgents(t *testing.T) {
	all := AllAvailableAgents()
	if len(all) == 0 {
		t.Fatal("AllAvailableAgents() returned empty slice")
	}
	if !sort.StringsAreSorted(all) {
		t.Errorf("AllAvailableAgents() is not sorted: %v", all)
	}
	seen := make(map[string]bool)
	for _, name := range all {
		if seen[name] {
			t.Errorf("duplicate agent name: %s", name)
		}
		seen[name] = true
	}
	for _, expected := range []string{CURSOR, COPILOT, CODEX, CLAUDE, OPENCODE, DUMMY} {
		if !seen[expected] {
			t.Errorf("AllAvailableAgents() missing %q", expected)
		}
	}
}

func TestAllEnabledAgents(t *testing.T) {
	enabled := AllEnabledAgents()
	if len(enabled) == 0 {
		t.Fatal("AllEnabledAgents() returned empty slice")
	}
	if !sort.StringsAreSorted(enabled) {
		t.Errorf("AllEnabledAgents() is not sorted: %v", enabled)
	}
	for _, name := range enabled {
		ca := Agent(name)
		if !ca.IsEnabled {
			t.Errorf("AllEnabledAgents() includes disabled agent %q", name)
		}
	}
}

func TestAllEnabledAgentsSubsetOfAvailable(t *testing.T) {
	available := make(map[string]bool)
	for _, name := range AllAvailableAgents() {
		available[name] = true
	}
	for _, name := range AllEnabledAgents() {
		if !available[name] {
			t.Errorf("enabled agent %q not in AllAvailableAgents()", name)
		}
	}
}

func TestActivateAgentSuccess(t *testing.T) {
	for _, name := range AllAvailableAgents() {
		active, err := ActivateAgent(name)
		if err != nil {
			t.Errorf("ActivateAgent(%q) returned error: %v", name, err)
			continue
		}
		if active == nil {
			t.Errorf("ActivateAgent(%q) returned nil", name)
			continue
		}
		if active.Name() == "" {
			t.Errorf("ActivateAgent(%q).Name() is empty", name)
		}
	}
}

func TestActivateAgentUnknown(t *testing.T) {
	_, err := ActivateAgent("nonexistent-agent-9999")
	if err == nil {
		t.Error("ActivateAgent(unknown) should return error")
	}
}

func TestHttpHeadersFromMap(t *testing.T) {
	tests := []struct {
		name  string
		input map[string]string
		want  int
	}{
		{"nil map", nil, 0},
		{"empty map", map[string]string{}, 0},
		{"single header", map[string]string{"Authorization": "Bearer tok"}, 1},
		{"multiple headers", map[string]string{"Authorization": "Bearer tok", "X-Custom": "val"}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := httpHeadersFromMap(tt.input)
			if len(got) != tt.want {
				t.Errorf("httpHeadersFromMap() returned %d headers, want %d", len(got), tt.want)
			}
			for _, h := range got {
				if tt.input[h.HeaderName] != h.HeaderContent {
					t.Errorf("header %q = %q, want %q", h.HeaderName, h.HeaderContent, tt.input[h.HeaderName])
				}
			}
		})
	}
}

func TestHttpHeadersToMap(t *testing.T) {
	tests := []struct {
		name  string
		input []HttpHeader
		want  int
	}{
		{"nil slice", nil, 0},
		{"empty slice", []HttpHeader{}, 0},
		{"single header", []HttpHeader{{HeaderName: "Auth", HeaderContent: "Bearer x"}}, 1},
		{"multiple headers", []HttpHeader{
			{HeaderName: "Auth", HeaderContent: "Bearer x"},
			{HeaderName: "X-Custom", HeaderContent: "val"},
		}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := httpHeadersToMap(tt.input)
			if len(got) != tt.want {
				t.Errorf("httpHeadersToMap() returned %d entries, want %d", len(got), tt.want)
			}
			for _, h := range tt.input {
				if got[h.HeaderName] != h.HeaderContent {
					t.Errorf("map[%q] = %q, want %q", h.HeaderName, got[h.HeaderName], h.HeaderContent)
				}
			}
		})
	}
}

func TestHttpHeadersRoundTrip(t *testing.T) {
	original := map[string]string{
		"Authorization": "Bearer token123",
		"X-Request-Id":  "abc-def",
	}
	headers := httpHeadersFromMap(original)
	result := httpHeadersToMap(headers)
	for k, v := range original {
		if result[k] != v {
			t.Errorf("roundtrip: key %q = %q, want %q", k, result[k], v)
		}
	}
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
	ar, err := d.Prompt("Please start with a string 'FINAL SCORE:' and give a number", PromptOpts(feedbackStyle()))
	if err != nil {
		t.Fatalf("AskQuestion() error: %v", err)
	}
	answer := ar.Response()
	if !strings.Contains(answer, "FINAL SCORE:") {
		t.Errorf("expected FINAL SCORE in answer, got: %s", answer)
	}
}

func TestDummyAgentAskQuestionGeneral(t *testing.T) {
	d := newDummyAgent()
	ar, err := d.Prompt("What is 2+2?", PromptOpts(feedbackStyle()))
	if err != nil {
		t.Fatalf("AskQuestion() error: %v", err)
	}
	answer := ar.Response()
	if answer == "" {
		t.Error("expected non-empty answer")
	}
}

func TestDummyAgentRunTaskInADirectory(t *testing.T) {
	d := newDummyAgent()
	ar, err := d.Prompt("do something", PromptOptsInDir("/tmp", feedbackStyle()))
	if err != nil {
		t.Fatalf("RunTaskInADirectory() error: %v", err)
	}
	answer := ar.Response()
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

func TestCursorAgentName(t *testing.T) {
	c := newCursorAgent()
	if c.Name() != "Cursor" {
		t.Errorf("Name() = %q, want %q", c.Name(), "Cursor")
	}
}

func TestParseCursorPrintOutputWithUsage(t *testing.T) {
	raw := []byte(`{"type":"result","subtype":"success","is_error":false,"duration_ms":100,"result":"hello","usage":{"inputTokens":10,"outputTokens":20,"cacheReadTokens":5,"cacheWriteTokens":7}}`)
	text, stats := parseCursorPrintOutput(raw, 123*time.Millisecond)
	if text != "hello" {
		t.Fatalf("text = %q, want %q", text, "hello")
	}
	if stats.Duration() != 123*time.Millisecond {
		t.Fatalf("duration = %v, want 123ms", stats.Duration())
	}
	if got, want := stats.InputTokens(), 10; got != want {
		t.Fatalf("InputTokens() = %d, want %d", got, want)
	}
	if got, want := stats.OutputTokens(), 20; got != want {
		t.Fatalf("OutputTokens() = %d, want %d", got, want)
	}
	if got, want := stats.CacheReadTokens(), 5; got != want {
		t.Fatalf("CacheReadTokens() = %d, want %d", got, want)
	}
	if got, want := stats.CacheWriteTokens(), 7; got != want {
		t.Fatalf("CacheWriteTokens() = %d, want %d", got, want)
	}
	if stats.CostUsd() != 0 {
		t.Fatalf("CostUsd() = %v, want 0", stats.CostUsd())
	}
}

func TestParseCursorPrintOutputFallback(t *testing.T) {
	raw := []byte("plain text response")
	text, stats := parseCursorPrintOutput(raw, time.Second)
	if text != "plain text response" {
		t.Fatalf("text = %q, want plain text", text)
	}
	if stats.Duration() != time.Second {
		t.Fatalf("duration = %v, want 1s", stats.Duration())
	}
	if stats.InputTokens() <= 0 {
		t.Fatalf("expected placeholder InputTokens > 0, got %d", stats.InputTokens())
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

func TestCopilotAgentName(t *testing.T) {
	c := newCopilotAgent()
	if c.Name() != "Github Copilot" {
		t.Errorf("Name() = %q", c.Name())
	}
}

func TestCopilotSharePathForCallAddsTimestampAndLogExtension(t *testing.T) {
	base := filepath.FromSlash("./agent-logs/darwin/basic-suite")
	got := copilotSharePathForCall(base, time.Date(2026, time.July, 3, 16, 23, 45, 123456000, time.UTC))
	want := filepath.FromSlash("./agent-logs/darwin/basic-suite-20260703-162345-123456000.log")
	if got != want {
		t.Fatalf("share path %q missing expected value %q", got, want)
	}
	if !strings.HasSuffix(got, ".log") {
		t.Fatalf("share path %q missing .log suffix", got)
	}
}

func TestCopilotSharePathForCallPreservesExtension(t *testing.T) {
	base := filepath.FromSlash("./agent-logs/darwin/basic-suite.txt")
	got := copilotSharePathForCall(base, time.Date(2026, time.July, 3, 16, 23, 45, 0, time.UTC))
	want := filepath.FromSlash("./agent-logs/darwin/basic-suite-20260703-162345-000000000.txt")
	if got != want {
		t.Fatalf("share path %q missing expected value %q", got, want)
	}
	if !strings.HasSuffix(got, ".txt") {
		t.Fatalf("share path %q should preserve .txt suffix", got)
	}
}

func TestResolveAgentPathUsesWorkingDirectoryForRelativePaths(t *testing.T) {
	got := resolveAgentPath(filepath.FromSlash("./agent-logs/darwin/basic-suite.log"), "/tmp/project")
	want := filepath.Join("/tmp/project", filepath.FromSlash("./agent-logs/darwin/basic-suite.log"))
	if got != want {
		t.Fatalf("resolveAgentPath() = %q, want %q", got, want)
	}
}

func TestResolveAgentPathLeavesAbsolutePathsUnchanged(t *testing.T) {
	abs := filepath.Join("/tmp/project", "agent-logs", "darwin", "basic-suite.log")
	if got := resolveAgentPath(abs, "/other"); got != abs {
		t.Fatalf("resolveAgentPath() = %q, want %q", got, abs)
	}
}

func TestPrepareCopilotSharePathCreatesDirectoryInWorkingDirectory(t *testing.T) {
	workingDir := t.TempDir()
	got, err := prepareCopilotSharePath(filepath.FromSlash("./agent-logs/darwin/basic-suite"), workingDir, time.Date(2026, time.July, 3, 16, 23, 45, 0, time.UTC))
	if err != nil {
		t.Fatalf("prepareCopilotSharePath() error: %v", err)
	}
	if !filepath.IsAbs(got) {
		t.Fatalf("prepareCopilotSharePath() should return absolute path when workingDir is set, got %q", got)
	}
	if _, err := os.Stat(filepath.Dir(got)); err != nil {
		t.Fatalf("expected directory %q to exist: %v", filepath.Dir(got), err)
	}
	if !strings.HasPrefix(got, filepath.Join(workingDir, "agent-logs", "darwin", "basic-suite-20260703-162345-000000000-")) {
		t.Fatalf("unexpected share path %q", got)
	}
	if !strings.HasSuffix(got, ".log") {
		t.Fatalf("expected .log suffix in %q", got)
	}
	if _, err := os.Stat(got); err != nil {
		t.Fatalf("expected reserved share file %q to exist: %v", got, err)
	}
}

func TestPrepareCopilotSharePathCreatesUniqueFilesForSameBase(t *testing.T) {
	workingDir := t.TempDir()
	now := time.Date(2026, time.July, 3, 16, 23, 45, 0, time.UTC)
	path1, err := prepareCopilotSharePath(filepath.FromSlash("./agent-logs/darwin/basic-suite"), workingDir, now)
	if err != nil {
		t.Fatalf("first prepareCopilotSharePath() error: %v", err)
	}
	path2, err := prepareCopilotSharePath(filepath.FromSlash("./agent-logs/darwin/basic-suite"), workingDir, now)
	if err != nil {
		t.Fatalf("second prepareCopilotSharePath() error: %v", err)
	}
	if path1 == path2 {
		t.Fatalf("expected distinct share paths, got %q", path1)
	}
}

func TestCopilotPromptArgsIncludesPreparedSharePath(t *testing.T) {
	c := newCopilotAgent()
	opts := PromptOptsInDir("/tmp/project", feedbackStyle())
	opts.SharePath = filepath.FromSlash("./agent-logs/darwin/basic-suite-20260703-162345-123456000.log")

	args := c.promptArgs("inspect repo", opts)
	joined := strings.Join(args, "\n")
	if !strings.Contains(joined, "--share\n"+opts.SharePath) {
		t.Fatalf("prompt args missing share path: %v", args)
	}
	if !strings.Contains(joined, "-p\ninspect repo") {
		t.Fatalf("prompt args missing prompt payload: %v", args)
	}
}

func TestCopilotPromptArgsPrefersResumeOverContinue(t *testing.T) {
	c := newCopilotAgent()
	opts := PromptOptsContinue("/tmp/project", feedbackStyle())
	opts.SessionID = "session-123"

	args := c.promptArgs("inspect repo", opts)
	joined := strings.Join(args, "\n")
	if !strings.Contains(joined, "--resume=session-123") {
		t.Fatalf("prompt args missing resume: %v", args)
	}
	if strings.Contains(joined, "--continue") {
		t.Fatalf("prompt args should not include --continue when session id is set: %v", args)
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

func TestOpenCodeAgentName(t *testing.T) {
	c := newOpenCodeAgent()
	if c.Name() != "Open Code" {
		t.Errorf("Name() = %q", c.Name())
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

func TestCodexAgentName(t *testing.T) {
	c := newCodexAgent()
	if c.Name() != "Codex" {
		t.Errorf("Name() = %q", c.Name())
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

func TestClaudeAgentName(t *testing.T) {
	c := newClaudeAgent()
	if c.Name() != "Claude" {
		t.Errorf("Name() = %q", c.Name())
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
	ar, err := c.Prompt("test", PromptOpts(feedbackStyle()))
	if err != nil {
		t.Fatalf("AskQuestion() error: %v", err)
	}
	answer := ar.Response()
	if answer != "" {
		t.Errorf("expected empty string, got %q", answer)
	}
}

func TestClaudeRunTaskInADirectory(t *testing.T) {
	c := newClaudeAgent()
	ar, err := c.Prompt("test", PromptOptsInDir("/tmp", feedbackStyle()))
	if err != nil {
		t.Fatalf("RunTaskInADirectory() error: %v", err)
	}
	answer := ar.Response()
	if answer != "" {
		t.Errorf("expected empty string, got %q", answer)
	}
}

func TestGetAgentCLIInfoUnknown(t *testing.T) {
	_, err := GetAgentCLIInfo("nonexistent-agent-9999")
	if err == nil {
		t.Fatal("GetAgentCLIInfo(unknown) should error")
	}
}

func TestGetAgentCLIInfoOpenCodeEnvVars(t *testing.T) {
	info, err := GetAgentCLIInfo(OPENCODE)
	if err != nil {
		t.Fatalf("GetAgentCLIInfo(opencode): %v", err)
	}
	if len(info.EnvVars) != 3 {
		t.Fatalf("len(EnvVars) = %d, want 3", len(info.EnvVars))
	}
	names := make(map[string]bool)
	for _, ev := range info.EnvVars {
		names[ev.Name] = true
		if ev.Required {
			t.Errorf("OpenCode SILABS vars should not be marked required (setup skips when unset): %s", ev.Name)
		}
	}
	for _, want := range []string{"SILABS_LITELLM_TOKEN", "SILABS_LITELLM_SERVER", "SILABS_LITELLM_MODEL"} {
		if !names[want] {
			t.Errorf("missing env var doc %q", want)
		}
	}
}

func TestGetAgentCLIInfoDummyNoEnvVars(t *testing.T) {
	info, err := GetAgentCLIInfo(DUMMY)
	if err != nil {
		t.Fatalf("GetAgentCLIInfo(dummy): %v", err)
	}
	if len(info.EnvVars) != 0 {
		t.Errorf("dummy agent should have no EnvVars in Gavel, got %d", len(info.EnvVars))
	}
}

func TestGetAgentCLIInfoCursorCopilotAuthEnv(t *testing.T) {
	t.Run("cursor", func(t *testing.T) {
		info, err := GetAgentCLIInfo(CURSOR)
		if err != nil {
			t.Fatalf("GetAgentCLIInfo(cursor): %v", err)
		}
		if len(info.EnvVars) != 2 {
			t.Fatalf("len(EnvVars) = %d, want 2", len(info.EnvVars))
		}
		byName := make(map[string]EnvVarDoc, len(info.EnvVars))
		for _, ev := range info.EnvVars {
			byName[ev.Name] = ev
		}
		api, ok := byName["CURSOR_API_KEY"]
		if !ok {
			t.Fatal("missing CURSOR_API_KEY env var doc")
		}
		if !api.Required {
			t.Error("CURSOR_API_KEY should be Required")
		}
		model, ok := byName["CURSOR_MODEL"]
		if !ok {
			t.Fatal("missing CURSOR_MODEL env var doc")
		}
		if model.Required {
			t.Error("CURSOR_MODEL should not be Required")
		}
	})
	t.Run("copilot", func(t *testing.T) {
		info, err := GetAgentCLIInfo(COPILOT)
		if err != nil {
			t.Fatalf("GetAgentCLIInfo(copilot): %v", err)
		}
		if len(info.EnvVars) != 2 {
			t.Fatalf("len(EnvVars) = %d, want 2", len(info.EnvVars))
		}
		byName := make(map[string]EnvVarDoc, len(info.EnvVars))
		for _, ev := range info.EnvVars {
			byName[ev.Name] = ev
		}
		tok, ok := byName["COPILOT_GITHUB_TOKEN"]
		if !ok {
			t.Fatal("missing COPILOT_GITHUB_TOKEN env var doc")
		}
		if !tok.Required {
			t.Error("COPILOT_GITHUB_TOKEN should be Required")
		}
		model, ok := byName["COPILOT_MODEL"]
		if !ok {
			t.Fatal("missing COPILOT_MODEL env var doc")
		}
		if model.Required {
			t.Error("COPILOT_MODEL should not be Required")
		}
	})
}

func TestRunCommandCombinedOutputCapturesWithoutStream(t *testing.T) {
	cmd := exec.Command("sh", "-c", "printf 'hello' 1>&2; printf 'world'")
	out, err := runCommandCombinedOutput(cmd, false, 0)
	if err != nil {
		t.Fatalf("runCommandCombinedOutput() error: %v", err)
	}
	if got := string(out); got != "helloworld" {
		t.Fatalf("runCommandCombinedOutput() = %q, want %q", got, "helloworld")
	}
}

func TestRunCommandCombinedOutputMixedStreamsNoDeadlock(t *testing.T) {
	t.Parallel()
	script := `i=0; while [ $i -lt 500 ]; do printf 'out-%s\n' $i; printf 'err-%s\n' $i 1>&2; i=$((i+1)); done`
	cmd := exec.Command("sh", "-c", script)
	done := make(chan error, 1)
	var out []byte
	go func() {
		var err error
		out, err = runCommandCombinedOutput(cmd, true, 0)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("runCommandCombinedOutput() error: %v", err)
		}
		if len(out) < 5000 {
			t.Fatalf("runCommandCombinedOutput() captured %d bytes, want substantial mixed output", len(out))
		}
	case <-time.After(10 * time.Second):
		t.Fatal("runCommandCombinedOutput() deadlocked on mixed stdout/stderr")
	}
}

func TestRunCommandCombinedOutputTimeout(t *testing.T) {
	cmd := exec.Command("sleep", "10")
	start := time.Now()
	_, err := runCommandCombinedOutput(cmd, false, 100*time.Millisecond)
	if err == nil {
		t.Fatal("runCommandCombinedOutput() expected timeout error")
	}
	if !errors.Is(err, ErrAgentTimeout) {
		t.Fatalf("runCommandCombinedOutput() error = %v, want ErrAgentTimeout", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("timeout took too long: %s", elapsed)
	}
}

func TestShouldStreamAgentOutput(t *testing.T) {
	if ShouldStreamAgentOutput(nil) {
		t.Fatal("nil style should not stream")
	}
	if ShouldStreamAgentOutput(&w_go.FeedbackStyle{Quiet: true}) {
		t.Fatal("quiet style should not stream")
	}
	if !ShouldStreamAgentOutput(&w_go.FeedbackStyle{Quiet: false}) {
		t.Fatal("non-quiet style should stream")
	}
}
