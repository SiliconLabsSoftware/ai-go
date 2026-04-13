package ai_agent

import (
	"sort"
	"testing"
)

func TestDefaultAgent(t *testing.T) {
	if got := DefaultAgent(); got != DUMMY {
		t.Errorf("DefaultAgent() = %q, want %q", got, DUMMY)
	}
}

func TestAgentReturnsKnownAgents(t *testing.T) {
	for _, name := range []string{CURSOR, COPILOT, CODEX, CLAUDE, OPENCODE, DUMMY} {
		ca := Agent(name)
		if ca.Name == "" {
			t.Errorf("Agent(%q) returned empty Name", name)
		}
		if ca.Binary == "" {
			t.Errorf("Agent(%q) returned empty Binary", name)
		}
		if ca.Url == "" {
			t.Errorf("Agent(%q) returned empty Url", name)
		}
		if ca.ActivationFunction == nil {
			t.Errorf("Agent(%q) returned nil ActivationFunction", name)
		}
	}
}

func TestAgentReturnsZeroValueForUnknown(t *testing.T) {
	ca := Agent("nonexistent-agent-9999")
	if ca.Name != "" {
		t.Errorf("Agent(unknown) returned non-empty Name: %q", ca.Name)
	}
}

func TestAllAvailableAgents(t *testing.T) {
	all := AllAvailableAgents()
	if len(all) == 0 {
		t.Fatal("AllAvailableAgents() returned empty slice")
	}
	if !sort.StringsAreSorted(all) {
		t.Errorf("AllAvailableAgents() is not sorted: %v", all)
	}
	seen := make(map[string]bool)
	for _, name := range all {
		if seen[name] {
			t.Errorf("duplicate agent name: %s", name)
		}
		seen[name] = true
	}
	for _, expected := range []string{CURSOR, COPILOT, CODEX, CLAUDE, OPENCODE, DUMMY} {
		if !seen[expected] {
			t.Errorf("AllAvailableAgents() missing %q", expected)
		}
	}
}

func TestAllEnabledAgents(t *testing.T) {
	enabled := AllEnabledAgents()
	if len(enabled) == 0 {
		t.Fatal("AllEnabledAgents() returned empty slice")
	}
	if !sort.StringsAreSorted(enabled) {
		t.Errorf("AllEnabledAgents() is not sorted: %v", enabled)
	}
	for _, name := range enabled {
		ca := Agent(name)
		if !ca.IsEnabled {
			t.Errorf("AllEnabledAgents() includes disabled agent %q", name)
		}
	}
}

func TestAllEnabledAgentsSubsetOfAvailable(t *testing.T) {
	available := make(map[string]bool)
	for _, name := range AllAvailableAgents() {
		available[name] = true
	}
	for _, name := range AllEnabledAgents() {
		if !available[name] {
			t.Errorf("enabled agent %q not in AllAvailableAgents()", name)
		}
	}
}

func TestActivateAgentSuccess(t *testing.T) {
	for _, name := range AllAvailableAgents() {
		active, err := ActivateAgent(name)
		if err != nil {
			t.Errorf("ActivateAgent(%q) returned error: %v", name, err)
			continue
		}
		if active == nil {
			t.Errorf("ActivateAgent(%q) returned nil", name)
			continue
		}
		if active.Name() == "" {
			t.Errorf("ActivateAgent(%q).Name() is empty", name)
		}
	}
}

func TestActivateAgentUnknown(t *testing.T) {
	_, err := ActivateAgent("nonexistent-agent-9999")
	if err == nil {
		t.Error("ActivateAgent(unknown) should return error")
	}
}

func TestHttpHeadersFromMap(t *testing.T) {
	tests := []struct {
		name  string
		input map[string]string
		want  int
	}{
		{"nil map", nil, 0},
		{"empty map", map[string]string{}, 0},
		{"single header", map[string]string{"Authorization": "Bearer tok"}, 1},
		{"multiple headers", map[string]string{"Authorization": "Bearer tok", "X-Custom": "val"}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := httpHeadersFromMap(tt.input)
			if len(got) != tt.want {
				t.Errorf("httpHeadersFromMap() returned %d headers, want %d", len(got), tt.want)
			}
			for _, h := range got {
				if tt.input[h.HeaderName] != h.HeaderContent {
					t.Errorf("header %q = %q, want %q", h.HeaderName, h.HeaderContent, tt.input[h.HeaderName])
				}
			}
		})
	}
}

func TestHttpHeadersToMap(t *testing.T) {
	tests := []struct {
		name  string
		input []HttpHeader
		want  int
	}{
		{"nil slice", nil, 0},
		{"empty slice", []HttpHeader{}, 0},
		{"single header", []HttpHeader{{HeaderName: "Auth", HeaderContent: "Bearer x"}}, 1},
		{"multiple headers", []HttpHeader{
			{HeaderName: "Auth", HeaderContent: "Bearer x"},
			{HeaderName: "X-Custom", HeaderContent: "val"},
		}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := httpHeadersToMap(tt.input)
			if len(got) != tt.want {
				t.Errorf("httpHeadersToMap() returned %d entries, want %d", len(got), tt.want)
			}
			for _, h := range tt.input {
				if got[h.HeaderName] != h.HeaderContent {
					t.Errorf("map[%q] = %q, want %q", h.HeaderName, got[h.HeaderName], h.HeaderContent)
				}
			}
		})
	}
}

func TestHttpHeadersRoundTrip(t *testing.T) {
	original := map[string]string{
		"Authorization": "Bearer token123",
		"X-Request-Id":  "abc-def",
	}
	headers := httpHeadersFromMap(original)
	result := httpHeadersToMap(headers)
	for k, v := range original {
		if result[k] != v {
			t.Errorf("roundtrip: key %q = %q, want %q", k, result[k], v)
		}
	}
}
