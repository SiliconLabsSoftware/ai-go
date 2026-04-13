/*
Copyright © 2026 Silicon Labs
Author: timotej.ecimovic@silabs.com
*/

package ai_agent

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/SiliconLabsSoftware/util-go/w_dev"
	"github.com/SiliconLabsSoftware/util-go/w_go"
)

// This file contains Cursor integrations.

const cursorSetupUrl = "https://cursor.com/install"

type CursorAgent struct {
	name            string
	configuredAgent ConfiguredAgent
}

func (c *CursorAgent) ConfiguredAgent() ConfiguredAgent {
	return c.configuredAgent
}

func (c *CursorAgent) Prompt(prompt string, workingDirectory string, f *w_go.FeedbackStyle) (string, error) {
	// We pass in --trust which automatically trusts this directory.
	args := []string{"--trust", "--approve-mcps"}
	args = append(args, cursorModelCLIArgs()...)
	args = append(args, "-p", prompt)
	cmd := exec.Command(c.configuredAgent.Binary, args...)
	if workingDirectory != "" {
		cmd.Dir = workingDirectory
	}
	fmt.Printf("%s Running Cursor CLI agent: %s %s\n", f.Emoji(w_go.EmojiBee), c.configuredAgent.Binary, strings.Join(args, " "))
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), err
	}
	return string(out), nil
}

func (c *CursorAgent) Name() string {
	return c.name
}

func (c *CursorAgent) Setup(f *w_go.FeedbackStyle) error {
	return w_dev.CurlAndPipeToShell(cursorSetupUrl)
}

func (c *CursorAgent) Version() (string, error) {
	fullCmd, err := c.configuredAgent.FullPathBinary()
	if err != nil {
		return "", err
	}
	cmd := exec.Command(fullCmd, "-v")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// cursorMcpConfig matches the structure of ~/.cursor/mcp.json
type cursorMcpConfig struct {
	McpServers map[string]cursorMcpServerEntry `json:"mcpServers"`
}

type cursorMcpServerEntry struct {
	URL     string            `json:"url"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Headers map[string]string `json:"headers,omitempty"`
}

func (c *CursorAgent) ListMcpServers() ([]*McpServer, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(home, ".cursor", "mcp.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []*McpServer{}, nil
		}
		return nil, err
	}
	var cfg cursorMcpConfig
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

func (c *CursorAgent) AddMcpServer(name string, server *McpServer) error {
	key := name
	if server.Name != "" {
		key = server.Name
	}
	if key == "" {
		return fmt.Errorf("MCP server name is required")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	cursorDir := filepath.Join(home, ".cursor")
	path := filepath.Join(cursorDir, "mcp.json")

	var cfg cursorMcpConfig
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
		cfg.McpServers = make(map[string]cursorMcpServerEntry)
	}

	var entry cursorMcpServerEntry
	switch server.Type {
	case HTTP:
		entry = cursorMcpServerEntry{URL: server.Url, Headers: httpHeadersToMap(server.HttpHeaders)}
	case STDIN:
		entry = cursorMcpServerEntry{Command: server.Command}
	default:
		return fmt.Errorf("unsupported MCP server type: %s", server.Type)
	}
	cfg.McpServers[key] = entry

	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cursorDir, 0755); err != nil {
		return err
	}
	return os.WriteFile(path, out, 0644)
}

// cursorModelCLIArgs returns extra argv fragments for the Cursor CLI when CURSOR_MODEL is set.
func cursorModelCLIArgs() []string {
	m := strings.TrimSpace(os.Getenv("CURSOR_MODEL"))
	if m == "" {
		return nil
	}
	return []string{"--model", m}
}

func cursorAgentEnvVarDocs() []EnvVarDoc {
	return []EnvVarDoc{
		{
			Name:        "CURSOR_API_KEY",
			Required:    true,
			Description: "API key for the Cursor CLI. Gavel does not read this variable in Go code; it must be present in the process environment so the spawned `agent` binary can authenticate (for example in CI).",
		},
		{
			Name:        "CURSOR_MODEL",
			Required:    false,
			Description: "If set, Gavel passes `--model <value>` to the Cursor `agent` binary on each prompt. Unset leaves the CLI default model.",
		},
	}
}

func cursorAgentSummary() string {
	return "Invokes the Cursor CLI (`agent` binary) with directory trust and MCP approval flags to run non-interactive prompts against a project directory."
}

func cursorAgentNotes() string {
	return "Set CURSOR_API_KEY for non-interactive authentication when running through Gavel (for example in CI). Gavel forwards the current environment to the Cursor CLI. Interactive login may still be an option when working locally; see vendor documentation at the URL above."
}

func activateCursorAgent(ca ConfiguredAgent) ActiveAgent {
	x := &CursorAgent{
		name:            "Cursor",
		configuredAgent: ca,
	}
	return x
}
