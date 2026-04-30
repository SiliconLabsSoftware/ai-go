package ai_llm

import (
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/tidwall/gjson"
)

func TestDefaultServer(t *testing.T) {
	s := DefaultServer()
	if s == nil {
		t.Fatal("DefaultServer() returned nil")
	}
	if s.Name == "" || s.ServerUrl == "" {
		t.Fatalf("DefaultServer() has empty fields: %+v", s)
	}
}

func TestCreateServerContext(t *testing.T) {
	for _, s := range allServers {
		t.Run(s.Name, func(t *testing.T) {
			ctx, err := CreateServerContext(s.Name, "", "")
			if err != nil {
				t.Fatalf("CreateServerContext(%q): %v", s.Name, err)
			}
			if ctx.ServerUrl("") != s.ServerUrl {
				t.Errorf("ServerUrl(\"\") = %q, want %q", ctx.ServerUrl(""), s.ServerUrl)
			}
			if ctx.LanguageModel() != s.DefaultLanguageModel {
				t.Errorf("LanguageModel() = %q, want %q", ctx.LanguageModel(), s.DefaultLanguageModel)
			}
			if ctx.EmbeddingModel() != s.DefaultEmbeddingModel {
				t.Errorf("EmbeddingModel() = %q, want %q", ctx.EmbeddingModel(), s.DefaultEmbeddingModel)
			}
		})
		for _, alias := range s.Alias {
			t.Run(s.Name+"_alias_"+alias, func(t *testing.T) {
				_, err := CreateServerContext(alias, "", "")
				if err != nil {
					t.Fatalf("CreateServerContext(%q): %v", alias, err)
				}
			})
		}
	}
}

func TestCreateServerContextInvalid(t *testing.T) {
	_, err := CreateServerContext("no-such-server", "", "")
	if err == nil {
		t.Fatal("expected error for unknown server")
	}
}

// TestAllServersBaseURLsReachable issues an HTTP GET to each configured server base URL.
// Any TCP-level response from the server (including HTTP 401/404) counts as the URL existing.
func TestAllServersBaseURLsReachable(t *testing.T) {
	if testing.Short() {
		t.Skip("skip network; run without -short to probe LLM server URLs")
	}

	client := &http.Client{Timeout: 30 * time.Second}

	for _, s := range allServers {
		t.Run(s.Name, func(t *testing.T) {
			t.Parallel()
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, s.ServerUrl, nil)
			if err != nil {
				t.Fatalf("NewRequest: %v", err)
			}
			resp, err := client.Do(req)
			if err != nil {
				t.Fatalf("GET %q: %v", s.ServerUrl, err)
			}
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode < 100 || resp.StatusCode > 599 {
				t.Fatalf("unexpected status code %d for %q", resp.StatusCode, s.ServerUrl)
			}
		})
	}
}

// TestAllServersAPIPathsReachable checks that common OpenAI-compatible paths resolve
// (same rule: connection success and a valid HTTP status means the URL exists).
func TestAllServersAPIPathsReachable(t *testing.T) {
	if testing.Short() {
		t.Skip("skip network; run without -short to probe LLM server URLs")
	}

	client := &http.Client{Timeout: 30 * time.Second}
	paths := []string{chatCompletion, embeddingsUri}

	for _, s := range allServers {
		for _, path := range paths {
			t.Run(s.Name+path, func(t *testing.T) {
				t.Parallel()
				full := s.ServerUrl + path
				req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, full, nil)
				if err != nil {
					t.Fatalf("NewRequest: %v", err)
				}
				resp, err := client.Do(req)
				if err != nil {
					t.Fatalf("GET %q: %v", full, err)
				}
				_, _ = io.Copy(io.Discard, resp.Body)
				_ = resp.Body.Close()
				if resp.StatusCode < 100 || resp.StatusCode > 599 {
					t.Fatalf("unexpected status code %d for %q", resp.StatusCode, full)
				}
			})
		}
	}
}

func TestExtractEmbeddings(t *testing.T) {
	raw := `{"data":[{"embedding":[1,2,3]}]}`
	r := gjson.Parse(raw)
	got, err := ExtractEmbeddings(&r)
	if err != nil {
		t.Fatalf("ExtractEmbeddings: %v", err)
	}
	if len(got) != 3 || got[0] != 1 || got[1] != 2 || got[2] != 3 {
		t.Fatalf("ExtractEmbeddings = %v", got)
	}
}

func TestEuclidianDistance(t *testing.T) {
	a := []float64{0, 0}
	b := []float64{3, 4}
	d, err := EuclidianDistance(a, b)
	if err != nil {
		t.Fatal(err)
	}
	if d != 5 {
		t.Fatalf("distance = %v, want 5", d)
	}
	_, err = EuclidianDistance(a, []float64{1})
	if err == nil {
		t.Fatal("expected error for length mismatch")
	}
}

func TestEuclidianDistanceGaspEmb(t *testing.T) {
	e := &GaspEmb{Embeddings: []float64{0, 0}}
	d, err := e.EuclidianDistance([]float64{0, 5})
	if err != nil {
		t.Fatal(err)
	}
	if d != 5 {
		t.Fatalf("distance = %v, want 5", d)
	}
}
