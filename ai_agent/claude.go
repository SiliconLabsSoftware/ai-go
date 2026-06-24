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
	"time"

	"github.com/SiliconLabsSoftware/util-go/w_dev"
	"github.com/SiliconLabsSoftware/util-go/w_go"
)

const claudeSetupUrl = "https://claude.ai/install.sh"

type ClaudeAgent struct {
	name  string
	agent AvailableAgent
}

type claudeAgentResponse struct {
	response string
	stats    AgentStatistics
}

func (r claudeAgentResponse) Response() string { return r.response }

func claudeBinaryPath() string {
	return collectBinaryPath("~/.local/bin/", "claude")
}

func (c *ClaudeAgent) runAgentWithArguments(f *w_go.FeedbackStyle, workingDir string, timeout time.Duration, args ...string) (out []byte, elapsed time.Duration, err error) {
	if f != nil && !f.Quiet {
		fmt.Printf("%s Running Claude CLI agent: %s %s\n", f.Emoji(w_go.EmojiBee), claudeBinaryPath(), strings.Join(args, " "))
	}
	cmd := exec.Command(claudeBinaryPath(), args...)
	if workingDir != "" {
		cmd.Dir = workingDir
	}
	// Now set the environment:
	//   - use the base environment.
	//   - if SILABS_LITELLM_SERVER exists, then set the ANTHROPIC_BASE_URL to the same value.
	//   - if SILABS_LITELLM_TOKEN exists, then set the ANTHROPIC_AUTH_TOKEN to the same value.
	env := os.Environ()
	if server := os.Getenv("SILABS_LITELLM_SERVER"); server != "" {
		env = append(env, "ANTHROPIC_BASE_URL="+server)
	}
	if token := os.Getenv("SILABS_LITELLM_TOKEN"); token != "" {
		env = append(env, "ANTHROPIC_AUTH_TOKEN="+token)
	}
	cmd.Env = env

	start := time.Now()
	out, err = runCommandCombinedOutput(cmd, ShouldStreamAgentOutput(f), timeout)
	elapsed = time.Since(start)
	return out, elapsed, err
}

func (r claudeAgentResponse) Statistics() AgentStatistics {
	return r.stats
}

func (c *ClaudeAgent) ConfiguredAgent() AvailableAgent {
	return c.agent
}

func (c *ClaudeAgent) Prompt(prompt string, opts PromptOptions) (AgentResponse, error) {
	start := time.Now()
	return claudeAgentResponse{response: "", stats: NewAgentStatistics(time.Since(start))}, nil
}

func (c *ClaudeAgent) Name() string {
	return c.name
}

func (c *ClaudeAgent) Setup(f *w_go.FeedbackStyle) error {
	return w_dev.CurlAndPipeToShell(claudeSetupUrl)
}

func (*ClaudeAgent) PathAddition() string {
	return ""
}

func (c *ClaudeAgent) Version() (string, error) {
	out, _, err := c.runAgentWithArguments(nil, "", 0, "-v")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// claudeConfigPath returns the user Claude config path (~/.claude.json).
// User-scoped MCP servers are stored in the top-level mcpServers field.
func claudeConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude.json"), nil
}

func (c *ClaudeAgent) ListMcpServers() ([]*McpServer, error) {
	path, err := claudeConfigPath()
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
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	mcpVal, ok := root["mcpServers"]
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
		typ, _ := entry["type"].(string)
		switch typ {
		case "http":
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
			}
		case "stdio":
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
	}
	return out, nil
}

func (c *ClaudeAgent) AddMcpServer(name string, server *McpServer) error {
	key := name
	if server.Name != "" {
		key = server.Name
	}
	if key == "" {
		return fmt.Errorf("MCP server name is required")
	}
	path, err := claudeConfigPath()
	if err != nil {
		return err
	}

	var root map[string]interface{}
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil {
		if err := json.Unmarshal(data, &root); err != nil {
			return err
		}
	}
	if root == nil {
		root = make(map[string]interface{})
	}
	mcpVal, _ := root["mcpServers"]
	mcpMap, _ := mcpVal.(map[string]interface{})
	if mcpMap == nil {
		mcpMap = make(map[string]interface{})
		root["mcpServers"] = mcpMap
	}

	var entry map[string]interface{}
	switch server.Type {
	case HTTP:
		entry = map[string]interface{}{
			"type": "http",
			"url":  server.Url,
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
			"type":    "stdio",
			"command": parts[0],
			"args":    parts[1:],
		}
	default:
		return fmt.Errorf("unsupported MCP server type: %s", server.Type)
	}
	mcpMap[key] = entry

	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, out, 0644)
}

func (c *ClaudeAgent) ListModels() ([]string, error) {
	return nil, ErrNotImplemented
}

func (c *ClaudeAgent) GetDefaultModel() (string, error) {
	return "", ErrNotImplemented
}

func (c *ClaudeAgent) SetDefaultModel(model string) error {
	return ErrNotImplemented
}

func claudeAgentEnvVarDocs() []EnvVarDoc {
	return []EnvVarDoc{
		{
			Name:        "SILABS_LITELLM_TOKEN",
			Required:    false,
			Description: "If set when auth.json is missing, `gavel agent setup` writes it into OpenCode auth.json (silabs-litellm API key). If unset, setup skips that step.",
		},
		{
			Name:        "SILABS_LITELLM_SERVER",
			Required:    false,
			Description: "Together with SILABS_LITELLM_MODEL, used when ~/.config/opencode/opencode.json is missing to write a default LiteLLM/OpenAI-compatible provider block during setup.",
		},
		{
			Name:        "SILABS_LITELLM_MODEL",
			Required:    false,
			Description: "Model id for that default provider block; both SILABS_LITELLM_SERVER and this must be set for the config file to be written. If either is unset, setup skips that step.",
		},
	}

}

func claudeAgentSummary() string {
	return "Integrates with the Anthropic Claude CLI (`claude` binary) for version, setup, and MCP configuration. Prompt execution is not yet wired in Gavel."
}

func claudeAgentNotes() string {
	return "Gavel does not read Claude-specific environment variables. MCP and CLI configuration use ~/.claude.json as implemented in this codebase."
}

func activateClaudeAgent(ca AvailableAgent) InstalledAgent {
	x := &ClaudeAgent{
		name:  "Claude",
		agent: ca,
	}
	return x
}
