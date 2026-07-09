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

// This file contains Copilot integrations.

const copilotSetupUrl = "https://gh.io/copilot-install"

type CopilotAgent struct {
	name  string
	agent AvailableAgent
}

type copilotAgentResponse struct {
	response string
	stats    AgentStatistics
}

func (r copilotAgentResponse) Response() string { return r.response }

func (r copilotAgentResponse) Statistics() AgentStatistics {
	return r.stats
}

func copilotBinaryPath() string {
	const copilotBinary = "copilot"
	const copilotInstallLocation = "~/.local/bin/"

	// concoct a full path out of this
	if strings.HasPrefix(copilotInstallLocation, "~") {
		home, err := os.UserHomeDir()
		if err != nil {
			return copilotBinary // fallback to just the binary name, hoping it's in PATH
		}
		return filepath.Join(home, copilotInstallLocation[1:], copilotBinary)
	}
	return filepath.Join(copilotInstallLocation, copilotBinary)
}

// runAgentWithArguments runs the Copilot binary in workingDir (empty string leaves cmd.Dir unset)
// with the given argv and returns combined stdout and stderr. elapsed is the wall time from subprocess start until exit.
func (c *CopilotAgent) runAgentWithArguments(f *w_go.FeedbackStyle, workingDir string, timeout time.Duration, args ...string) (out []byte, elapsed time.Duration, err error) {
	if f != nil && !f.Quiet {
		fmt.Printf("%s Running Copilot CLI agent: %s %s\n", f.Emoji(w_go.EmojiBee), copilotBinaryPath(), strings.Join(args, " "))
	}
	cmd := exec.Command(copilotBinaryPath(), args...)
	if workingDir != "" {
		cmd.Dir = workingDir
	}
	start := time.Now()
	out, err = runCommandCombinedOutput(cmd, ShouldStreamAgentOutput(f), timeout)
	elapsed = time.Since(start)
	return out, elapsed, err
}

func (c *CopilotAgent) ConfiguredAgent() AvailableAgent {
	return c.agent
}

func copilotSharePathForCall(basePath string, now time.Time) string {
	basePath = strings.TrimSpace(basePath)
	if basePath == "" {
		return ""
	}
	ext := filepath.Ext(basePath)
	stem := strings.TrimSuffix(basePath, ext)
	if ext == "" {
		ext = ".log"
	}
	timestamp := fmt.Sprintf("%s-%09d", now.UTC().Format("20060102-150405"), now.UTC().Nanosecond())
	return fmt.Sprintf("%s-%s%s", stem, timestamp, ext)
}

func resolveAgentPath(basePath, workingDir string) string {
	if basePath == "" || filepath.IsAbs(basePath) || workingDir == "" {
		return basePath
	}
	return filepath.Join(workingDir, filepath.FromSlash(basePath))
}

func prepareCopilotSharePath(basePath, workingDir string, now time.Time) (string, error) {
	sharePath := copilotSharePathForCall(basePath, now)
	if sharePath == "" {
		return "", nil
	}
	sharePath = resolveAgentPath(sharePath, workingDir)
	if err := os.MkdirAll(filepath.Dir(sharePath), 0755); err != nil {
		return "", fmt.Errorf("failed to create Copilot share directory: %w", err)
	}
	ext := filepath.Ext(sharePath)
	stem := strings.TrimSuffix(filepath.Base(sharePath), ext)
	file, err := os.CreateTemp(filepath.Dir(sharePath), stem+"-*"+ext)
	if err != nil {
		return "", fmt.Errorf("failed to reserve Copilot share path: %w", err)
	}
	if err := file.Close(); err != nil {
		return "", fmt.Errorf("failed to close reserved Copilot share file: %w", err)
	}
	return file.Name(), nil
}

func (c *CopilotAgent) promptArgs(prompt string, opts PromptOptions) []string {
	args := []string{"--yolo"}
	args = append(args, copilotModelCLIArgs()...)
	if opts.SessionID != "" {
		args = append(args, "--resume="+opts.SessionID)
	} else if opts.ContinueSession {
		args = append(args, "--continue")
	}
	if opts.SharePath != "" {
		args = append(args, "--share", opts.SharePath)
	}
	args = append(args, "-p", prompt)
	return args
}

func (c *CopilotAgent) Prompt(prompt string, opts PromptOptions) (AgentResponse, error) {
	if opts.SharePath != "" {
		sharePath, err := prepareCopilotSharePath(opts.SharePath, opts.Directory, time.Now())
		if err != nil {
			return copilotAgentResponse{}, err
		}
		opts.SharePath = sharePath
	}
	args := c.promptArgs(prompt, opts)
	out, dur, err := c.runAgentWithArguments(opts.Style, opts.Directory, opts.Timeout, args...)
	resp := copilotAgentResponse{response: string(out), stats: NewAgentStatistics(dur)}
	return resp, err
}

func (c *CopilotAgent) Version() (string, error) {
	out, _, err := c.runAgentWithArguments(nil, "", 0, "-v")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func (c *CopilotAgent) Setup(f *w_go.FeedbackStyle) error {
	return w_dev.CurlAndPipeToShell(copilotSetupUrl)
}

func (*CopilotAgent) PathAddition() string {
	return ""
}

func (c *CopilotAgent) Name() string {
	return c.name
}

// copilotMcpConfig matches ~/.copilot/mcp-config.json (see --additional-mcp-config and --config-dir in copilot CLI).
type copilotMcpConfig struct {
	Servers map[string]copilotMcpServerEntry `json:"servers"`
}

type copilotMcpServerEntry struct {
	Type    string            `json:"type,omitempty"`
	URL     string            `json:"url,omitempty"`
	Tools   string            `json:"tools,omitempty"`
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
}

func (c *CopilotAgent) copilotMcpPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".copilot", "mcp-config.json"), nil
}

func (c *CopilotAgent) ListMcpServers() ([]*McpServer, error) {
	path, err := c.copilotMcpPath()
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
	var cfg copilotMcpConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	if cfg.Servers == nil {
		return []*McpServer{}, nil
	}
	var out []*McpServer
	for name, entry := range cfg.Servers {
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

func (c *CopilotAgent) AddMcpServer(name string, server *McpServer) error {
	key := name
	if server.Name != "" {
		key = server.Name
	}
	if key == "" {
		return fmt.Errorf("MCP server name is required")
	}
	path, err := c.copilotMcpPath()
	if err != nil {
		return err
	}
	copilotDir := filepath.Dir(path)

	var cfg copilotMcpConfig
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil {
		if err := json.Unmarshal(data, &cfg); err != nil {
			return err
		}
	}
	if cfg.Servers == nil {
		cfg.Servers = make(map[string]copilotMcpServerEntry)
	}

	var entry copilotMcpServerEntry
	switch server.Type {
	case HTTP:
		entry = copilotMcpServerEntry{Type: "http", URL: server.Url, Tools: "*", Headers: httpHeadersToMap(server.HttpHeaders)}
	case STDIN:
		parts := strings.Fields(server.Command)
		if len(parts) == 0 {
			return fmt.Errorf("command is required for type %s", STDIN)
		}
		entry = copilotMcpServerEntry{Command: parts[0]}
		if len(parts) > 1 {
			entry.Args = parts[1:]
		}
	default:
		return fmt.Errorf("unsupported MCP server type: %s", server.Type)
	}
	cfg.Servers[key] = entry

	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(copilotDir, 0755); err != nil {
		return err
	}
	return os.WriteFile(path, out, 0644)
}

func (c *CopilotAgent) ListModels() ([]string, error) {
	return nil, ErrNotImplemented
}

func (c *CopilotAgent) GetDefaultModel() (string, error) {
	return "", ErrNotImplemented
}

func (c *CopilotAgent) SetDefaultModel(model string) error {
	return ErrNotImplemented
}

// copilotModelCLIArgs returns extra argv fragments for the Copilot CLI when COPILOT_MODEL is set.
func copilotModelCLIArgs() []string {
	m := strings.TrimSpace(os.Getenv("COPILOT_MODEL"))
	if m == "" {
		return nil
	}
	return []string{"--model", m}
}

func copilotAgentEnvVarDocs() []EnvVarDoc {
	return []EnvVarDoc{
		{
			Name:        "COPILOT_GITHUB_TOKEN",
			Required:    true,
			Description: "GitHub token for the Copilot CLI. Gavel does not read this variable in Go code; it must be present in the process environment so the spawned `copilot` binary can authenticate (for example in CI).",
		},
		{
			Name:        "COPILOT_MODEL",
			Required:    false,
			Description: "If set, Gavel passes `--model <value>` to the `copilot` binary on each prompt. Unset leaves the CLI default model.",
		},
	}
}

func copilotAgentSummary() string {
	return "Invokes the GitHub Copilot CLI (`copilot` binary) in non-interactive mode to run prompts in a project directory."
}

func copilotAgentNotes() string {
	return "Set COPILOT_GITHUB_TOKEN for non-interactive authentication when running through Gavel (for example in CI). Gavel forwards the current environment to the Copilot CLI. Interactive GitHub auth may still apply when working locally; see GitHub documentation."
}

func activateCopilotAgent(ca AvailableAgent) InstalledAgent {
	x := &CopilotAgent{
		name:  "Github Copilot",
		agent: ca,
	}
	return x
}
