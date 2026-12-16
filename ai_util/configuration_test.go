// SPDX-License-Identifier: Zlib
//
// Copyright (c) 2026 Silicon Labs

package ai_util

import (
	"testing"

	"github.com/SiliconLabsSoftware/ai-go/ai_llm"
	"github.com/SiliconLabsSoftware/util-go/w_pkg"
)

func TestInitConfiguration(t *testing.T) {
	data := []byte(`{
		"paths": {
			"wingDistroUrl": "https://example.test/distro.json"
		},
		"llm_hosts": [
			{
				"name": "test-server",
				"server_url": "https://example.test",
				"server_type": "vllm",
				"default_language_model": "test-model"
			}
		]
	}`)
	if err := InitConfiguration(data); err != nil {
		t.Fatal(err)
	}
	server := ai_llm.DefaultServer()
	if server == nil || server.Name != "test-server" {
		t.Fatalf("DefaultServer() = %+v", server)
	}
	if got := w_pkg.GetRootDistroUrl(); got != "https://example.test/distro.json" {
		t.Fatalf("GetRootDistroUrl() = %q", got)
	}
}
