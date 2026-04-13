package ai_agent

import "testing"

func TestGetAgentCLIInfoUnknown(t *testing.T) {
	_, err := GetAgentCLIInfo("nonexistent-agent-9999")
	if err == nil {
		t.Fatal("GetAgentCLIInfo(unknown) should error")
	}
}

func TestGetAgentCLIInfoOpenCodeEnvVars(t *testing.T) {
	info, err := GetAgentCLIInfo(OPENCODE)
	if err != nil {
		t.Fatalf("GetAgentCLIInfo(opencode): %v", err)
	}
	if len(info.EnvVars) != 3 {
		t.Fatalf("len(EnvVars) = %d, want 3", len(info.EnvVars))
	}
	names := make(map[string]bool)
	for _, ev := range info.EnvVars {
		names[ev.Name] = true
		if ev.Required {
			t.Errorf("OpenCode SILABS vars should not be marked required (setup skips when unset): %s", ev.Name)
		}
	}
	for _, want := range []string{"SILABS_LITELLM_TOKEN", "SILABS_LITELLM_SERVER", "SILABS_LITELLM_MODEL"} {
		if !names[want] {
			t.Errorf("missing env var doc %q", want)
		}
	}
}

func TestGetAgentCLIInfoDummyNoEnvVars(t *testing.T) {
	info, err := GetAgentCLIInfo(DUMMY)
	if err != nil {
		t.Fatalf("GetAgentCLIInfo(dummy): %v", err)
	}
	if len(info.EnvVars) != 0 {
		t.Errorf("dummy agent should have no EnvVars in Gavel, got %d", len(info.EnvVars))
	}
}

func TestGetAgentCLIInfoCursorCopilotAuthEnv(t *testing.T) {
	t.Run("cursor", func(t *testing.T) {
		info, err := GetAgentCLIInfo(CURSOR)
		if err != nil {
			t.Fatalf("GetAgentCLIInfo(cursor): %v", err)
		}
		if len(info.EnvVars) != 2 {
			t.Fatalf("len(EnvVars) = %d, want 2", len(info.EnvVars))
		}
		byName := make(map[string]EnvVarDoc, len(info.EnvVars))
		for _, ev := range info.EnvVars {
			byName[ev.Name] = ev
		}
		api, ok := byName["CURSOR_API_KEY"]
		if !ok {
			t.Fatal("missing CURSOR_API_KEY env var doc")
		}
		if !api.Required {
			t.Error("CURSOR_API_KEY should be Required")
		}
		model, ok := byName["CURSOR_MODEL"]
		if !ok {
			t.Fatal("missing CURSOR_MODEL env var doc")
		}
		if model.Required {
			t.Error("CURSOR_MODEL should not be Required")
		}
	})
	t.Run("copilot", func(t *testing.T) {
		info, err := GetAgentCLIInfo(COPILOT)
		if err != nil {
			t.Fatalf("GetAgentCLIInfo(copilot): %v", err)
		}
		if len(info.EnvVars) != 2 {
			t.Fatalf("len(EnvVars) = %d, want 2", len(info.EnvVars))
		}
		byName := make(map[string]EnvVarDoc, len(info.EnvVars))
		for _, ev := range info.EnvVars {
			byName[ev.Name] = ev
		}
		tok, ok := byName["COPILOT_GITHUB_TOKEN"]
		if !ok {
			t.Fatal("missing COPILOT_GITHUB_TOKEN env var doc")
		}
		if !tok.Required {
			t.Error("COPILOT_GITHUB_TOKEN should be Required")
		}
		model, ok := byName["COPILOT_MODEL"]
		if !ok {
			t.Fatal("missing COPILOT_MODEL env var doc")
		}
		if model.Required {
			t.Error("COPILOT_MODEL should not be Required")
		}
	})
}
