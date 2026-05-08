package ai_llm

import (
	"fmt"
	"slices"
	"strings"
)

// List of default built-in available servers.
// The default server, if you don't specify any --server arguments
// is the first one in the list.
var allServers = []*LlmServer{
	{
		Name:                  "litellm",
		Alias:                 []string{"l"},
		ServerUrl:             "https://litellm.silabs.net",
		ServerType:            "vllm",
		DefaultLanguageModel:  "local-default",
		DefaultEmbeddingModel: "databricks-gte-large-en",
		ApiKeyVariable:        "LITELLM_SILABS_NET",
	},
	{
		Name:                  "litellm-aus",
		Alias:                 []string{"a"},
		ServerUrl:             "https://litellm-aus.silabs.net",
		ServerType:            "vllm",
		DefaultLanguageModel:  "local-default",
		DefaultEmbeddingModel: "databricks-gte-large-en",
		ApiKeyVariable:        "LITELLM_AUS_SILABS_NET",
	},
	{
		Name:                  "prod",
		Alias:                 []string{"p", "production"},
		ServerUrl:             "https://genai-search-prod-litellm.silabs.net",
		ServerType:            "vllm",
		DefaultLanguageModel:  "gemma3:27b",
		DefaultEmbeddingModel: "databricks-gte-large-en",
		ApiKeyVariable:        "LITELLM_API_KEY_PROD",
	},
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
			if s.ServerType == "vllm" {
				return CreateVllmServerContext(s, llmToUse, embToUse), nil
			} else {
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
