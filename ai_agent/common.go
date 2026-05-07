/*
Copyright © 2026 Silicon Labs
Author: timotej.ecimovic@silabs.com
*/

package ai_agent

import (
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"time"

	"github.com/SiliconLabsSoftware/util-go/w_go"
)

const CURSOR = "cursor"
const COPILOT = "copilot"
const CODEX = "codex"
const CLAUDE = "claude"
const OPENCODE = "opencode"
const DUMMY = "dummy"

// ErrNotImplemented is returned by ListModels, GetDefaultModel, and SetDefaultModel until an agent implements them.
var ErrNotImplemented = errors.New("not implemented")

type AvailableAgent struct {
	Name                 string
	DocumentationUrl     string
	IsEnabled            bool
	InstallationFunction func(ca AvailableAgent) InstalledAgent
	envVarDocs           func() []EnvVarDoc
	summary              func() string
	notes                func() string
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

var agents = map[string]AvailableAgent{
	CURSOR: {
		Name:                 "Cursor CLI agent",
		DocumentationUrl:     "https://cursor.com/cli",
		IsEnabled:            true,
		InstallationFunction: activateCursorAgent,
		envVarDocs:           cursorAgentEnvVarDocs,
		summary:              cursorAgentSummary,
		notes:                cursorAgentNotes,
	},
	COPILOT: {
		Name:                 "Github Copilot CLI agent",
		DocumentationUrl:     "https://github.com/features/copilot/cli",
		IsEnabled:            true,
		InstallationFunction: activateCopilotAgent,
		envVarDocs:           copilotAgentEnvVarDocs,
		summary:              copilotAgentSummary,
		notes:                copilotAgentNotes,
	},
	CODEX: {
		Name:                 "OpenAI Codex CLI agent",
		DocumentationUrl:     "https://developers.openai.com/codex/cli/",
		IsEnabled:            true,
		InstallationFunction: activateCodexAgent,
		envVarDocs:           codexAgentEnvVarDocs,
		summary:              codexAgentSummary,
		notes:                codexAgentNotes,
	},
	CLAUDE: {
		Name:                 "Anthropic Claude CLI agent",
		DocumentationUrl:     "https://code.claude.com/docs/en/cli-reference",
		IsEnabled:            true, // IT is blocking this
		InstallationFunction: activateClaudeAgent,
		envVarDocs:           claudeAgentEnvVarDocs,
		summary:              claudeAgentSummary,
		notes:                claudeAgentNotes,
	},
	OPENCODE: {
		Name:                 "Open Code CLI agent",
		DocumentationUrl:     "https://opencode.ai/install",
		IsEnabled:            true, // IT is blocking this
		InstallationFunction: activateOpenCodeAgent,
		envVarDocs:           opencodeAgentEnvVarDocs,
		summary:              opencodeAgentSummary,
		notes:                opencodeAgentNotes,
	},
	DUMMY: {
		Name:                 "Dummy agent, village idiot",
		DocumentationUrl:     "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
		IsEnabled:            true,
		InstallationFunction: activateDummyAgent,
		envVarDocs:           dummyAgentEnvVarDocs,
		summary:              dummyAgentSummary,
		notes:                dummyAgentNotes,
	},
}

// McpServerType is the transport type of an MCP server.
type McpServerType string

const (
	HTTP  McpServerType = "http"
	STDIN McpServerType = "stdin"
)

// McpServer represents an MCP (Model Context Protocol) server.
// Type is HTTP or STDIN. For HTTP, Url is set; for STDIN, Command is set.
// Name is the key in the agent's mcp config (e.g. in Cursor's mcp.json).
type HttpHeader struct {
	HeaderName    string
	HeaderContent string
}

type McpServer struct {
	Name        string
	Type        McpServerType
	Url         string // for type HTTP
	Command     string // for type STDIN
	HttpHeaders []HttpHeader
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

type AgentResponse interface {
	Response() string
	Statistics() AgentStatistics
}

type AgentStatistics interface {
	Duration() time.Duration
	NumTokens() int
	CostUsd() float64
}

type simpleAgentStatistics struct {
	duration  time.Duration
	numTokens int
	costUsd   float64
}

func (s simpleAgentStatistics) Duration() time.Duration { return s.duration }
func (s simpleAgentStatistics) NumTokens() int          { return s.numTokens }
func (s simpleAgentStatistics) CostUsd() float64        { return s.costUsd }

// NewAgentStatistics returns statistics for a completed agent run. Unknown fields (tokens, cost) are zero until filled in.
func NewAgentStatistics(duration time.Duration) AgentStatistics {
	return simpleAgentStatistics{duration: duration}
}

type InstalledAgent interface {
	Name() string
	PathAddition() string // Returns the directory to where the binary is, for path purpose.
	Prompt(prompt string, directory string, f *w_go.FeedbackStyle) (AgentResponse, error)
	Version() (string, error)
	Setup(f *w_go.FeedbackStyle) error
	ConfiguredAgent() AvailableAgent
	ListMcpServers() ([]*McpServer, error)
	AddMcpServer(name string, server *McpServer) error
	ListModels() ([]string, error)
	GetDefaultModel() (string, error)
	SetDefaultModel(model string) error
}

func DefaultAgent() string {
	return DUMMY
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

func npxRunVersion(binary string) (string, error) {
	cmd := exec.Command("npx", binary, "--version")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
