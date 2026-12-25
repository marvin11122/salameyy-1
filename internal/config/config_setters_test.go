package config

import (
	"path/filepath"
	"testing"

	"charm.land/catwalk/pkg/catwalk"
	"github.com/salamey/salamey/internal/csync"
	"github.com/stretchr/testify/require"
)

func TestConfigSetCompactModeInitializesTUIOptions(t *testing.T) {
	cfg := &Config{
		workingDir:    t.TempDir(),
		dataConfigDir: filepath.Join(t.TempDir(), "config.json"),
	}
	require.NoError(t, cfg.SetCompactMode(true))
	require.NotNil(t, cfg.Options)
	require.NotNil(t, cfg.Options.TUI)
	require.True(t, cfg.Options.TUI.CompactMode)
}

func TestConfigSetLayoutModeInitializesTUIOptions(t *testing.T) {
	cfg := &Config{
		workingDir:    t.TempDir(),
		dataConfigDir: filepath.Join(t.TempDir(), "config.json"),
	}
	require.NoError(t, cfg.SetLayoutMode("atlas"))
	require.NotNil(t, cfg.Options)
	require.NotNil(t, cfg.Options.TUI)
	require.Equal(t, "atlas", cfg.Options.TUI.LayoutMode)
}

func TestConfigEnsureProviderPersistsProvider(t *testing.T) {
	cfg := &Config{
		workingDir:    t.TempDir(),
		dataConfigDir: filepath.Join(t.TempDir(), "config.json"),
		Providers:     csync.NewMap[string, ProviderConfig](),
	}

	err := cfg.EnsureProvider(catwalk.Provider{
		Name:        "llama.cpp",
		ID:          catwalk.InferenceProvider("llamacpp"),
		APIEndpoint: "http://127.0.0.1:8080/v1/",
		Type:        catwalk.TypeOpenAICompat,
		Models: []catwalk.Model{
			{ID: "qwen-local", Name: "qwen-local", DefaultMaxTokens: 8192},
		},
	})
	require.NoError(t, err)

	provider, ok := cfg.Providers.Get("llamacpp")
	require.True(t, ok)
	require.Equal(t, "http://127.0.0.1:8080/v1/", provider.BaseURL)
	require.Len(t, provider.Models, 1)
	require.True(t, cfg.HasConfigField("providers.llamacpp.base_url"))
}
