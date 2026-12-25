package llamacpp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeBaseURL(t *testing.T) {
	t.Parallel()

	require.Equal(t, "http://127.0.0.1:8080/v1/", NormalizeBaseURL("", "", 0))
	require.Equal(t, "http://127.0.0.1:9090/v1/", NormalizeBaseURL("", "127.0.0.1", 9090))
	require.Equal(t, "http://localhost:8080/v1/", NormalizeBaseURL("http://localhost:8080", "", 0))
}

func TestQueryModels(t *testing.T) {
	originalTransport := http.DefaultTransport
	http.DefaultTransport = roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "/v1/models", r.URL.Path)
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"data":[{"id":"oss-10b","meta":{"n_ctx_train":65536}}]}`)),
			Request:    r,
		}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = originalTransport })

	models, err := QueryModels(context.Background(), "http://127.0.0.1:8080")
	require.NoError(t, err)
	require.Len(t, models, 1)
	require.Equal(t, "oss-10b", models[0].ID)
	require.EqualValues(t, 65536, models[0].ContextWindow)
}

func TestBenchmark(t *testing.T) {
	originalTransport := http.DefaultTransport
	http.DefaultTransport = roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/v1/chat/completions", r.URL.Path)

		var request struct {
			Model    string `json:"model"`
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&request))
		require.Equal(t, "test-model", request.Model)
		require.Equal(t, "user", request.Messages[0].Role)
		require.Equal(t, "Say hello.", request.Messages[0].Content)

		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     make(http.Header),
			Body: io.NopCloser(strings.NewReader(`{
				"model":"test-model",
				"choices":[{"message":{"content":"Hello there."}}],
				"usage":{"prompt_tokens":3,"completion_tokens":2,"total_tokens":5}
			}`)),
			Request: r,
		}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = originalTransport })

	result, err := Benchmark(context.Background(), BenchmarkOptions{
		BaseURL:   "http://127.0.0.1:8080",
		Model:     "test-model",
		Prompt:    "Say hello.",
		MaxTokens: 16,
	})
	require.NoError(t, err)
	require.Equal(t, "test-model", result.Model)
	require.Equal(t, 3, result.PromptTokens)
	require.Equal(t, 2, result.CompletionTokens)
	require.Equal(t, 5, result.TotalTokens)
	require.Equal(t, http.StatusOK, result.HTTPStatus)
	require.Positive(t, result.Duration)
	require.Positive(t, result.TokensPerSecond)
}

func TestSelectDefaultModelsPrefersCodingLargeAndCompactSmall(t *testing.T) {
	t.Parallel()

	large, small := SelectDefaultModels([]ModelInfo{
		{ID: "gpt-oss-20b-IQ4_NL.gguf", Name: "GPT OSS 20B", ContextWindow: 131072},
		{ID: "qwen2.5-coder-7b-instruct-q4_k_m.gguf", Name: "Qwen 2.5 Coder 7B", ContextWindow: 32768},
		{ID: "qwen2.5-coder-3b-instruct-q4_k_m.gguf", Name: "Qwen 2.5 Coder 3B", ContextWindow: 32768},
		{ID: "nomic-embed-text-v1.5-q8.gguf", Name: "Nomic Embed", ContextWindow: 8192},
	})

	require.Equal(t, "qwen2.5-coder-7b-instruct-q4_k_m.gguf", large.ID)
	require.Equal(t, "qwen2.5-coder-3b-instruct-q4_k_m.gguf", small.ID)
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (fn roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return fn(r)
}
