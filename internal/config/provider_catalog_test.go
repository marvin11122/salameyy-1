package config

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"charm.land/catwalk/pkg/catwalk"
	"github.com/salamey/salamey/internal/csync"
	"github.com/stretchr/testify/require"
)

func TestNVIDIAProviderCatalog(t *testing.T) {
	t.Parallel()

	provider, err := nvidiaProvider(context.Background(), &Config{})
	require.Error(t, err)
	require.Equal(t, catwalk.InferenceProvider("nvidia"), provider.ID)
	require.Equal(t, "https://integrate.api.nvidia.com/v1", provider.APIEndpoint)
	require.Equal(t, "$NVIDIA_API_KEY", provider.APIKey)
	require.NotEmpty(t, provider.Models)

	modelIDs := make([]string, 0, len(provider.Models))
	for _, model := range provider.Models {
		modelIDs = append(modelIDs, model.ID)
	}
	require.Contains(t, modelIDs, provider.DefaultLargeModelID)
	require.Contains(t, modelIDs, provider.DefaultSmallModelID)
	require.Contains(t, modelIDs, "qwen/qwen3-coder-480b-a35b-instruct")
	require.Contains(t, modelIDs, "openai/gpt-oss-20b")
}

func TestProviderUsesKeylessLocalAuth(t *testing.T) {
	t.Parallel()

	require.True(t, ProviderUsesKeylessLocalAuth("llamacpp", ""))
	require.True(t, ProviderUsesKeylessLocalAuth("custom", "http://127.0.0.1:8080/v1"))
	require.True(t, ProviderUsesKeylessLocalAuth("custom", "https://localhost:8443/v1"))
	require.False(t, ProviderUsesKeylessLocalAuth("nvidia", "https://integrate.api.nvidia.com/v1"))
}

func TestFallbackLocalLlamaProviderUsesConfiguredModelPath(t *testing.T) {
	t.Parallel()

	cfg := &Config{
		Options: &Options{
			LlamaCPP: &LlamaCPPOptions{
				BaseURL:     "http://127.0.0.1:8080/v1/",
				Model:       "/mnt/ssd/gguf/qwen2.5-coder-7b-instruct-q4_k_m.gguf",
				ContextSize: 16384,
			},
		},
		Models: map[SelectedModelType]SelectedModel{
			SelectedModelTypeLarge: {
				Provider: "llamacpp",
				Model:    "qwen2.5-coder-7b-instruct-q4_k_m.gguf",
			},
			SelectedModelTypeSmall: {
				Provider: "llamacpp",
				Model:    "qwen2.5-coder-7b-instruct-q4_k_m.gguf",
			},
		},
		RecentModels: map[SelectedModelType][]SelectedModel{
			SelectedModelTypeLarge: {{
				Provider: "llamacpp",
				Model:    "/mnt/ssd/gguf/qwen2.5-coder-7b-instruct-q4_k_m.gguf",
			}},
		},
		Providers: csync.NewMap[string, ProviderConfig](),
	}

	provider, ok := fallbackLocalLlamaProvider(cfg, "")
	require.True(t, ok)
	require.Equal(t, catwalk.InferenceProvider("llamacpp"), provider.ID)
	require.Equal(t, "http://127.0.0.1:8080/v1/", provider.APIEndpoint)
	require.Equal(t, "qwen2.5-coder-7b-instruct-q4_k_m.gguf", provider.DefaultLargeModelID)
	require.Equal(t, "qwen2.5-coder-7b-instruct-q4_k_m.gguf", provider.DefaultSmallModelID)
	require.Len(t, provider.Models, 1)
	require.Equal(t, int64(16384), provider.Models[0].ContextWindow)
}

func TestFallbackLocalLlamaProviderScoresLargeAndSmallDefaults(t *testing.T) {
	t.Parallel()

	cfg := &Config{
		Options: &Options{
			LlamaCPP: &LlamaCPPOptions{
				BaseURL:     "http://127.0.0.1:8080/v1/",
				ContextSize: 32768,
			},
		},
		RecentModels: map[SelectedModelType][]SelectedModel{
			SelectedModelTypeLarge: {
				{Provider: "llamacpp", Model: "/mnt/ssd/gguf/gpt-oss-20b-IQ4_NL.gguf"},
				{Provider: "llamacpp", Model: "/mnt/ssd/gguf/qwen2.5-coder-7b-instruct-q4_k_m.gguf"},
				{Provider: "llamacpp", Model: "/mnt/ssd/gguf/qwen2.5-coder-3b-instruct-q4_k_m.gguf"},
			},
		},
		Providers: csync.NewMap[string, ProviderConfig](),
	}

	provider, ok := fallbackLocalLlamaProvider(cfg, "")
	require.True(t, ok)
	require.Equal(t, "qwen2.5-coder-7b-instruct-q4_k_m.gguf", provider.DefaultLargeModelID)
	require.Equal(t, "qwen2.5-coder-3b-instruct-q4_k_m.gguf", provider.DefaultSmallModelID)
}

func TestNVIDIAProviderLiveCatalog(t *testing.T) {
	originalTransport := http.DefaultTransport
	http.DefaultTransport = roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "Bearer test-key", r.Header.Get("Authorization"))
		require.Equal(t, "/v1/models", r.URL.Path)
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     make(http.Header),
			Body: io.NopCloser(strings.NewReader(`{
				"data": [
					{"id": "nvidia/nemotron-mini-4b-instruct", "name": "Nemotron Mini", "context_length": 32768, "max_tokens": 4096},
					{"id": "qwen/qwen3-next-80b-a3b-thinking", "name": "Qwen3 Next", "metadata": {"context_length": 262144, "max_tokens": 16384}}
				]
			}`)),
			Request: r,
		}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = originalTransport })

	cfg := &Config{
		Providers: csync.NewMapFrom(map[string]ProviderConfig{
			nvidiaProviderID: {
				ID:     nvidiaProviderID,
				APIKey: "test-key",
			},
		}),
	}
	provider, err := nvidiaProvider(context.Background(), cfg)
	require.NoError(t, err)
	require.Len(t, provider.Models, 2)
	require.Equal(t, "qwen/qwen3-next-80b-a3b-thinking", provider.DefaultLargeModelID)
	require.Equal(t, "nvidia/nemotron-mini-4b-instruct", provider.DefaultSmallModelID)
}
