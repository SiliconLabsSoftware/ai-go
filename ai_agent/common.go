/*
Copyright © 2026 Silicon Labs
Author: timotej.ecimovic@silabs.com
*/

package ai_agent

import (
	"fmt"
	"path/filepath"
	"sort"

	"github.com/SiliconLabsSoftware/util-go/w_go"
)

const CURSOR = "cursor"
const COPILOT = "copilot"
const CODEX = "codex"
const CLAUDE = "claude"
const OPENCODE = "opencode"
const DUMMY = "dummy"

type ConfiguredAgent struct {
	Name               string
	Url                string
	Binary             string
	BinaryLocation     string
	IsEnabled          bool
	ActivationFunction func(ca ConfiguredAgent) ActiveAgent
	envVarDocs         func() []EnvVarDoc
	summary            func() string
	notes              func() string
}

// EnvVarDocs returns documented environment variables for `gavel agent info`.
func (ca ConfiguredAgent) EnvVarDocs() []EnvVarDoc {
	if ca.envVarDocs == nil {
		return nil
	}
	return ca.envVarDocs()
}

// Summary returns the short CLI description for `gavel agent info`.
func (ca ConfiguredAgent) Summary() string {
	if ca.summary == nil {
		return ""
	}
	return ca.summary()
}

// Notes returns CLI help text for `gavel agent info` (authentication and setup caveats).
func (ca ConfiguredAgent) Notes() string {
	if ca.notes == nil {
		return ""
	}
	return ca.notes()
}

var agents = map[string]ConfiguredAgent{
	CURSOR: {
		Name:               "Cursor CLI agent",
		Url:                "https://cursor.com/cli",
		Binary:             "agent",
		BinaryLocation:     "~/.local/bin/",
		IsEnabled:          true,
		ActivationFunction: activateCursorAgent,
		envVarDocs:         cursorAgentEnvVarDocs,
		summary:            cursorAgentSummary,
		notes:              cursorAgentNotes,
	},
	COPILOT: {
		Name:               "Github Copilot CLI agent",
		Url:                "https://github.com/features/copilot/cli",
		Binary:             "copilot",
		BinaryLocation:     "~/.local/bin/",
		IsEnabled:          true,
		ActivationFunction: activateCopilotAgent,
		envVarDocs:         copilotAgentEnvVarDocs,
		summary:            copilotAgentSummary,
		notes:              copilotAgentNotes,
	},
	CODEX: {
		Name:               "OpenAI Codex CLI agent",
		Url:                "https://developers.openai.com/codex/cli/",
		Binary:             "codex",
		BinaryLocation:     "",
		IsEnabled:          true,
		ActivationFunction: activateCodexAgent,
		envVarDocs:         codexAgentEnvVarDocs,
		summary:            codexAgentSummary,
		notes:              codexAgentNotes,
	},
	CLAUDE: {
		Name:               "Anthropic Claude CLI agent",
		Url:                "https://code.claude.com/docs/en/cli-reference",
		Binary:             "claude",
		BinaryLocation:     "~/.local/bin/",
		IsEnabled:          true, // IT is blocking this
		ActivationFunction: activateClaudeAgent,
		envVarDocs:         claudeAgentEnvVarDocs,
		summary:            claudeAgentSummary,
		notes:              claudeAgentNotes,
	},
	OPENCODE: {
		Name:               "Open Code CLI agent",
		Url:                "https://opencode.ai/install",
		Binary:             "opencode",
		BinaryLocation:     "",
		IsEnabled:          true, // IT is blocking this
		ActivationFunction: activateOpenCodeAgent,
		envVarDocs:         opencodeAgentEnvVarDocs,
		summary:            opencodeAgentSummary,
		notes:              opencodeAgentNotes,
	},
	DUMMY: {
		Name:               "Dummy agent, village idiot",
		Url:                "https://www.youtube.com/watch?v=dQw4w9WgXcQ",
		Binary:             "<none, used for testing>",
		BinaryLocation:     "",
		IsEnabled:          true,
		ActivationFunction: activateDummyAgent,
		envVarDocs:         dummyAgentEnvVarDocs,
		summary:            dummyAgentSummary,
		notes:              dummyAgentNotes,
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

func (ca *ConfiguredAgent) FullPathBinary() (string, error) {
	loc, err := ExpandBinaryLocationPath(ca.BinaryLocation)
	if err != nil {
		return "", err
	}
	if loc == "" {
		return ca.Binary, nil
	} else {
		fullCmd := filepath.Join(loc, ca.Binary)
		return fullCmd, nil
	}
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

type ActiveAgent interface {
	Name() string
	Prompt(prompt string, directory string, f *w_go.FeedbackStyle) (string, error)
	Version() (string, error)
	Setup(f *w_go.FeedbackStyle) error
	ConfiguredAgent() ConfiguredAgent
	ListMcpServers() ([]*McpServer, error)
	AddMcpServer(name string, server *McpServer) error
}

func DefaultAgent() string {
	return DUMMY
}

func Agent(name string) ConfiguredAgent {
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

func ActivateAgent(name string) (ActiveAgent, error) {
	ca, ok := agents[name]
	if !ok {
		return nil, fmt.Errorf("unknown agent: %s", name)
	}

	return ca.ActivationFunction(ca), nil
}
