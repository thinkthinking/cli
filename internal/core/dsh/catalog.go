package dsh

import (
	"errors"
	"slices"

	"github.com/thinkthinking/cli/internal/core/zenmux"
)

const baseURL = zenmux.AnthropicBaseURL

type model struct {
	zenmux.AnthropicModel `yaml:",inline"`
	ReasoningEfforts      efforts `json:"-" yaml:"reasoningEfforts"`
}

type efforts struct {
	Off    *string `yaml:"off"`
	Low    string  `yaml:"low"`
	Medium string  `yaml:"medium"`
	High   string  `yaml:"high"`
}

func parseModels(raw []byte) ([]model, error) {
	catalog, err := zenmux.ParseAnthropic(raw)
	if err != nil {
		return nil, err
	}
	models := make([]model, len(catalog))
	for i, entry := range catalog {
		m := &models[i]
		m.AnthropicModel = entry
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
	return models, nil
}
