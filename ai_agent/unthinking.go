// SPDX-License-Identifier: Zlib
//
// Copyright (c) 2026 Silicon Labs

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

// UnthinkingAgent is a test endpoint for cases where no LLM is present.
// It returns canned responses without calling an external CLI or model.
type UnthinkingAgent struct {
	name  string
	agent AvailableAgent
}

type unthinkingAgentResponse struct {
	response string
	stats    AgentStatistics
}

func (r unthinkingAgentResponse) Response() string { return r.response }

func (r unthinkingAgentResponse) Statistics() AgentStatistics {
	return r.stats
}

func (d *UnthinkingAgent) ConfiguredAgent() AvailableAgent {
	return d.agent
}

func (d *UnthinkingAgent) Prompt(task string, opts PromptOptions) (AgentResponse, error) {
	start := time.Now()
	if strings.Contains(task, "start with a string 'FINAL SCORE:'") {
		score := rand.Intn(10) + 1
		text := fmt.Sprintf("Unthinking test endpoint: returning a random score.\n FINAL SCORE: %d\n", score)
		return unthinkingAgentResponse{response: text, stats: NewAgentStatistics(time.Since(start))}, nil
	}
	return unthinkingAgentResponse{
		response: "Unthinking test endpoint: no LLM is configured. This agent returns canned responses for CI and local tests.",
		stats:    NewAgentStatistics(time.Since(start)),
	}, nil
}

func (d *UnthinkingAgent) Name() string {
	return d.name
}

func (*UnthinkingAgent) PathAddition() string {
	return ""
}

func (d *UnthinkingAgent) Version() (string, error) {
	return "0.0.1", nil
}

func (c *UnthinkingAgent) Setup(f *w_go.FeedbackStyle) error {
	f.Printf("There is no setup for the %s agent.\n", c.name)
	return nil
}

// unthinkingMcpConfig matches the structure of ~/.silabs/.unthinking/mcp.json (same format as ~/.cursor/mcp.json).
type unthinkingMcpConfig struct {
	McpServers map[string]unthinkingMcpServerEntry `json:"mcpServers"`
}

type unthinkingMcpServerEntry struct {
	URL     string            `json:"url"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Headers map[string]string `json:"headers,omitempty"`
}

func unthinkingMcpPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".silabs", ".unthinking", "mcp.json"), nil
}

func (d *UnthinkingAgent) ListMcpServers() ([]*McpServer, error) {
	path, err := unthinkingMcpPath()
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
	var cfg unthinkingMcpConfig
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

func (d *UnthinkingAgent) AddMcpServer(name string, server *McpServer) error {
	key := name
	if server.Name != "" {
		key = server.Name
	}
	if key == "" {
		return fmt.Errorf("MCP server name is required")
	}
	path, err := unthinkingMcpPath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)

	var cfg unthinkingMcpConfig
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
		cfg.McpServers = make(map[string]unthinkingMcpServerEntry)
	}

	var entry unthinkingMcpServerEntry
	switch server.Type {
	case HTTP:
		entry = unthinkingMcpServerEntry{URL: server.Url, Headers: httpHeadersToMap(server.HttpHeaders)}
	case STDIN:
		entry = unthinkingMcpServerEntry{Command: server.Command}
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

func (d *UnthinkingAgent) ListModels() ([]string, error) {
	return nil, ErrNotImplemented
}

func (d *UnthinkingAgent) GetDefaultModel() (string, error) {
	return "", ErrNotImplemented
}

func (d *UnthinkingAgent) SetDefaultModel(model string) error {
	return ErrNotImplemented
}

func unthinkingAgentEnvVarDocs() []EnvVarDoc {
	return nil
}

func unthinkingAgentSummary() string {
	return "Test endpoint for cases where no LLM is present. Returns canned responses without calling an external CLI or model; used for CI and local suite runs without AI credentials."
}

func unthinkingAgentNotes() string {
	return "No external tools, credentials, or network calls are involved. Configuration for MCP test helpers lives under ~/.silabs/.unthinking/."
}

func activateUnthinkingAgent(ca AvailableAgent) InstalledAgent {
	x := &UnthinkingAgent{
		name:  "Unthinking",
		agent: ca,
	}
	return x
}
