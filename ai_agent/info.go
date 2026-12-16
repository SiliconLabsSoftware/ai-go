// SPDX-License-Identifier: Zlib
//
// Copyright (c) 2026 Silicon Labs

package ai_agent

import "fmt"

// EnvVarDoc describes an environment variable relevant to using an agent with Gavel.
type EnvVarDoc struct {
	Name        string
	Description string
	// Required means Gavel or the documented integration path expects this variable
	// to be set (for example to complete agent setup). It does not imply the
	// underlying vendor CLI never offers alternatives such as interactive login.
	Required bool
}

// AgentCLIInfo holds printable metadata for the `gavel agent info` command.
type AgentCLIInfo struct {
	RegistryKey string
	DisplayName string
	DocURL      string
	Binary      string
	Enabled     bool
	Summary     string
	EnvVars     []EnvVarDoc
	Notes       string
}

// GetAgentCLIInfo returns descriptive metadata for a registered agent key (e.g. "cursor", "unthinking").
func GetAgentCLIInfo(registryKey string) (AgentCLIInfo, error) {
	ca := Agent(registryKey)
	if ca.InstallationFunction == nil {
		return AgentCLIInfo{}, fmt.Errorf("unknown agent: %s", registryKey)
	}
	return AgentCLIInfo{
		RegistryKey: registryKey,
		DisplayName: ca.Name,
		DocURL:      ca.DocumentationUrl,
		Enabled:     ca.IsEnabled,
		Summary:     ca.Summary(),
		EnvVars:     ca.EnvVarDocs(),
		Notes:       ca.Notes(),
	}, nil
}
