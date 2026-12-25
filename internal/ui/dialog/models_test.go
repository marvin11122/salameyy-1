package dialog

import (
	"testing"

	"charm.land/catwalk/pkg/catwalk"
	"github.com/salamey/salamey/internal/config"
	"github.com/salamey/salamey/internal/csync"
	"github.com/stretchr/testify/require"
)

func TestModelItemFilterIncludesIDAndProvider(t *testing.T) {
	t.Parallel()

	item := &ModelItem{
		prov: catwalk.Provider{
			ID:   catwalk.InferenceProvider("nvidia"),
			Name: "NVIDIA",
		},
		model: catwalk.Model{
			ID:   "openai/gpt-oss-20b",
			Name: "GPT-OSS 20B",
		},
	}

	filter := item.Filter()
	require.Contains(t, filter, "GPT-OSS 20B")
	require.Contains(t, filter, "openai/gpt-oss-20b")
	require.Contains(t, filter, "nvidia")
	require.Contains(t, filter, "NVIDIA")
}

func TestSortProvidersForSelectionPrioritizesLocalAndRecent(t *testing.T) {
	t.Parallel()

	providers := []catwalk.Provider{
		{ID: catwalk.InferenceProvider("hyper"), Name: "Hyper"},
		{ID: catwalk.InferenceProvider("nvidia"), Name: "NVIDIA"},
		{ID: catwalk.InferenceProvider("openai"), Name: "OpenAI"},
		{ID: catwalk.InferenceProvider("llamacpp"), Name: "llama.cpp"},
	}
	cfg := &config.Config{
		Providers: csync.NewMapFrom(map[string]config.ProviderConfig{
			"openai": {ID: "openai"},
		}),
	}

	sortProvidersForSelection(providers, config.SelectedModel{}, []config.SelectedModel{{Provider: "openai", Model: "gpt-4.1"}}, cfg)

	ordered := []string{
		string(providers[0].ID),
		string(providers[1].ID),
		string(providers[2].ID),
		string(providers[3].ID),
	}
	require.Equal(t, []string{"llamacpp", "openai", "nvidia", "hyper"}, ordered)
}

func TestModelSelectionScorePrefersSmallDefaultInSmallMode(t *testing.T) {
	t.Parallel()

	large := NewModelItem(nil, catwalk.Provider{ID: catwalk.InferenceProvider("nvidia")}, catwalk.Model{ID: "qwen/qwen3-coder-480b-a35b-instruct", Name: "Large"}, ModelTypeSmall, false)
	small := NewModelItem(nil, catwalk.Provider{ID: catwalk.InferenceProvider("nvidia")}, catwalk.Model{ID: "openai/gpt-oss-20b", Name: "Small"}, ModelTypeSmall, false)

	largeScore := modelSelectionScore(large, ModelTypeSmall, config.SelectedModel{}, map[string]int{}, "qwen/qwen3-coder-480b-a35b-instruct", "openai/gpt-oss-20b")
	smallScore := modelSelectionScore(small, ModelTypeSmall, config.SelectedModel{}, map[string]int{}, "qwen/qwen3-coder-480b-a35b-instruct", "openai/gpt-oss-20b")

	require.Greater(t, smallScore, largeScore)
}
