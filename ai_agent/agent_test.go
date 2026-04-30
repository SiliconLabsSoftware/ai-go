/*
Copyright © 2026 Silicon Labs
Author: timotej.ecimovic@silabs.com
*/

package ai_agent

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/SiliconLabsSoftware/util-go/w_go"
)

// chdirRepoDotTest sets the process working directory to the repository's ".test/" directory
// (created if missing), for integration tests that run installs and CLIs.
func chdirRepoDotTest(t *testing.T) {
	t.Helper()
	_, file, _, ok := runtime.Caller(1)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(file), ".."))
	wd := filepath.Join(repoRoot, ".test")
	if err := os.MkdirAll(wd, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", wd, err)
	}
	t.Chdir(wd)
}

// TestAllAvailableAgentsSetupAndVersion activates each registered agent, runs Setup, then Version.
// It logs each reported version (use go test -v to see output). Setup may run installs or shell
// scripts (npm, curl installers), so this test needs network and appropriate tooling when not using the dummy agent.
// The working directory is the repository ".test/" directory for the whole test.
func TestAllAvailableAgentsSetupAndVersion(t *testing.T) {
	chdirRepoDotTest(t)

	f := &w_go.FeedbackStyle{NoEmoji: true, Quiet: true}

	for _, name := range AllAvailableAgents() {
		t.Run(name, func(t *testing.T) {
			ia, err := ActivateAgent(name)
			if err != nil {
				t.Fatalf("ActivateAgent(%q): %v", name, err)
			}
			if ia == nil {
				t.Fatal("ActivateAgent returned nil InstalledAgent")
			}

			if err := ia.Setup(f); err != nil {
				t.Fatalf("Setup(%q): %v", name, err)
			}

			ver, err := ia.Version()
			if err != nil {
				t.Fatalf("Version(%q): %v", name, err)
			}
			if strings.TrimSpace(ver) == "" {
				t.Errorf("Version(%q) returned empty string with no error", name)
			}

			t.Logf("agent %q (%s) version: %s", name, ia.Name(), ver)
		})
	}
}
