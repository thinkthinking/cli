package zenmux

import (
	"encoding/json"
	"errors"
	"strings"
	"unicode"
)

const AnthropicBaseURL = "https://zenmux.ai/api/anthropic"
const AnthropicModelsURL = AnthropicBaseURL + "/v1/models"

type AnthropicModel struct {
	ID            string   `json:"id" yaml:"id"`
	Name          string   `json:"display_name" yaml:"name"`
	ContextWindow int      `json:"context_length" yaml:"contextWindow,omitempty"`
	MaxTokens     int      `json:"max_tokens" yaml:"maxTokens,omitempty"`
	Input         []string `json:"input_modalities" yaml:"input"`
}

// Catalog is the read-only model listing shared by the provider commands.
type Catalog struct {
	ModelCount int              `json:"model_count"`
	Models     []AnthropicModel `json:"models"`
}

func ParseAnthropic(raw []byte) ([]AnthropicModel, error) {
	var response struct {
		Data    []AnthropicModel `json:"data"`
		HasMore bool             `json:"has_more"`
	}
	if json.Unmarshal(raw, &response) != nil || response.HasMore || len(response.Data) == 0 {
		return nil, errors.New("the ZenMux catalog is empty, malformed or incomplete")
	}
	seen := make(map[string]bool)
	// Keep the catalog in API order. Do not filter by provider or modality.
	for i := range response.Data {
		m := &response.Data[i]
		m.ID = strings.TrimSpace(m.ID)
		if m.ID == "" || strings.ContainsFunc(m.ID, unicode.IsControl) || seen[m.ID] || m.ContextWindow < 0 || m.MaxTokens < 0 {
			return nil, errors.New("ZenMux returned an empty or duplicate model ID or invalid token limits")
		}
		seen[m.ID] = true
		if strings.TrimSpace(m.Name) == "" || strings.ContainsFunc(m.Name, unicode.IsControl) {
			m.Name = m.ID
		}
	}
	return response.Data, nil
}
