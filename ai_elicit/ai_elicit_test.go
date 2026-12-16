// SPDX-License-Identifier: Zlib
//
// Copyright (c) 2026 Silicon Labs

package elicit

import (
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
)

func TestMakeChooseOneOfMany(t *testing.T) {
	theChoices := []string{"Terraria", "Minecraft", "Nioh 3", "Salt and Sanctuary"}
	elicitParams := Elicitation.MakeChooseOneOfMany("This is a test choice", "Pick something -- you should see strings, not numbers",
		theChoices)

	// verify the message and more importantly the schema are valid.
	assert.Equal(t, "This is a test choice", elicitParams.Message)

	expectedMap := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"choice": map[string]any{
				"type":        "string",
				"description": "This is a test choice",
				"title":       "Pick something -- you should see strings, not numbers",
				"enum":        []string{"0", "1", "2", "3"},
				"enumNames":   []string{"Terraria", "Minecraft", "Nioh 3", "Salt and Sanctuary"},
			},
		},
		"required": []string{"choice"},
	}

	assert.Equal(t, expectedMap, elicitParams.RequestedSchema)
}

// response is still crafted manually by the test based on observation of how other tools provide
// responses that work AND based on the actual specification of MCP responses itself.
func TestParseChooseOneOfMany(t *testing.T) {
	tests := []struct {
		name string
		// input from client (and thus to function)
		clientResult *mcp.ElicitResult

		// expected output from function
		expectedChoice int    // only relevant if errorContains is empty.
		errorContains  string // if non-empty, this error is expected.
	}{
		{
			name: "successfully choose option 2 (zero indexed) Nioh 3",
			clientResult: &mcp.ElicitResult{
				Action: "accept",
				Content: map[string]any{
					"choice": "2",
				},
			},
			expectedChoice: 2,
		},
		{
			name: "client cancels",
			clientResult: &mcp.ElicitResult{
				Action: "cancel",
			},
			errorContains: "user cancelled",
		},
		{
			name: "client issue - choice cannot be converted to integer",
			clientResult: &mcp.ElicitResult{
				Action: "accept",
				Content: map[string]any{
					"choice": "tree-fity",
				},
			},
			errorContains: "client returned invalid choice",
		},
		{
			name: "client accepts but no content",
			clientResult: &mcp.ElicitResult{
				Action:  "accept",
				Content: nil,
			},
			errorContains: "no valid choice made for elicitation despite acceptance",
		},
		{
			name: "client accepts but content does not have choice key",
			clientResult: &mcp.ElicitResult{
				Action: "accept",
				Content: map[string]any{
					"other": "value",
				},
			},
			errorContains: "no valid choice made for elicitation despite acceptance",
		},
		{
			name: "client did type conversion it should not have done",
			clientResult: &mcp.ElicitResult{
				Action: "accept",
				Content: map[string]any{
					"choice": 16,
				},
			},
			errorContains: "client returned invalid choice (not a string representing an integer)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			choice, err := Elicitation.ParseChooseOneOfMany(tt.clientResult)
			if tt.errorContains != "" {
				if assert.Error(t, err) {
					assert.Contains(t, err.Error(), tt.errorContains)
				}
			} else {
				if assert.NoError(t, err) {
					assert.Equal(t, tt.expectedChoice, choice)
				}
			}

		})
	}
}
