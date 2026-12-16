// SPDX-License-Identifier: Zlib
//
// Copyright (c) 2026 Silicon Labs

package ai_util

import (
	"encoding/json"
	"fmt"

	"github.com/SiliconLabsSoftware/ai-go/ai_llm"
	"github.com/SiliconLabsSoftware/util-go/w_pkg"
)

// InitConfiguration installs Silicon Labs LLM servers and package path URLs
// from a combined internal configuration JSON document (the same shape as
// gavel's and silabs-internal-go's internal-configuration.json).
// It parses the document once, passes "llm_hosts" to ai_llm.InitServers, and
// passes "paths" to w_pkg.InitRawConfiguration.
func InitConfiguration(data []byte) error {
	var cfg struct {
		Paths    json.RawMessage `json:"paths"`
		LLMHosts json.RawMessage `json:"llm_hosts"`
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &cfg); err != nil {
			return fmt.Errorf("parse configuration: %w", err)
		}
	}
	if err := ai_llm.InitServers(cfg.LLMHosts); err != nil {
		return err
	}
	return w_pkg.InitRawConfiguration(cfg.Paths)
}
