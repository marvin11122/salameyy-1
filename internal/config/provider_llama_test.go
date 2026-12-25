package config

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLocalLlamaProviderFromURL(t *testing.T) {
	t.Parallel()

	originalTransport := http.DefaultTransport
	http.DefaultTransport = roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "/v1/models", r.URL.Path)
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"data":[{"id":"qwen-local","meta":{"n_ctx_train":16384}}]}`)),
			Request:    r,
		}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = originalTransport })

	provider, err := localLlamaProviderFromURL(context.Background(), "http://127.0.0.1:8080")
	require.NoError(t, err)
	require.Equal(t, "llama.cpp", provider.Name)
	require.Equal(t, "llamacpp", string(provider.ID))
	require.Equal(t, "http://127.0.0.1:8080/v1/", provider.APIEndpoint)
	require.Len(t, provider.Models, 1)
	require.Equal(t, "qwen-local", provider.DefaultLargeModelID)
	require.EqualValues(t, 16384, provider.Models[0].ContextWindow)
	require.EqualValues(t, 8192, provider.Models[0].DefaultMaxTokens)
}

func TestNormalizeLlamaBaseURL(t *testing.T) {
	t.Parallel()

	require.Equal(t, "http://127.0.0.1:8080/v1/", normalizeLlamaBaseURL("http://127.0.0.1:8080"))
	require.Equal(t, "http://127.0.0.1:8080/v1/", normalizeLlamaBaseURL("http://127.0.0.1:8080/v1/"))
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (fn roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return fn(r)
}
