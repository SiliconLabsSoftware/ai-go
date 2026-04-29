/*
Copyright © 2026 Silicon Labs
Author: timotej.ecimovic@silabs.com
*/

package ai_agent

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/SiliconLabsSoftware/util-go/w_dev"
	"github.com/SiliconLabsSoftware/util-go/w_go"

	"github.com/pelletier/go-toml/v2"
)

type CodexAgent struct {
	name            string
	configuredAgent ConfiguredAgent
}

func (c *CodexAgent) ConfiguredAgent() ConfiguredAgent {
	return c.configuredAgent
}

func (c *CodexAgent) Prompt(prompt string, workingDir string, f *w_go.FeedbackStyle) (string, error) {

	cmd := exec.Command("npx", c.configuredAgent.Binary, "exec", prompt)
	if workingDir != "" {
		cmd.Dir = workingDir
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), err
	}
	return string(out), nil
}

func (c *CodexAgent) Name() string {
	return c.name
}

func (c *CodexAgent) Setup(f *w_go.FeedbackStyle) error {
	w_dev.NpmInstall("@openai/codex")

	// Ensure local node_modules directory exists because some npm operations expect it.
	if err := os.MkdirAll("node_modules", 0o755); err != nil {
		return err
	}

	cmd := exec.Command("npm", "install", "@openai/codex")
	out, err := cmd.CombinedOutput()
	f.Printf("%s\n", string(out))
	if err != nil {
		return err
	}
	return nil
}

func (c *CodexAgent) Version() (string, error) {
	fullCmd, err := c.configuredAgent.FullPathBinary()
	if err != nil {
		return "", err
	}

	cmd := exec.Command("npx", fullCmd, "--version")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// codexConfigPath returns the user Codex config path (~/.codex/config.toml).
func codexConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".codex", "config.toml"), nil
}

func (c *CodexAgent) ListMcpServers() ([]*McpServer, error) {
	path, err := codexConfigPath()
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
	var root map[string]interface{}
	if err := toml.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	mcpVal, ok := root["mcp_servers"]
	if !ok || mcpVal == nil {
		return []*McpServer{}, nil
	}
	mcpMap, ok := mcpVal.(map[string]interface{})
	if !ok {
		return []*McpServer{}, nil
	}
	var out []*McpServer
	for name, entryVal := range mcpMap {
		entry, ok := entryVal.(map[string]interface{})
		if !ok {
			continue
		}
		if url, _ := entry["url"].(string); url != "" {
			s := &McpServer{Name: name, Type: HTTP, Url: url}
			if hdrs, ok := entry["headers"].(map[string]interface{}); ok {
				flat := make(map[string]string, len(hdrs))
				for k, v := range hdrs {
					if sv, ok := v.(string); ok {
						flat[k] = sv
					}
				}
				s.HttpHeaders = httpHeadersFromMap(flat)
			}
			out = append(out, s)
			continue
		}
		if cmd, _ := entry["command"].(string); cmd != "" {
			var args []string
			if argsVal, ok := entry["args"].([]interface{}); ok {
				for _, v := range argsVal {
					if s, ok := v.(string); ok {
						args = append(args, s)
					}
				}
			}
			fullCmd := cmd
			if len(args) > 0 {
				fullCmd = cmd + " " + strings.Join(args, " ")
			}
			out = append(out, &McpServer{Name: name, Type: STDIN, Command: fullCmd})
		}
	}
	return out, nil
}

func (c *CodexAgent) AddMcpServer(name string, server *McpServer) error {
	key := name
	if server.Name != "" {
		key = server.Name
	}
	if key == "" {
		return fmt.Errorf("MCP server name is required")
	}
	path, err := codexConfigPath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)

	var root map[string]interface{}
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil {
		if err := toml.Unmarshal(data, &root); err != nil {
			return err
		}
	}
	if root == nil {
		root = make(map[string]interface{})
	}
	mcpVal, _ := root["mcp_servers"]
	mcpMap, _ := mcpVal.(map[string]interface{})
	if mcpMap == nil {
		mcpMap = make(map[string]interface{})
		root["mcp_servers"] = mcpMap
	}

	var entry map[string]interface{}
	switch server.Type {
	case HTTP:
		entry = map[string]interface{}{
			"url": server.Url,
		}
		if h := httpHeadersToMap(server.HttpHeaders); h != nil {
			entry["headers"] = h
		}
	case STDIN:
		cmd := strings.TrimSpace(server.Command)
		if cmd == "" {
			return fmt.Errorf("MCP server command is required for stdio type")
		}
		parts := strings.Split(cmd, " ")
		entry = map[string]interface{}{
			"command": parts[0],
			"args":    parts[1:],
		}
	default:
		return fmt.Errorf("unsupported MCP server type: %s", server.Type)
	}
	mcpMap[key] = entry

	out, err := toml.Marshal(root)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	return os.WriteFile(path, out, 0644)
}

func codexAgentEnvVarDocs() []EnvVarDoc {
	return nil
}

func codexAgentSummary() string {
	return "Runs OpenAI Codex via `npx codex exec`. Agent setup installs `@openai/codex` with npm in the current directory."
}

func codexAgentNotes() string {
	return "Gavel does not read API keys from the environment. Credential handling is performed by the Codex CLI and its configuration; see OpenAI Codex CLI documentation."
}

func activateCodexAgent(ca ConfiguredAgent) ActiveAgent {
	x := &CodexAgent{
		name:            "Codex",
		configuredAgent: ca,
	}
	return x
}
