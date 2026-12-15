// SPDX-License-Identifier: Zlib
//
// Copyright (c) 2026 Silicon Labs

package ai_llm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"

	"github.com/tidwall/gjson"
)

const (
	ollamaURIChatCompletions = "/api/chat"
	ollamaURIEmbeddings      = "/embeddings"
	ollamaURITags            = "/api/tags"
)

// This file contains ollama integration

// Interface implementation for ollama server

type ollamaServerContext struct {
	serverUrl      string
	languageModel  string
	embeddingModel string
	apiKeyVariable string
}

func CreateOllamaServerContext(serverConfig *LlmServer, languageModel string, embeddingModel string) LlmContext {
	return ollamaServerContext{
		serverUrl:      serverConfig.ServerUrl,
		languageModel:  languageModel,
		embeddingModel: embeddingModel,
		apiKeyVariable: serverConfig.ApiKeyVariable,
	}
}

func (sc ollamaServerContext) ServerUrl(uri string) string {
	return sc.serverUrl + uri
}

func (sc ollamaServerContext) LanguageModel() string {
	return sc.languageModel
}
func (sc ollamaServerContext) EmbeddingModel() string {
	return sc.embeddingModel
}

func (sc ollamaServerContext) ApiKey() (string, error) {
	if sc.apiKeyVariable == "" {
		return "", nil
	}
	apiKey := os.Getenv(sc.apiKeyVariable)
	if apiKey == "" {
		return "", fmt.Errorf("missing API key environment variable: %s", sc.apiKeyVariable)
	}
	return apiKey, nil
}

func (sc ollamaServerContext) Embeddings(content string) ([]float64, error) {
	apiKey, err := sc.ApiKey()
	if err != nil {
		return nil, err
	}
	var input = ollamaEmbeddingsRequest{
		Model: sc.EmbeddingModel(),
		Input: content,
	}

	inputJson, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}

	result, err := ollamaRawApi(sc, apiKey, "POST", ollamaURIEmbeddings, []byte(inputJson))
	if err != nil {
		return nil, err
	}

	return ollamaExtractEmbeddings(result)
}

func (sc ollamaServerContext) Completion(request string) (string, error) {
	apiKey, err := sc.ApiKey()
	if err != nil {
		return "", err
	}

	if sc.LanguageModel() == "" {
		return "", fmt.Errorf("no language model specified for server at %s", sc.serverUrl)
	}

	var messages []ollamaCompletionMessage
	messages = append(messages, ollamaCompletionMessage{
		Role:    "user",
		Content: request,
	})

	var input = ollamaCompletionRequest{
		Model:    sc.LanguageModel(),
		Messages: messages,
		Stream:   false,
	}

	inputJson, err := json.Marshal(input)
	if err != nil {
		return "", err
	}
	result, err := ollamaRawApi(sc, apiKey, "POST", ollamaURIChatCompletions, inputJson)
	if err != nil {
		return "", err
	}

	return ollamaExtractFullResponse(result), nil
}

func ollamaExtractFullResponse(response *gjson.Result) string {
	if response == nil {
		return ""
	}
	return response.Get("message.content").String()
}

func (sc ollamaServerContext) RawApi(method string, uri string, inputJson []byte) (*gjson.Result, error) {
	auth, err := sc.ApiKey()
	if err != nil {
		return nil, err
	}
	return ollamaRawApi(sc, auth, method, uri, inputJson)
}

func (sc ollamaServerContext) PrintServerModelList() error {
	result, err := sc.RawApi("GET", ollamaURITags, nil)
	if err != nil {
		return err
	}
	res := result.Get("models.#.model")
	if len(res.Array()) == 0 {
		fmt.Printf("=======> RAW Answer from server '%s':\n\n%v\n\n<=======\n",
			sc.ServerUrl(""), result.Get("@pretty:{\"sortKeys\":true}"))
	} else {
		fmt.Printf("Model count: %d\n", len(res.Array()))
		for _, model := range res.Array() {
			fmt.Printf("   - %s\n", model.String())
		}
	}
	return nil
}

func (sc ollamaServerContext) PrintServerModelInfo() error {
	response, err := sc.RawApi("GET", ollamaURITags, nil)
	if err != nil {
		return err
	}
	fmt.Printf("Model info:\n %v\n", response.Get("@pretty:{\"sortKeys\":true}"))
	return nil
}

func (sc ollamaServerContext) PrintServerModelGroups() error {
	fmt.Println("Ollama doesn't implement model groups")
	return nil
}

func (sc ollamaServerContext) PrintServerKeyInfo() error {
	fmt.Println("Unimplemented")
	return nil
}

type ollamaCompletionMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ollamaCompletionRequest struct {
	Model    string                    `json:"model"`
	Messages []ollamaCompletionMessage `json:"messages"`
	Stream   bool                      `json:"stream"`
}

type ollamaEmbeddingsRequest struct {
	Model string `json:"model"`
	Input string `json:"input"`
}

func ollamaExtractEmbeddings(response *gjson.Result) ([]float64, error) {
	r := response.Get("data.0.embedding")
	var embeddings []float64
	for _, embedding := range r.Array() {
		floatValue, err := strconv.ParseFloat(embedding.String(), 64)
		if err != nil {
			return nil, err
		}
		embeddings = append(embeddings, floatValue)
	}
	return embeddings, nil
}

func ollamaRawApi(sc LlmContext, authorizationKey string, method string, uri string, inputJson []byte) (*gjson.Result, error) {
	client := createHttpClient()

	req, err := http.NewRequest(method, sc.ServerUrl(uri), bytes.NewBuffer(inputJson))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if authorizationKey != "" {
		req.Header.Set("Authorization", "Bearer "+authorizationKey)
	}

	response, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		responseData, err := io.ReadAll(response.Body)
		if err != nil {
			return nil, fmt.Errorf("HTTP %d: unable to read response body: %w", response.StatusCode, err)
		}
		return nil, fmt.Errorf("HTTP %d: %s", response.StatusCode, string(responseData))
	}

	responseData, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}

	fmt.Println(response.StatusCode, string(responseData))
	result := gjson.Parse(string(responseData))

	if result.Get("error").Exists() {
		errorMessage := result.Get("error.message").String()
		if errorMessage == "" {
			errorMessage = result.Get("error").String()
		}
		return nil, fmt.Errorf("error from server: %s", errorMessage)
	}
	return &result, nil
}
