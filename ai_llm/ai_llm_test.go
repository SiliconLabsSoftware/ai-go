package ai_llm

import (
	"encoding/json"
	"testing"

	"github.com/tidwall/gjson"
)

func TestLlmHostTypeJSON(t *testing.T) {
	var h LlmHostType
	if err := json.Unmarshal([]byte(`"vllm"`), &h); err != nil || h != LlmHostTypeVllm {
		t.Fatalf(`Unmarshal "vllm": err=%v got=%q`, err, h)
	}
	if err := json.Unmarshal([]byte(`"ollama"`), &h); err != nil || h != LlmHostTypeOllama {
		t.Fatalf(`Unmarshal "ollama": err=%v got=%q`, err, h)
	}
	if err := json.Unmarshal([]byte(`"unknown"`), &h); err == nil {
		t.Fatal("expected error for unknown server_type")
	}
}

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
		if s.ServerType != LlmHostTypeVllm && s.ServerType != LlmHostTypeOllama {
			continue
		}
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

func TestExtractEmbeddings(t *testing.T) {
	raw := `{"data":[{"embedding":[1,2,3]}]}`
	r := gjson.Parse(raw)
	got, err := vllmExtractEmbeddings(&r)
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
