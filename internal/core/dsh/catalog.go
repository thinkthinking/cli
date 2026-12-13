package dsh

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

const baseURL = "https://zenmux.ai/api/anthropic"

type model struct {
	ID               string   `json:"id" yaml:"id"`
	Name             string   `json:"display_name" yaml:"name"`
	ContextWindow    int      `json:"context_length" yaml:"contextWindow,omitempty"`
	MaxTokens        int      `json:"max_tokens" yaml:"maxTokens,omitempty"`
	Input            []string `json:"input_modalities" yaml:"input"`
	ReasoningEfforts efforts  `json:"-" yaml:"reasoningEfforts"`
}

type efforts struct {
	Off    *string `yaml:"off"`
	Low    string  `yaml:"low"`
	Medium string  `yaml:"medium"`
	High   string  `yaml:"high"`
}

func parseModels(raw []byte) ([]model, error) {
	var response struct {
		Data    []model `json:"data"`
		HasMore bool    `json:"has_more"`
	}
	if json.Unmarshal(raw, &response) != nil || response.HasMore || len(response.Data) == 0 {
		return nil, errors.New("the ZenMux catalog is empty, malformed or incomplete")
	}
	seen := make(map[string]bool)
	// Keep the catalog in API order. DSH only accepts text and image input.
	for i := range response.Data {
		m := &response.Data[i]
		m.ID = strings.TrimSpace(m.ID)
		if m.ID == "" || seen[m.ID] || m.ContextWindow < 0 || m.MaxTokens < 0 {
			return nil, errors.New("ZenMux returned an empty or duplicate model ID or invalid token limits")
		}
		seen[m.ID] = true
		if strings.TrimSpace(m.Name) == "" {
			m.Name = m.ID
		}
		modalities := m.Input
		m.Input = nil
		for _, kind := range []string{"text", "image"} {
			if slices.Contains(modalities, kind) {
				m.Input = append(m.Input, kind)
			}
		}
		if len(m.Input) == 0 {
			return nil, errors.New("a ZenMux model has no input modality supported by DeepSeek Harness")
		}
		m.ReasoningEfforts = efforts{Low: "low", Medium: "medium", High: "high"}
	}
	return response.Data, nil
}
