// SPDX-License-Identifier: Zlib
//
// Copyright (c) 2026 Silicon Labs

package ai_llm

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
)

// allServers is the registry installed by InitServers.
// It stays empty until that call. The default server is the first entry.
var allServers []*LlmServer

// InitServers installs the server registry from fallback, which is a JSON
// array of LlmServer values. Precedence is SILABS_SERVERS_JSON, then a
// silabs-servers.json file in the working directory, then fallback.
// When OLLAMA_HOST is set, an extra entry named "ollama" (alias "o") is appended.
// An empty registry is valid. Callers that never invoke InitServers see no servers.
func InitServers(fallback []byte) error {
	data, err := readServersJSONBytes(fallback)
	if err != nil {
		return err
	}
	var servers []*LlmServer
	if len(data) > 0 {
		servers, err = parseServersJSON(data)
		if err != nil {
			return err
		}
	}
	if _, ok := os.LookupEnv("OLLAMA_HOST"); ok {
		model := os.Getenv("OLLAMA_MODEL")
		servers = append(servers, &LlmServer{
			Name:                  "ollama",
			Alias:                 []string{"o"},
			ServerUrl:             os.Getenv("OLLAMA_HOST"),
			ServerType:            LlmHostTypeOllama,
			DefaultLanguageModel:  model,
			DefaultEmbeddingModel: "",
			ApiKeyVariable:        "",
		})
	}
	allServers = servers
	return nil
}

func readServersJSONBytes(fallback []byte) ([]byte, error) {
	if p := os.Getenv("SILABS_SERVERS_JSON"); p != "" {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("SILABS_SERVERS_JSON %q: %w", p, err)
		}
		return b, nil
	}
	if b, err := os.ReadFile("silabs-servers.json"); err == nil {
		return b, nil
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("silabs-servers.json: %w", err)
	}
	return fallback, nil
}

func parseServersJSON(data []byte) ([]*LlmServer, error) {
	var servers []*LlmServer
	if err := json.Unmarshal(data, &servers); err != nil {
		return nil, fmt.Errorf("parse silabs-servers.json: %w", err)
	}
	return servers, nil
}

// DefaultServer returns the first registered server.
// It returns nil when InitServers has not been called or registered nothing.
func DefaultServer() *LlmServer {
	if len(allServers) == 0 {
		return nil
	}
	return allServers[0]
}

// Depending on passed "server" alias or address, this creates a server context.
func CreateServerContext(server string, languageModel string, embeddingModel string) (LlmContext, error) {
	for _, s := range allServers {
		if s.Name == server || slices.Contains(s.Alias, server) {
			llmToUse := languageModel
			embToUse := embeddingModel
			if llmToUse == "" {
				// If we pass empty model, then we take default model from the struct array above.
				llmToUse = s.DefaultLanguageModel
			}
			if embToUse == "" {
				// If we pass empty model, then we take default model from the struct array above.
				embToUse = s.DefaultEmbeddingModel
			}
			switch s.ServerType {
			case LlmHostTypeVllm:
				return CreateVllmServerContext(s, llmToUse, embToUse), nil
			case LlmHostTypeOllama:
				return CreateOllamaServerContext(s, llmToUse, embToUse), nil
			default:
				return nil, fmt.Errorf("invalid server type '%v'", s.ServerType)
			}
		}
	}

	return nil, fmt.Errorf("server '%v' not valid", server)
}

func PrintServers() {
	for _, s := range allServers {
		fmt.Printf("Name: %v\n", s.Name)
		fmt.Printf("  - aliases: %v\n", strings.Join(s.Alias, ", "))
		fmt.Printf("  - type: %v\n", s.ServerType)
		fmt.Printf("  - url: %v\n", s.ServerUrl)
		fmt.Printf("  - default language model: %v\n", s.DefaultLanguageModel)
		fmt.Printf("  - default embeddings model: %v\n", s.DefaultEmbeddingModel)
		fmt.Printf("  - expected API KEY environment variable: %v\n", s.ApiKeyVariable)
		fmt.Println()
	}
}
