package ai_llm

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
)

//go:embed silabs-servers.json
var embeddedServersJSON []byte

// List of available servers, loaded at init from SILABS_SERVERS_JSON, ./silabs-servers.json,
// or the embedded silabs-servers.json (in that order of precedence).
// If OLLAMA_HOST is set in the environment, an extra entry named "ollama" (alias "o") is appended
// with that URL, host type LlmHostTypeOllama, and empty model / API key fields.
// The default server, if you don't specify any --server arguments
// is the first one in the list.
var allServers []*LlmServer

func init() {
	if err := initServers(); err != nil {
		panic("ai_llm: " + err.Error())
	}
}

func initServers() error {
	data, err := readServersJSONBytes()
	if err != nil {
		return err
	}
	servers, err := parseServersJSON(data)
	if err != nil {
		return err
	}
	if _, ok := os.LookupEnv("OLLAMA_HOST"); ok {
		// Get the model from OLLAMA_MODEL environment variable.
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
	if len(servers) == 0 {
		return fmt.Errorf("no servers defined in silabs-servers.json")
	}
	allServers = servers
	return nil
}

func readServersJSONBytes() ([]byte, error) {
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
	return embeddedServersJSON, nil
}

func parseServersJSON(data []byte) ([]*LlmServer, error) {
	var servers []*LlmServer
	if err := json.Unmarshal(data, &servers); err != nil {
		return nil, fmt.Errorf("parse silabs-servers.json: %w", err)
	}
	return servers, nil
}

// Returns the default server (the first one in the allServers array)
func DefaultServer() *LlmServer {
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
