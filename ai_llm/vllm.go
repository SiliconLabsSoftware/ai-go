/*
Copyright © 2024 Silicon Labs.
*/
package ai_llm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/tidwall/gjson"
)

var httpTimeoutS = 600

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
	apiKey := os.Getenv(sc.apiKeyVariable)
	if apiKey == "" {
		return "", fmt.Errorf("missing API key environment variable: %s", sc.apiKeyVariable)
	} else {
		return apiKey, nil
	}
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

	result, err := vllmRawApi(sc, apiKey, "POST", embeddingsUri, []byte(inputJson))
	if err != nil {
		return nil, err
	}

	return ExtractEmbeddings(result)
}

func (sc vllmServerContext) Completion(request string) (*gjson.Result, error) {
	apiKey, err := sc.ApiKey()
	if err != nil {
		return nil, err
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
		return nil, err
	}

	return vllmRawApi(sc, apiKey, "POST", chatCompletion, inputJson)
}

func (sc vllmServerContext) RawApi(method string, uri string, inputJson []byte) (*gjson.Result, error) {
	auth, err := sc.ApiKey()
	if err != nil {
		return nil, err
	}
	return vllmRawApi(sc, auth, method, uri, inputJson)
}

// API URIs.
const chatCompletion = "/chat/completions"
const embeddingsUri = "/embeddings"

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

func ExtractEmbeddings(response *gjson.Result) ([]float64, error) {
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

func HttpTimeoutSeconds() int {
	return httpTimeoutS
}

func SetHttpTimeoutSeconds(seconds int) {
	httpTimeoutS = seconds
}

// Create default HTTP client under the hood.
func createHttpClient() *http.Client {
	tr := &http.Transport{}
	return &http.Client{
		Transport: tr,
		Timeout:   time.Duration(httpTimeoutS) * time.Second,
	}
}
