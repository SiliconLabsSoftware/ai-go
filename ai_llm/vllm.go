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
	vllmURIChatCompletions = "/chat/completions"
	vllmURIEmbeddings      = "/embeddings"
	vllmURIModels          = "/models"
	vllmURIModelInfo       = "/model/info"
	vllmURIModelGroupInfo  = "/model_group/info"
	vllmURIKeyInfo         = "/key/info"
)

// Interface implementation for VLLM server

type vllmServerContext struct {
	serverUrl      string
	languageModel  string
	embeddingModel string
	apiKeyVariable string
}

func CreateVllmServerContext(serverConfig *LlmServer, languageModel string, embeddingModel string) LlmContext {
	return vllmServerContext{
		serverUrl:      serverConfig.ServerUrl,
		languageModel:  languageModel,
		embeddingModel: embeddingModel,
		apiKeyVariable: serverConfig.ApiKeyVariable,
	}
}

func (sc vllmServerContext) ServerUrl(uri string) string {
	return sc.serverUrl + uri
}

func (sc vllmServerContext) LanguageModel() string {
	return sc.languageModel
}
func (sc vllmServerContext) EmbeddingModel() string {
	return sc.embeddingModel
}

func (sc vllmServerContext) ApiKey() (string, error) {
	if sc.apiKeyVariable == "" {
		return "", nil
	}
	apiKey := os.Getenv(sc.apiKeyVariable)
	if apiKey == "" {
		return "", fmt.Errorf("missing API key environment variable: %s", sc.apiKeyVariable)
	}
	return apiKey, nil
}

func (sc vllmServerContext) Embeddings(content string) ([]float64, error) {
	apiKey, err := sc.ApiKey()
	if err != nil {
		return nil, err
	}
	var input = vllmEmbeddingsRequest{
		Model: sc.EmbeddingModel(),
		Input: content,
	}

	inputJson, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}

	result, err := vllmRawApi(sc, apiKey, "POST", vllmURIEmbeddings, []byte(inputJson))
	if err != nil {
		return nil, err
	}

	return vllmExtractEmbeddings(result)
}

func (sc vllmServerContext) Completion(request string) (string, error) {
	apiKey, err := sc.ApiKey()
	if err != nil {
		return "", err
	}

	if sc.LanguageModel() == "" {
		return "", fmt.Errorf("no language model specified for server at %s", sc.serverUrl)
	}

	var input = vllmCompletionRequest{
		Model: sc.LanguageModel(),
		Messages: []vllmCompletionMessage{
			{
				Role:    "user",
				Content: request,
			},
		},
		Temperature: 1,
		Stream:      false,
	}

	inputJson, err := json.Marshal(input)
	if err != nil {
		return "", err
	}
	result, err := vllmRawApi(sc, apiKey, "POST", vllmURIChatCompletions, inputJson)
	if err != nil {
		return "", err
	}

	return vllmExtractFullResponse(result), nil
}

func vllmExtractResponses(response *gjson.Result) []gjson.Result {
	if response == nil {
		return nil
	}
	return response.Get("choices.#.message.content").Array()
}

func vllmExtractFullResponse(response *gjson.Result) string {
	resp := ""
	resps := vllmExtractResponses(response)
	for _, choice := range resps {
		resp = resp + "\n" + choice.String()
	}
	return resp
}

func (sc vllmServerContext) RawApi(method string, uri string, inputJson []byte) (*gjson.Result, error) {
	auth, err := sc.ApiKey()
	if err != nil {
		return nil, err
	}
	return vllmRawApi(sc, auth, method, uri, inputJson)
}

func (sc vllmServerContext) PrintServerModelList() error {
	result, err := sc.RawApi("GET", vllmURIModels, nil)
	if err != nil {
		return err
	}
	res := result.Get("data.#.id")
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

func (sc vllmServerContext) PrintServerModelInfo() error {
	response, err := sc.RawApi("GET", vllmURIModelInfo, nil)
	if err != nil {
		return err
	}
	fmt.Printf("Model info:\n %v\n", response.Get("@pretty:{\"sortKeys\":true}"))
	return nil
}

func (sc vllmServerContext) PrintServerModelGroups() error {
	response, err := sc.RawApi("GET", vllmURIModelGroupInfo, nil)
	if err != nil {
		return err
	}
	fmt.Printf("Model group info:\n %v\n", response.Get("@pretty:{\"sortKeys\":true}"))
	return nil
}

func (sc vllmServerContext) PrintServerKeyInfo() error {
	result, err := sc.RawApi("GET", vllmURIKeyInfo, nil)
	if err != nil {
		return err
	}
	fmt.Printf("Key info:\n %v\n", result.Get("@pretty:{\"sortKeys\":true}"))
	return nil
}

type vllmCompletionMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type vllmCompletionRequest struct {
	Model       string                  `json:"model"`
	Messages    []vllmCompletionMessage `json:"messages"`
	Temperature float32                 `json:"temperature"`
	Stream      bool                    `json:"stream"`
}

type vllmEmbeddingsRequest struct {
	Model string `json:"model"`
	Input string `json:"input"`
}

func vllmExtractEmbeddings(response *gjson.Result) ([]float64, error) {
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

func vllmRawApi(sc LlmContext, authorizationKey string, method string, uri string, inputJson []byte) (*gjson.Result, error) {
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
