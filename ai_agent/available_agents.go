/*
Copyright © 2026 Silicon Labs
Author: timotej.ecimovic@silabs.com
*/

package ai_agent

const CURSOR = "cursor"
const COPILOT = "copilot"
const CODEX = "codex"
const CLAUDE = "claude"
const OPENCODE = "opencode"
const DUMMY = "dummy"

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
