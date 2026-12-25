package config

import (
	"testing"

	"charm.land/catwalk/pkg/catwalk"
	"github.com/salamey/salamey/internal/csync"
	"github.com/stretchr/testify/require"
)

func TestOptimizeLocalModelSelectionLarge(t *testing.T) {
	t.Parallel()

	model := OptimizeLocalModelSelection(SelectedModelTypeLarge, SelectedModel{Provider: "llamacpp", Model: "qwen-local"}, 16384)
	require.Equal(t, LlamaLocalLargePreset, model.SamplingPreset)
	require.EqualValues(t, 8192, model.MaxTokens)
	require.Equal(t, true, model.ProviderOptions["cache_prompt"])
	require.Equal(t, ".salamey/llama-slot.bin", model.ProviderOptions["slot_save_path"])
}

func TestOptimizeLocalModelSelectionSmall(t *testing.T) {
	t.Parallel()

	model := OptimizeLocalModelSelection(SelectedModelTypeSmall, SelectedModel{Provider: "llamacpp", Model: "qwen-local"}, 8192)
	require.Equal(t, LlamaLocalSmallPreset, model.SamplingPreset)
	require.EqualValues(t, 4096, model.MaxTokens)
	_, hasSlot := model.ProviderOptions["slot_save_path"]
	require.False(t, hasSlot)
}

func TestMaybeOptimizeLocalModelSelectionUsesProviderContext(t *testing.T) {
	t.Parallel()

	cfg := &Config{
		Providers: csync.NewMapFrom(map[string]ProviderConfig{
			"llamacpp": {
				ID:     "llamacpp",
				Models: []catwalk.Model{{ID: "local", ContextWindow: 12288}},
			},
		}),
	}
	optimized := MaybeOptimizeLocalModelSelection(cfg, SelectedModelTypeLarge, SelectedModel{Provider: "llamacpp", Model: "local"})
	require.EqualValues(t, 8192, optimized.MaxTokens)
	require.Equal(t, LlamaLocalLargePreset, optimized.SamplingPreset)
}
