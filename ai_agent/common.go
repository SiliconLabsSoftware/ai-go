// SPDX-License-Identifier: Zlib
//
// Copyright (c) 2026 Silicon Labs

package ai_agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ErrNotImplemented is returned by ListModels, GetDefaultModel, and SetDefaultModel until an agent implements them.
var ErrNotImplemented = errors.New("not implemented")

// ErrAgentTimeout is returned when a prompt subprocess exceeds PromptOptions.Timeout.
var ErrAgentTimeout = errors.New("agent prompt timed out")

// Default simple implementation
type simpleAgentStatistics struct {
	duration         time.Duration
	inputTokens      int
	outputTokens     int
	cacheReadTokens  int
	cacheWriteTokens int
	costUsd          float64
}

func (s simpleAgentStatistics) Duration() time.Duration { return s.duration }
func (s simpleAgentStatistics) InputTokens() int        { return s.inputTokens }
func (s simpleAgentStatistics) OutputTokens() int       { return s.outputTokens }
func (s simpleAgentStatistics) CacheReadTokens() int    { return s.cacheReadTokens }
func (s simpleAgentStatistics) CacheWriteTokens() int   { return s.cacheWriteTokens }
func (s simpleAgentStatistics) CostUsd() float64        { return s.costUsd }

var unthinkingPlaceholderTokenCount = 0
var unthinkingPlaceholderCost = 0.01

// NewAgentStatistics returns statistics for a completed agent run. Unknown fields (tokens, cost) use placeholder values until filled in.
func NewAgentStatistics(duration time.Duration) AgentStatistics {
	unthinkingPlaceholderCost += 0.01 // increment placeholder cost for each subsequent request
	unthinkingPlaceholderTokenCount++ // increment placeholder token count for each subsequent request
	return simpleAgentStatistics{
		duration:         duration,
		inputTokens:      unthinkingPlaceholderTokenCount,
		outputTokens:     0,
		cacheReadTokens:  0,
		cacheWriteTokens: 0,
		costUsd:          unthinkingPlaceholderCost,
	}
}

// NewAgentStatisticsWith returns statistics with explicit token and cost values.
func NewAgentStatisticsWith(duration time.Duration, inputTokens, outputTokens, cacheReadTokens, cacheWriteTokens int, costUsd float64) AgentStatistics {
	return simpleAgentStatistics{
		duration:         duration,
		inputTokens:      inputTokens,
		outputTokens:     outputTokens,
		cacheReadTokens:  cacheReadTokens,
		cacheWriteTokens: cacheWriteTokens,
		costUsd:          costUsd,
	}
}

// EnvVarDocs returns documented environment variables for `gavel agent info`.
func (ca AvailableAgent) EnvVarDocs() []EnvVarDoc {
	if ca.envVarDocs == nil {
		return nil
	}
	return ca.envVarDocs()
}

// Summary returns the short CLI description for `gavel agent info`.
func (ca AvailableAgent) Summary() string {
	if ca.summary == nil {
		return ""
	}
	return ca.summary()
}

// Notes returns CLI help text for `gavel agent info` (authentication and setup caveats).
func (ca AvailableAgent) Notes() string {
	if ca.notes == nil {
		return ""
	}
	return ca.notes()
}

// WellKnownMcpServers is the hardcoded built-in list of known MCP servers (suggested defaults, not agent config).
var WellKnownMcpServers = []*McpServer{
	{Name: "network-intelligence", Type: HTTP, Url: "http://localhost:3133/mcp"},
	{Name: "silabs", Type: HTTP, Url: "https://mcp.silabs.com/mcp"},
	{Name: "sdm-mcp", Type: STDIN, Command: "sdm-mcp"},
}

func httpHeadersFromMap(headers map[string]string) []HttpHeader {
	if len(headers) == 0 {
		return nil
	}
	out := make([]HttpHeader, 0, len(headers))
	for k, v := range headers {
		out = append(out, HttpHeader{HeaderName: k, HeaderContent: v})
	}
	return out
}

func httpHeadersToMap(headers []HttpHeader) map[string]string {
	if len(headers) == 0 {
		return nil
	}
	out := make(map[string]string, len(headers))
	for _, h := range headers {
		out[h.HeaderName] = h.HeaderContent
	}
	return out
}

func DefaultAgent() string {
	return UNTHINKING
}

func Agent(name string) AvailableAgent {
	return agents[name]
}

func AllEnabledAgents() []string {
	keys := make([]string, 0, len(agents))
	for k := range agents {
		if !agents[k].IsEnabled {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func AllAvailableAgents() []string {
	keys := make([]string, 0, len(agents))
	for k := range agents {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func ActivateAgent(name string) (InstalledAgent, error) {
	ca, ok := agents[name]
	if !ok {
		return nil, fmt.Errorf("unknown agent: %s", name)
	}

	return ca.InstallationFunction(ca), nil
}

// runCommandCombinedOutput runs cmd and captures merged stdout and stderr like exec.CombinedOutput.
// When stream is true, subprocess output is also copied to os.Stdout as it arrives.
// When timeout is positive, the subprocess is killed after that duration.
func runCommandCombinedOutput(cmd *exec.Cmd, stream bool, timeout time.Duration) ([]byte, error) {
	var runCtx context.Context
	if timeout > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		runCtx = ctx
		wrapped := exec.CommandContext(ctx, cmd.Args[0], cmd.Args[1:]...)
		wrapped.Dir = cmd.Dir
		wrapped.Env = cmd.Env
		cmd = wrapped
	}

	var buf bytes.Buffer
	var out io.Writer = &buf
	if stream {
		out = io.MultiWriter(&buf, os.Stdout)
	}
	// Use the same writer for stdout and stderr so exec delivers bytes on one goroutine
	// (see os/exec.Cmd docs). Separate writers deadlock or race on the shared buffer.
	cmd.Stdout = out
	cmd.Stderr = out
	err := cmd.Run()
	if err != nil && runCtx != nil && errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		return buf.Bytes(), fmt.Errorf("%w after %s", ErrAgentTimeout, timeout)
	}
	return buf.Bytes(), err
}

func npxRunVersion(binary string) (string, error) {
	cmd := exec.Command("npx", binary, "--version")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func collectBinaryPath(location string, binary string) string {
	// concoct a full path out of this
	if strings.HasPrefix(location, "~") {
		home, err := os.UserHomeDir()
		if err != nil {
			return binary // fallback to just the binary name, hoping it's in PATH
		}
		return filepath.Join(home, location[1:], binary)
	}
	return filepath.Join(location, binary)
}
