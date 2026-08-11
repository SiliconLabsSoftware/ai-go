/*
Copyright © 2026 Silicon Labs
Author: timotej.ecimovic@silabs.com
*/

package ai_agent

import (
	"bytes"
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

// This file contains Cursor integrations.

const cursorSetupUrl = "https://cursor.com/install"

type CursorAgent struct {
	name  string
	agent AvailableAgent
}

type cursorAgentResponse struct {
	response string
	stats    AgentStatistics
}

func (r cursorAgentResponse) Response() string { return r.response }

func (r cursorAgentResponse) Statistics() AgentStatistics {
	return r.stats
}

func (c *CursorAgent) ConfiguredAgent() AvailableAgent {
	return c.agent
}

// Internal methods.
func cursorBinaryPath() string {
	return collectBinaryPath("~/.local/bin/", "agent")
}

// runAgentWithArguments runs the Cursor agent binary in workingDir (empty string leaves cmd.Dir unset)
// with the given argv and returns combined stdout and stderr. elapsed is the wall time from subprocess start until exit.
func (c *CursorAgent) runAgentWithArguments(f *w_go.FeedbackStyle, workingDir string, timeout time.Duration, args ...string) (out []byte, elapsed time.Duration, err error) {
	if f != nil && !f.Quiet {
		fmt.Printf("%s Running Cursor CLI agent: %s %s\n", f.Emoji(w_go.EmojiBee), cursorBinaryPath(), strings.Join(args, " "))
	}
	cmd := exec.Command(cursorBinaryPath(), args...)
	if workingDir != "" {
		cmd.Dir = workingDir
	}
	start := time.Now()
	out, err = runCommandCombinedOutput(cmd, ShouldStreamAgentOutput(f), timeout)
	elapsed = time.Since(start)
	return out, elapsed, err
}

func (c *CursorAgent) Prompt(prompt string, opts PromptOptions) (AgentResponse, error) {
	// We pass in --trust which automatically trusts this directory.
	// --output-format json yields a result envelope that includes usage/token counts.
	args := []string{"--trust", "--approve-mcps"}
	args = append(args, cursorModelCLIArgs()...)
	if opts.SessionID != "" {
		args = append(args, "--resume", opts.SessionID)
	} else if opts.ContinueSession {
		args = append(args, "--continue")
	}
	args = append(args, "-p", "--output-format", "json", prompt)

	// Do not stream the JSON envelope to the terminal; parse it for usage, then expose text via Response().
	runStyle := opts.Style
	if ShouldStreamAgentOutput(opts.Style) {
		if opts.Style != nil && !opts.Style.Quiet {
			fmt.Printf("%s Running Cursor CLI agent: %s %s\n", opts.Style.Emoji(w_go.EmojiBee), cursorBinaryPath(), strings.Join(args, " "))
		}
		runStyle = &w_go.FeedbackStyle{Quiet: true, NoEmoji: opts.Style != nil && opts.Style.NoEmoji}
	}

	out, dur, err := c.runAgentWithArguments(runStyle, opts.Directory, opts.Timeout, args...)
	text, stats := parseCursorPrintOutput(out, dur)
	// JSON mode cannot stream tokens live; if the caller expected streaming output, emit the final text now.
	if err == nil && ShouldStreamAgentOutput(opts.Style) && text != "" {
		fmt.Println(text)
	}
	return cursorAgentResponse{response: text, stats: stats}, err
}

func (c *CursorAgent) Name() string {
	return c.name
}

func (*CursorAgent) PathAddition() string {
	return ""
}

func (c *CursorAgent) Setup(f *w_go.FeedbackStyle) error {
	return w_dev.CurlAndPipeToShell(cursorSetupUrl)
}

func (c *CursorAgent) Version() (string, error) {
	out, _, err := c.runAgentWithArguments(nil, "", 0, "-v")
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

func (c *CursorAgent) ListModels() ([]string, error) {
	return nil, ErrNotImplemented
}

func (c *CursorAgent) GetDefaultModel() (string, error) {
	return "", ErrNotImplemented
}

func (c *CursorAgent) SetDefaultModel(model string) error {
	return ErrNotImplemented
}

// cursorModelCLIArgs returns extra argv fragments for the Cursor CLI when CURSOR_MODEL is set.
func cursorModelCLIArgs() []string {
	m := strings.TrimSpace(os.Getenv("CURSOR_MODEL"))
	if m == "" {
		return nil
	}
	return []string{"--model", m}
}

// cursorPrintUsage is the usage object returned by `agent -p --output-format json`.
type cursorPrintUsage struct {
	InputTokens      int `json:"inputTokens"`
	OutputTokens     int `json:"outputTokens"`
	CacheReadTokens  int `json:"cacheReadTokens"`
	CacheWriteTokens int `json:"cacheWriteTokens"`
}

// cursorPrintResult is the terminal JSON envelope from `agent -p --output-format json`.
type cursorPrintResult struct {
	Type   string            `json:"type"`
	Result string            `json:"result"`
	Usage  *cursorPrintUsage `json:"usage"`
}

// parseCursorPrintOutput extracts the assistant text and token statistics from Cursor CLI JSON output.
// If the payload is not valid JSON (for example plain-text fallback or an error dump), the raw output
// is returned with placeholder statistics for the given duration.
func parseCursorPrintOutput(out []byte, duration time.Duration) (string, AgentStatistics) {
	trimmed := bytes.TrimSpace(out)
	if len(trimmed) == 0 {
		return "", NewAgentStatisticsWith(duration, 0, 0, 0, 0, 0)
	}

	var parsed cursorPrintResult
	if err := json.Unmarshal(trimmed, &parsed); err != nil || parsed.Type != "result" {
		return string(out), NewAgentStatistics(duration)
	}

	inputTokens, outputTokens, cacheReadTokens, cacheWriteTokens := 0, 0, 0, 0
	if parsed.Usage != nil {
		inputTokens = parsed.Usage.InputTokens
		outputTokens = parsed.Usage.OutputTokens
		cacheReadTokens = parsed.Usage.CacheReadTokens
		cacheWriteTokens = parsed.Usage.CacheWriteTokens
	}
	return parsed.Result, NewAgentStatisticsWith(duration, inputTokens, outputTokens, cacheReadTokens, cacheWriteTokens, 0)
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

func activateCursorAgent(ca AvailableAgent) InstalledAgent {
	x := &CursorAgent{
		name:  "Cursor",
		agent: ca,
	}
	return x
}
