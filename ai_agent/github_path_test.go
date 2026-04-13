/*
Copyright © 2026 Silicon Labs
*/

package ai_agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAppendBinaryLocationToGithubPath_skipsEmptyBinaryLocation(t *testing.T) {
	t.Setenv("GITHUB_PATH", t.TempDir()+"/pathfile")
	err := AppendBinaryLocationToGithubPath(ConfiguredAgent{BinaryLocation: ""})
	if err != nil {
		t.Fatal(err)
	}
}

func TestAppendBinaryLocationToGithubPath_skipsWithoutEnv(t *testing.T) {
	t.Setenv("GITHUB_PATH", "")
	err := AppendBinaryLocationToGithubPath(ConfiguredAgent{BinaryLocation: "/opt/bin"})
	if err != nil {
		t.Fatal(err)
	}
}

func TestAppendBinaryLocationToGithubPath_appendsLine(t *testing.T) {
	dir := t.TempDir()
	pathFile := filepath.Join(dir, "github_path")
	if err := os.WriteFile(pathFile, []byte("existing\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GITHUB_PATH", pathFile)

	err := AppendBinaryLocationToGithubPath(ConfiguredAgent{BinaryLocation: "/usr/local/extra"})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(pathFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(data), "/usr/local/extra\n") {
		t.Fatalf("expected suffix /usr/local/extra\\n, got %q", string(data))
	}
}

func TestAppendBinaryLocationToGithubPath_appendsEachCall(t *testing.T) {
	dir := t.TempDir()
	pathFile := filepath.Join(dir, "github_path")
	line := "/same/path"
	if err := os.WriteFile(pathFile, []byte(line+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GITHUB_PATH", pathFile)

	if err := AppendBinaryLocationToGithubPath(ConfiguredAgent{BinaryLocation: line}); err != nil {
		t.Fatal(err)
	}
	if err := AppendBinaryLocationToGithubPath(ConfiguredAgent{BinaryLocation: line}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(pathFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(data), line) != 3 {
		t.Fatalf("expected 3 occurrences (initial + 2 appends), got %q", string(data))
	}
}
