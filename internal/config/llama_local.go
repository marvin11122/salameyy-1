package config

import "strings"

const (
	LlamaLocalLargePreset     = "math-borg"
	LlamaLocalSmallPreset     = "quiet-surgeon"
	LlamaLocalDeveloperPreset = "borg-core"
)

func OptimizeLocalModelSelection(modelType SelectedModelType, model SelectedModel, contextWindow int64) SelectedModel {
	if strings.TrimSpace(model.Provider) != "llamacpp" {
		return model
	}

	if contextWindow <= 0 {
		contextWindow = 32768
	}
	if model.MaxTokens <= 0 {
		switch modelType {
		case SelectedModelTypeSmall:
			model.MaxTokens = min(int64(4096), contextWindow)
		default:
			model.MaxTokens = min(int64(8192), contextWindow)
		}
	}

	if strings.TrimSpace(model.SamplingPreset) == "" {
		presetID := LlamaLocalLargePreset
		if modelType == SelectedModelTypeSmall {
			presetID = LlamaLocalSmallPreset
		}
		if updated, _, err := ApplySamplingPreset(model, presetID); err == nil {
			model = updated
		}
	}

	if model.ProviderOptions == nil {
		model.ProviderOptions = map[string]any{}
	}
	if _, ok := model.ProviderOptions["cache_prompt"]; !ok {
		model.ProviderOptions["cache_prompt"] = true
	}
	if _, ok := model.ProviderOptions["slot_save_path"]; !ok && modelType == SelectedModelTypeLarge {
		model.ProviderOptions["slot_save_path"] = ".salamey/llama-slot.bin"
	}
	return model
}

func MaybeOptimizeLocalModelSelection(c *Config, modelType SelectedModelType, model SelectedModel) SelectedModel {
	if c == nil || strings.TrimSpace(model.Provider) != "llamacpp" {
		return model
	}
	contextWindow := int64(32768)
	if providerModel := c.GetModel(model.Provider, model.Model); providerModel != nil && providerModel.ContextWindow > 0 {
		contextWindow = providerModel.ContextWindow
	}
	return OptimizeLocalModelSelection(modelType, model, contextWindow)
}
