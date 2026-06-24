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

const opencodeBinary = "opencode"

type OpenCodeAgent struct {
	name            string
	configuredAgent AvailableAgent
}

type opencodeAgentResponse struct {
	response string
	stats    AgentStatistics
}

func (r opencodeAgentResponse) Response() string { return r.response }

func (r opencodeAgentResponse) Statistics() AgentStatistics {
	return r.stats
}

func (c *OpenCodeAgent) ConfiguredAgent() AvailableAgent {
	return c.configuredAgent
}

func (c *OpenCodeAgent) Prompt(prompt string, opts PromptOptions) (AgentResponse, error) {
	args := []string{opencodeBinary, "run"}
	if opts.SessionID != "" {
		args = append(args, "--session", opts.SessionID)
	}
	if opts.ContinueSession {
		args = append(args, "--continue")
	}
	args = append(args, prompt)
	cmd := exec.Command("npx", args...)
	if opts.Directory != "" {
		cmd.Dir = opts.Directory
	}
	if opts.Style != nil {
		fmt.Printf("%s Running OpenCode agent: %s %s\n", opts.Style.Emoji(w_go.EmojiBee), opencodeBinary, strings.Join(args, " "))
	} else {
		fmt.Printf("Running OpenCode agent: %s %s\n", opencodeBinary, strings.Join(args, " "))
	}
	start := time.Now()
	out, err := runCommandCombinedOutput(cmd, ShouldStreamAgentOutput(opts.Style), opts.Timeout)
	dur := time.Since(start)
	resp := opencodeAgentResponse{response: string(out), stats: NewAgentStatistics(dur)}
	return resp, err
}

func (*OpenCodeAgent) PathAddition() string {
	return ""
}

func (c *OpenCodeAgent) Name() string {
	return c.name
}

func (c *OpenCodeAgent) Setup(f *w_go.FeedbackStyle) error {
	err := w_dev.NpmInstall("opencode-ai")
	if err != nil {
		return err
	}

	authPath, err := opencodeAuthPath()
	if err != nil {
		return err
	}
	// Create an empty auth.json file if it doesn't exist, to ensure that the user can safely run `opencode auth` without having to worry about missing files.
	if _, statErr := os.Stat(authPath); statErr != nil {
		if os.IsNotExist(statErr) {
			if err := os.MkdirAll(filepath.Dir(authPath), 0o755); err != nil {
				return err
			}
			token := os.Getenv("SILABS_LITELLM_TOKEN")
			if token == "" {
				fmt.Printf("SILABS_LITELLM_TOKEN environment variable is not present, skipping writing authorization file.")
			} else {
				defaultAuth := fmt.Sprintf(
					`{
  "silabs-litellm": {
    "type": "api",
    "key": "%s"
  }
}`, token)
				if err := os.WriteFile(authPath, []byte(defaultAuth+"\n"), 0o644); err != nil {
					return err
				}
			}
		} else {
			return statErr
		}
	}

	// After installation, ensure that the default configuration file exists at
	//   ~/.config/opencode/opencode.json
	// If the file (or its parent directories) do not exist yet, create them and
	// write a default configuration template so that other helpers expecting a
	// config file can safelopeny read/modify it.
	cfgPath, err := opencodeConfigPath()
	if err != nil {
		return err
	}
	// Create parent directory structure if necessary.
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		return err
	}
	// Only create the file if it does not already exist, to avoid clobbering any
	// user-specific configuration that might be present.
	if _, statErr := os.Stat(cfgPath); statErr != nil {
		if os.IsNotExist(statErr) {
			// Multiline raw string literal containing the default JSON
			litellmServer := os.Getenv("SILABS_LITELLM_SERVER")
			litellmModel := os.Getenv("SILABS_LITELLM_MODEL")
			if litellmServer != "" && litellmModel != "" {
				defaultCfgTemplate := `{
  "$schema": "https://opencode.ai/config.json",
  "provider": {
    "silabs-litellm": {
      "npm": "@ai-sdk/openai-compatible",
      "name": "Silabs LiteLLM",
      "options": {
        "baseURL": "%s"
      },
      "models": {
        "%s": {
          "name": "%s"
        }
      }
    }
  }
}`
				defaultCfg := fmt.Sprintf(defaultCfgTemplate, litellmServer, litellmModel, litellmModel)
				if writeErr := os.WriteFile(cfgPath, []byte(defaultCfg+"\n"), 0o644); writeErr != nil {
					return writeErr
				}
			} else {
				fmt.Printf("Warning: SILABS_LITELLM_SERVER and SILABS_LITELLM_MODEL environment variables are not set, skipping writing default OpenCode config\n")
			}
		} else {
			// Unexpected error accessing the file => propagate
			return statErr
		}
	}

	return nil
}

func (c *OpenCodeAgent) Version() (string, error) {
	return npxRunVersion(opencodeBinary)
}

func opencodeAuthPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share", "opencode", "auth.json"), nil
}

// opencodeConfigPath returns the global OpenCode config path (~/.config/opencode/opencode.json).
func opencodeConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "opencode", "opencode.json"), nil
}

func (c *OpenCodeAgent) ListMcpServers() ([]*McpServer, error) {
	path, err := opencodeConfigPath()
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
	mcpVal, ok := root["mcp"]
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
		case "remote":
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
		case "local":
			cmdVal := entry["command"]
			if arr, ok := cmdVal.([]interface{}); ok && len(arr) > 0 {
				parts := make([]string, 0, len(arr))
				for _, v := range arr {
					if s, ok := v.(string); ok {
						parts = append(parts, s)
					}
				}
				if len(parts) > 0 {
					out = append(out, &McpServer{Name: name, Type: STDIN, Command: strings.Join(parts, " ")})
				}
			}
		}
	}
	return out, nil
}

func (c *OpenCodeAgent) AddMcpServer(name string, server *McpServer) error {
	key := name
	if server.Name != "" {
		key = server.Name
	}
	if key == "" {
		return fmt.Errorf("MCP server name is required")
	}
	path, err := opencodeConfigPath()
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
		if err := json.Unmarshal(data, &root); err != nil {
			return err
		}
	}
	if root == nil {
		root = make(map[string]interface{})
	}
	mcpVal, _ := root["mcp"]
	mcpMap, _ := mcpVal.(map[string]interface{})
	if mcpMap == nil {
		mcpMap = make(map[string]interface{})
		root["mcp"] = mcpMap
	}

	var entry map[string]interface{}
	switch server.Type {
	case HTTP:
		entry = map[string]interface{}{
			"type":    "remote",
			"url":     server.Url,
			"enabled": true,
		}
		if h := httpHeadersToMap(server.HttpHeaders); h != nil {
			entry["headers"] = h
		}
	case STDIN:
		cmd := strings.TrimSpace(server.Command)
		if cmd == "" {
			return fmt.Errorf("MCP server command is required for stdin type")
		}
		parts := strings.Split(cmd, " ")
		entry = map[string]interface{}{
			"type":    "local",
			"command": parts,
			"enabled": true,
		}
	default:
		return fmt.Errorf("unsupported MCP server type: %s", server.Type)
	}
	mcpMap[key] = entry

	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	return os.WriteFile(path, out, 0644)
}

func (c *OpenCodeAgent) ListModels() ([]string, error) {
	return nil, ErrNotImplemented
}

func (c *OpenCodeAgent) GetDefaultModel() (string, error) {
	return "", ErrNotImplemented
}

func (c *OpenCodeAgent) SetDefaultModel(model string) error {
	return ErrNotImplemented
}

func opencodeAgentEnvVarDocs() []EnvVarDoc {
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

func opencodeAgentSummary() string {
	return "Runs Open Code via `npx opencode run`. Agent setup can install `opencode-ai` and optionally seed auth and provider config using Silicon Labs LiteLLM environment variables."
}

func opencodeAgentNotes() string {
	return "Gavel only reads these variables during `gavel agent setup`, not during prompts. None are strictly required: setup skips missing pieces. For fully automated Silicon Labs LiteLLM auth and provider defaults, set all three. Otherwise configure OpenCode yourself (for example `opencode auth` and ~/.config/opencode/opencode.json)."
}

func activateOpenCodeAgent(ca AvailableAgent) InstalledAgent {
	x := &OpenCodeAgent{
		name:            "Open Code",
		configuredAgent: ca,
	}
	return x
}
