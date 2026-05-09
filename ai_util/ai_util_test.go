package ai_util

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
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
func (f *fakeLlm) PrintServerModelList() error    { return nil }
func (f *fakeLlm) PrintServerModelInfo() error    { return nil }
func (f *fakeLlm) PrintServerModelGroups() error  { return nil }
func (f *fakeLlm) PrintServerKeyInfo() error      { return nil }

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

func TestExtractResponses_nil(t *testing.T) {
	if got := ExtractResponses(nil); got != nil {
		t.Fatalf("want nil, got %#v", got)
	}
}

func TestExtractResponses_valid(t *testing.T) {
	raw := `{"choices":[{"message":{"content":"first"}},{"message":{"content":"second"}}]}`
	r := gjson.Parse(raw)
	got := ExtractResponses(&r)
	if len(got) != 2 {
		t.Fatalf("len = %d", len(got))
	}
	if got[0].String() != "first" || got[1].String() != "second" {
		t.Fatalf("got %#v, %#v", got[0].String(), got[1].String())
	}
}

func TestExtractFullResponse(t *testing.T) {
	raw := `{"choices":[{"message":{"content":"hello"}},{"message":{"content":"world"}}]}`
	r := gjson.Parse(raw)
	got := ExtractFullResponse(&r)
	want := "\nhello\nworld"
	if got != want {
		t.Fatalf("ExtractFullResponse = %q, want %q", got, want)
	}
}

func TestExtractFullResponse_emptyChoices(t *testing.T) {
	raw := `{"choices":[]}`
	r := gjson.Parse(raw)
	if got := ExtractFullResponse(&r); got != "" {
		t.Fatalf("want empty, got %q", got)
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

func TestPrintEmbeddings(t *testing.T) {
	var sc fakeLlm
	out := captureStdout(t, func() {
		PrintEmbeddings(&sc, []float64{0.25, 0.75})
	})
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 || lines[0] != "0.25" || lines[1] != "0.75" {
		t.Fatalf("unexpected output: %q", out)
	}
}

func TestPrintResponse_plain(t *testing.T) {
	var sc fakeLlm
	raw := `{"choices":[{"message":{"content":"line one"}},{"message":{"content":"` + "```" + `"}},{"message":{"content":"line two"}}]}`
	r := gjson.Parse(raw)
	out := captureStdout(t, func() {
		PrintResponse(&sc, &r, false)
	})
	if !strings.Contains(out, "line one") || !strings.Contains(out, "line two") {
		t.Fatalf("unexpected output: %q", out)
	}
	if strings.Contains(out, "```") {
		t.Fatalf("backtick-only choice should be skipped: %q", out)
	}
}

func TestPrintResponse_envelope(t *testing.T) {
	var sc fakeLlm
	raw := `{"choices":[{"message":{"content":"answer"}}]}`
	r := gjson.Parse(raw)
	out := captureStdout(t, func() {
		PrintResponse(&sc, &r, true)
	})
	if !strings.Contains(out, "Answer 0") || !strings.Contains(out, "answer") {
		t.Fatalf("unexpected output: %q", out)
	}
	if !strings.Contains(out, "https://example.test") || !strings.Contains(out, "test-llm") {
		t.Fatalf("expected server URL and model in envelope: %q", out)
	}
}

func TestPrintResponse_envelope_noChoices_fallsBackToRaw(t *testing.T) {
	var sc fakeLlm
	raw := `{"choices":[],"model":"x"}`
	r := gjson.Parse(raw)
	out := captureStdout(t, func() {
		PrintResponse(&sc, &r, true)
	})
	if !strings.Contains(out, "RAW Answer") {
		t.Fatalf("expected raw fallback: %q", out)
	}
}

func TestModifySingleFile_readError(t *testing.T) {
	var sc fakeLlm
	_, err := ModifySingleFile(&sc, filepath.Join(t.TempDir(), "nope.txt"), "x")
	if err == nil || !os.IsNotExist(err) {
		t.Fatalf("want not exist, got %v", err)
	}
}

func TestModifySingleFile_success(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.go")
	if err := os.WriteFile(path, []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := gjson.Parse(`{"ok":true}`)
	f := &fakeLlm{result: &res}
	got, err := ModifySingleFile(f, path, "add comments")
	if err != nil {
		t.Fatal(err)
	}
	if got.Get("ok").Bool() != true {
		t.Fatalf("unexpected result: %v", got)
	}
	if !strings.Contains(f.lastPrompt, "package main") {
		t.Fatalf("prompt should include file body: %q", f.lastPrompt)
	}
	if !strings.Contains(f.lastPrompt, "add comments") {
		t.Fatalf("prompt should include instruction: %q", f.lastPrompt)
	}
}

func TestModifyMultipleFiles_readError(t *testing.T) {
	var sc fakeLlm
	missing := filepath.Join(t.TempDir(), "missing.go")
	good := filepath.Join(t.TempDir(), "ok.go")
	if err := os.WriteFile(good, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := ModifyMultipleFiles(&sc, []string{good, missing}, "instr")
	if err == nil || !os.IsNotExist(err) {
		t.Fatalf("want not exist, got %v", err)
	}
}

func TestModifyMultipleFiles_success(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.txt")
	b := filepath.Join(dir, "b.txt")
	if err := os.WriteFile(a, []byte("alpha"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, []byte("beta"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := gjson.Parse(`{}`)
	f := &fakeLlm{result: &res}
	_, err := ModifyMultipleFiles(f, []string{a, b}, "merge")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.lastPrompt, "alpha") || !strings.Contains(f.lastPrompt, "beta") {
		t.Fatalf("prompt should include both bodies: %q", f.lastPrompt)
	}
	if !strings.Contains(f.lastPrompt, "merge") {
		t.Fatalf("prompt should include instruction: %q", f.lastPrompt)
	}
}
