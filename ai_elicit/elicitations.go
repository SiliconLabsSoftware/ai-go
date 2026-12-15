// SPDX-License-Identifier: Zlib
//
// Copyright (c) 2026 Silicon Labs

// Functions related to making elicitation requests and then parsing said responses. These are primarily a layer above
// raw JSON construction to make using them easier. All these are based on the latest ACCEPTED MCP elicitation spec,
// found here: https://modelcontextprotocol.io/specification/2025-11-25/client/elicitation
package elicit

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// encapsulates elicitation functions under a single umbrella.
type ElicitationContainer struct{}

var Elicitation ElicitationContainer

// Creates a multiple choice elicitation request (enum) according to MCP elicitation spec. This is intended for when
// there isn't really a clean 'string' enum and the caller is expecting to just map back which index of the passed
// slice the user is interested in. Presents the choices as strings but internally handles string-to-int conversions
// for internal data.
// This elicitation parameter should be used via the mcp.ServerSession.Elicit or similar functions.
func (ElicitationContainer) MakeChooseOneOfMany(description string, title string, choices []string) *mcp.ElicitParams {
	// The internal index number will map back to
	// our original slice to determine the choice the user actually picked.
	stringIndices := make([]string, len(choices))

	for i := range choices {
		// the spec has 'enum' example as a string, not an integer. In testing, having it just be an integer
		// makes some clients misinterpret the actual request. They must be strings.
		stringIndices[i] = fmt.Sprintf("%d", i)
	}

	elicitParams := mcp.ElicitParams{
		Message: description,
		RequestedSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"choice": map[string]any{
					"type":        "string",
					"description": description,
					"title":       title,
					"enum":        stringIndices,
					"enumNames":   choices,
				},
			},
			// It might seem redundant, but if this is NOT here, clients sometimes show 'This is a test choice'
			// automatically.
			"required": []string{"choice"},
		},
	}
	return &elicitParams
}

// Parses an elicit response with the expectation that the response came from a multiple choice elicit request
// (such as one created from MakeChooseOneOfMany). Returns the index corresponding to the choices slice the user picked
// based on the original 'MakeChooseOneOfMany' call, or an error if the user did not accept this elicitation action, or
// if the client response was somehow faulty and did not properly follow MCP elicitation protocol.
func (ElicitationContainer) ParseChooseOneOfMany(result *mcp.ElicitResult) (int, error) {
	// Handle user response
	if result.Action != "accept" {
		return 0, errors.New("user cancelled")
	}

	// Extract the choice from user's response. The single choice will just be a number matching one slice entry
	// from the original list.
	if choiceVal, exists := result.Content["choice"]; exists {
		if choiceStr, ok := choiceVal.(string); ok {
			// Choice was a string to fit the schema, but it must now be converted back as an integer index.
			if choice, err := strconv.Atoi(choiceStr); err == nil {
				return choice, nil
			}
		}
		return 0, fmt.Errorf("client returned invalid choice (not a string representing an integer): %v", choiceVal)
	}
	return 0, fmt.Errorf("no valid choice made for elicitation despite acceptance. Full response was %+v", result.Content)
}
