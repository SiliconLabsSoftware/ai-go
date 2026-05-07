/*
Copyright © 2026 Silicon Labs
Author: timotej.ecimovic@silabs.com
*/

package ai_agent

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/SiliconLabsSoftware/util-go/w_go"
)

type DummyAgent struct {
	name  string
	agent AvailableAgent
}

type dummyAgentResponse struct {
	response string
	stats    AgentStatistics
}

func (r dummyAgentResponse) Response() string { return r.response }

func (r dummyAgentResponse) Statistics() AgentStatistics {
	return r.stats
}

func (d *DummyAgent) ConfiguredAgent() AvailableAgent {
	return d.agent
}

func (d *DummyAgent) Prompt(task string, directory string, f *w_go.FeedbackStyle) (AgentResponse, error) {
	start := time.Now()
	if strings.Contains(task, "start with a string 'FINAL SCORE:'") {
		score := rand.Intn(10) + 1
		text := fmt.Sprintf("Looks like you're asking me for a score, so I'll give you a random one:\n FINAL SCORE: %d\n", score)
		return dummyAgentResponse{response: text, stats: NewAgentStatistics(time.Since(start))}, nil
	}
	return dummyAgentResponse{
		response: "I don't really know. Why are you asking me this? I am a village idiot, so it's not likely you will get much help here!",
		stats:    NewAgentStatistics(time.Since(start)),
	}, nil
}

func (d *DummyAgent) Name() string {
	return d.name
}

func (*DummyAgent) PathAddition() string {
	return ""
}

func (d *DummyAgent) Version() (string, error) {
	return "0.0.1", nil
}

func (c *DummyAgent) Setup(f *w_go.FeedbackStyle) error {
	f.Printf("There is no setup for the %s agent.\n", c.name)
	return nil
}

// villageIdiotMcpConfig matches the structure of ~/.villageidiot/mcp.json (same format as ~/.cursor/mcp.json).
type villageIdiotMcpConfig struct {
	McpServers map[string]villageIdiotMcpServerEntry `json:"mcpServers"`
}

type villageIdiotMcpServerEntry struct {
	URL     string            `json:"url"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Headers map[string]string `json:"headers,omitempty"`
}

func villageIdiotMcpPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".villageidiot", "mcp.json"), nil
}

func (d *DummyAgent) ListMcpServers() ([]*McpServer, error) {
	path, err := villageIdiotMcpPath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []*McpServer{}, nil
		}
		return nil, err
	}
	var cfg villageIdiotMcpConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	var out []*McpServer
	for name, entry := range cfg.McpServers {
		if entry.URL != "" {
			out = append(out, &McpServer{Name: name, Type: HTTP, Url: entry.URL, HttpHeaders: httpHeadersFromMap(entry.Headers)})
			continue
		}
		if entry.Command != "" {
			cmd := entry.Command
			if len(entry.Args) > 0 {
				cmd = cmd + " " + strings.Join(entry.Args, " ")
			}
			out = append(out, &McpServer{Name: name, Type: STDIN, Command: cmd})
		}
	}
	return out, nil
}

func (d *DummyAgent) AddMcpServer(name string, server *McpServer) error {
	key := name
	if server.Name != "" {
		key = server.Name
	}
	if key == "" {
		return fmt.Errorf("MCP server name is required")
	}
	path, err := villageIdiotMcpPath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)

	var cfg villageIdiotMcpConfig
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil {
		if err := json.Unmarshal(data, &cfg); err != nil {
			return err
		}
	}
	if cfg.McpServers == nil {
		cfg.McpServers = make(map[string]villageIdiotMcpServerEntry)
	}

	var entry villageIdiotMcpServerEntry
	switch server.Type {
	case HTTP:
		entry = villageIdiotMcpServerEntry{URL: server.Url, Headers: httpHeadersToMap(server.HttpHeaders)}
	case STDIN:
		entry = villageIdiotMcpServerEntry{Command: server.Command}
	default:
		return fmt.Errorf("unsupported MCP server type: %s", server.Type)
	}
	cfg.McpServers[key] = entry

	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	return os.WriteFile(path, out, 0644)
}

func (d *DummyAgent) ListModels() ([]string, error) {
	return nil, ErrNotImplemented
}

func (d *DummyAgent) GetDefaultModel() (string, error) {
	return "", ErrNotImplemented
}

func (d *DummyAgent) SetDefaultModel(model string) error {
	return ErrNotImplemented
}

func dummyAgentEnvVarDocs() []EnvVarDoc {
	return nil
}

func dummyAgentSummary() string {
	return "A built-in test double that returns canned responses without calling an external CLI. Used for CI and local suite runs without AI credentials."
}

func dummyAgentNotes() string {
	return "No external tools or credentials are involved."
}

func activateDummyAgent(ca AvailableAgent) InstalledAgent {
	x := &DummyAgent{
		name:  "Village idiot",
		agent: ca,
	}
	return x
}
