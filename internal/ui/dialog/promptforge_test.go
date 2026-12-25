package dialog

import (
	"testing"

	"github.com/salamey/salamey/internal/config"
	"github.com/salamey/salamey/internal/csync"
	"github.com/stretchr/testify/require"
)

func TestCurrentProviderPromptPrefixRequiresConfiguredProvider(t *testing.T) {
	cfg := &config.Config{
		Models: map[config.SelectedModelType]config.SelectedModel{
			config.SelectedModelTypeLarge: {Provider: "llamacpp"},
		},
		Providers: csync.NewMap[string, config.ProviderConfig](),
	}

	prefix, providerID, editable := currentProviderPromptPrefix(cfg)
	require.Empty(t, prefix)
	require.Equal(t, "llamacpp", providerID)
	require.False(t, editable)
}

func TestCurrentProviderPromptPrefixReturnsEditableProvider(t *testing.T) {
	cfg := &config.Config{
		Models: map[config.SelectedModelType]config.SelectedModel{
			config.SelectedModelTypeLarge: {Provider: "llamacpp"},
		},
		Providers: csync.NewMap[string, config.ProviderConfig](),
	}
	cfg.Providers.Set("llamacpp", config.ProviderConfig{
		ID:                 "llamacpp",
		SystemPromptPrefix: "stay local",
	})

	prefix, providerID, editable := currentProviderPromptPrefix(cfg)
	require.Equal(t, "stay local", prefix)
	require.Equal(t, "llamacpp", providerID)
	require.True(t, editable)
}

func TestPromptForgeEntryLineCompactsNarrowWidths(t *testing.T) {
	line := promptForgeEntryLine(promptForgeEntryView{
		promptForgeEntrySpec: promptForgeEntrySpec{Title: "Provider Prefix"},
		Value:                "default-system-prefix-that-is-way-too-long",
	}, 20)

	require.Contains(t, line, "Provider")
	require.Contains(t, line, "\n")
}
