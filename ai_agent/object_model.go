/*
Copyright © 2026 Silicon Labs
Author: timotej.ecimovic@silabs.com
*/

package ai_agent

import (
	"time"

	"github.com/SiliconLabsSoftware/util-go/w_go"
)

// PromptOptions configures InstalledAgent.Prompt: working directory, whether to continue
// a prior backend session when supported, an optional explicit session/chat id, an optional
// share/export path for agents that support transcript export, and feedback style (may be nil).
// When SessionID is non-empty, backends that support it resume or attach to that session (and take precedence over ContinueSession alone).
type PromptOptions struct {
	Directory       string
	ContinueSession bool
	SessionID       string
	SharePath       string
	Style           *w_go.FeedbackStyle
	// Timeout limits a single prompt subprocess. Zero means no limit.
	Timeout time.Duration
}

// ShouldStreamAgentOutput reports whether agent CLI subprocess output is copied live to the terminal.
func ShouldStreamAgentOutput(style *w_go.FeedbackStyle) bool {
	return style != nil && !style.Quiet
}

// NewPromptOptions builds PromptOptions with explicit fields (use PromptOpts / PromptOptsInDir / etc. for common cases).
func NewPromptOptions(directory string, continueSession bool, sessionID string, style *w_go.FeedbackStyle) PromptOptions {
	return PromptOptions{
		Directory:       directory,
		ContinueSession: continueSession,
		SessionID:       sessionID,
		Style:           style,
	}
}

// PromptOpts is a new session with no working-directory override, only feedback style.
func PromptOpts(style *w_go.FeedbackStyle) PromptOptions {
	return NewPromptOptions("", false, "", style)
}

// PromptOptsInDir is a new session rooted in directory.
func PromptOptsInDir(directory string, style *w_go.FeedbackStyle) PromptOptions {
	return NewPromptOptions(directory, false, "", style)
}

// PromptOptsContinue continues the previous session with the given working directory.
func PromptOptsContinue(directory string, style *w_go.FeedbackStyle) PromptOptions {
	return NewPromptOptions(directory, true, "", style)
}

// PromptOptsContinueHeadless continues the previous session without changing working directory.
func PromptOptsContinueHeadless(style *w_go.FeedbackStyle) PromptOptions {
	return NewPromptOptions("", true, "", style)
}

// PromptOptsWithSessionID resumes or targets the given backend session id (empty working directory).
func PromptOptsWithSessionID(sessionID string, style *w_go.FeedbackStyle) PromptOptions {
	return NewPromptOptions("", false, sessionID, style)
}

// PromptOptsInDirWithSessionID sets working directory and explicit session id for backends that support both.
func PromptOptsInDirWithSessionID(directory, sessionID string, style *w_go.FeedbackStyle) PromptOptions {
	return NewPromptOptions(directory, false, sessionID, style)
}

// These structs describe the "agent supported" by this library. It doesn't mean it's installed, or ready to use.
// It's just metadata that tells you HOW to install the agent, essentially.
type AvailableAgent struct {
	Name                 string
	DocumentationUrl     string
	IsEnabled            bool
	InstallationFunction func(ca AvailableAgent) InstalledAgent
	envVarDocs           func() []EnvVarDoc
	summary              func() string
	notes                func() string
}

// Once you "install" the AvailableAgent, you get an InstalledAgent, which can be used to prompt and get responses.
// In order to get an InstalledAgent, you need to call the InstallationFunction of the AvailableAgent, which will do the installation and return the InstalledAgent.
type InstalledAgent interface {
	Name() string
	PathAddition() string // Returns the directory to where the binary is, for path purpose.
	// Prompt sends the text prompt; opts carries directory, session behavior, optional SessionID, and feedback style.
	Prompt(prompt string, opts PromptOptions) (AgentResponse, error)
	Version() (string, error)
	Setup(f *w_go.FeedbackStyle) error
	ConfiguredAgent() AvailableAgent
	ListMcpServers() ([]*McpServer, error)
	AddMcpServer(name string, server *McpServer) error
	ListModels() ([]string, error)
	GetDefaultModel() (string, error)
	SetDefaultModel(model string) error
}

// When you run a "Prompt()" you get back an AgentResponse, which contains the response string, and some statistics about the response (duration, tokens, cost).
type AgentResponse interface {
	Response() string
	Statistics() AgentStatistics
}

// AgentStatistics contains information about the response, such as duration, number of tokens, and cost in USD.
type AgentStatistics interface {
	Duration() time.Duration
	InputTokens() int
	OutputTokens() int
	CacheReadTokens() int
	CacheWriteTokens() int
	CostUsd() float64
}

// MCP stuff:

// Type is the type of the server.
type McpServerType string

const (
	HTTP  McpServerType = "http"
	STDIN McpServerType = "stdin"
)

// McpServer represents an MCP (Model Context Protocol) server.
// Type is HTTP or STDIN. For HTTP, Url is set; for STDIN, Command is set.
// Name is the key in the agent's mcp config (e.g. in Cursor's mcp.json).
type McpServer struct {
	Name        string
	Type        McpServerType
	Url         string // for type HTTP
	Command     string // for type STDIN
	HttpHeaders []HttpHeader
}

// Add on headers in case of HTTP type, ignored for STDIN type.
type HttpHeader struct {
	HeaderName    string
	HeaderContent string
}
