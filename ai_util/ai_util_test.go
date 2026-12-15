// SPDX-License-Identifier: Zlib
//
// Copyright (c) 2026 Silicon Labs

package ai_util

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/SiliconLabsSoftware/ai-go/ai_llm"
	"github.com/tidwall/gjson"
)

type fakeLlm struct {
	lastPrompt string
	result     *gjson.Result
	err        error
}

func (f *fakeLlm) ServerUrl(uri string) string { return "https://example.test" + uri }
func (f *fakeLlm) LanguageModel() string       { return "test-llm" }
func (f *fakeLlm) EmbeddingModel() string      { return "test-emb" }
func (f *fakeLlm) Completion(request string) (*gjson.Result, error) {
	f.lastPrompt = request
	return f.result, f.err
}
func (f *fakeLlm) Embeddings(content string) ([]float64, error) { return nil, nil }
func (f *fakeLlm) ApiKey() (string, error)                      { return "", nil }
func (f *fakeLlm) RawApi(method string, uri string, inputJson []byte) (*gjson.Result, error) {
	return nil, nil
}
func (f *fakeLlm) PrintServerModelList() error   { return nil }
func (f *fakeLlm) PrintServerModelInfo() error   { return nil }
func (f *fakeLlm) PrintServerModelGroups() error { return nil }
func (f *fakeLlm) PrintServerKeyInfo() error     { return nil }

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w

	fn()

	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, r); err != nil {
		t.Fatal(err)
	}
	_ = r.Close()
	os.Stdout = old
	return buf.String()
}

func TestSplitLines(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{"empty", "", nil},
		{"single line no newline", "hello", []string{"hello"}},
		{"single line with newline", "hello\n", []string{"hello"}},
		{"two lines", "a\nb", []string{"a", "b"}},
		{"two lines trailing nl", "a\nb\n", []string{"a", "b"}},
		{"blank line preserved", "a\n\nb", []string{"a", "", "b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := SplitLines(tt.in)
			if len(got) != len(tt.want) {
				t.Fatalf("len = %d, want %d: %#v", len(got), len(tt.want), got)
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Errorf("[%d] = %q, want %q", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestPrintPrompt(t *testing.T) {
	out := captureStdout(t, func() { PrintPrompt("do the thing") })
	if !strings.Contains(out, "=======> Prompt:") || !strings.Contains(out, "do the thing") {
		t.Fatalf("unexpected output: %q", out)
	}
}

func TestPrintEmbeddingData_nil(t *testing.T) {
	out := captureStdout(t, func() { PrintEmbeddingData(nil, false) })
	if !strings.Contains(out, "Nil data.") {
		t.Fatalf("unexpected output: %q", out)
	}
}

func TestPrintEmbeddingData_withEmbeddings(t *testing.T) {
	ts := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	emb := &ai_llm.GaspEmb{
		RelativePath:    "pkg/foo.go",
		Hash:            "abc",
		Server:          "litellm",
		Model:           "m1",
		CalculationTime: ts,
		Embeddings:      []float64{1.5, 2.5},
	}
	out := captureStdout(t, func() { PrintEmbeddingData(emb, true) })
	for _, fragment := range []string{"litellm", "m1", "pkg/foo.go", "2", "abc", "1.500000", "2.500000"} {
		if !strings.Contains(out, fragment) {
			t.Errorf("output missing %q in:\n%s", fragment, out)
		}
	}
}
