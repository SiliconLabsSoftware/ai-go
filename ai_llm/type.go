// SPDX-License-Identifier: Zlib
//
// Copyright (c) 2026 Silicon Labs

package ai_llm

import (
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/tidwall/gjson"
)

// LlmHostType identifies the backend protocol / runtime for an LLM server.
type LlmHostType string

const (
	LlmHostTypeVllm   LlmHostType = "vllm"
	LlmHostTypeOllama LlmHostType = "ollama"
)

func (h *LlmHostType) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		*h = ""
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	switch LlmHostType(s) {
	case LlmHostTypeVllm, LlmHostTypeOllama:
		*h = LlmHostType(s)
		return nil
	default:
		return fmt.Errorf("invalid server_type %q", s)
	}
}

func (h LlmHostType) MarshalJSON() ([]byte, error) {
	return json.Marshal(string(h))
}

// Individual server
type LlmServer struct {
	Name                  string      `json:"name"`
	Alias                 []string    `json:"alias,omitempty"`
	ServerUrl             string      `json:"server_url"`
	ServerType            LlmHostType `json:"server_type"`
	DefaultLanguageModel  string      `json:"default_language_model"`
	DefaultEmbeddingModel string      `json:"default_embedding_model"`
	ApiKeyVariable        string      `json:"api_key_variable"` // Environment variable that holds the key
}

// Toplevel context for a specific LLM. This interface represents the abstraction of a specific LLM server type and instance.
type LlmContext interface {
	ServerUrl(uri string) string                                               // Construct a full URL to a given uri.
	LanguageModel() string                                                     // Model to use
	EmbeddingModel() string                                                    // Embedding model to use
	Completion(request string) (string, error)                                 // Performs a prompt completion.
	Embeddings(content string) ([]float64, error)                              // Performs an embeddings query.
	ApiKey() (string, error)                                                   // Returns the specific API key.
	RawApi(method string, uri string, inputJson []byte) (*gjson.Result, error) // Run a raw API call and print result.
	PrintServerModelList() error
	PrintServerModelInfo() error
	PrintServerModelGroups() error
	PrintServerKeyInfo() error
}

type GaspAllEmbs struct {
	Embeddings []GaspEmb `json:"embeddings"`
}

type GaspEmb struct {
	RelativePath    string    `json:"relativePath"`
	Hash            string    `json:"hash"`
	Server          string    `json:"server"`
	Model           string    `json:"model"`
	CalculationTime time.Time `json:"calculationTime"`
	Embeddings      []float64 `json:"embeddings"`
}

func EuclidianDistance(x []float64, y []float64) (float64, error) {
	sum := 0.0
	if len(x) != len(y) {
		return -1, fmt.Errorf("vectors must have the same length")
	}
	for i := 0; i < len(x); i++ {
		sum += (x[i] - y[i]) * (x[i] - y[i])
	}
	return math.Sqrt(sum), nil
}

func (src *GaspEmb) EuclidianDistance(dest []float64) (float64, error) {
	return EuclidianDistance(src.Embeddings, dest)
}
