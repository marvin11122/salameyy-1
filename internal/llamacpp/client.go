package llamacpp

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"charm.land/catwalk/pkg/catwalk"
)

const DefaultBaseURL = "http://127.0.0.1:8080/v1/"

type ModelInfo struct {
	ID            string
	Name          string
	ContextWindow int64
}

// BenchmarkOptions configures a single llama.cpp completion benchmark.
type BenchmarkOptions struct {
	BaseURL   string
	Model     string
	Prompt    string
	MaxTokens int
}

// BenchmarkResult contains timing and token information returned by llama.cpp.
type BenchmarkResult struct {
	Model            string
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
	Duration         time.Duration
	TokensPerSecond  float64
	HTTPStatus       int
}

var billionSizePattern = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)b`)

func NormalizeBaseURL(baseURL, host string, port int) string {
	trimmed := strings.TrimSpace(baseURL)
	if trimmed == "" {
		host = cmp.Or(strings.TrimSpace(host), "127.0.0.1")
		if port == 0 {
			port = 8080
		}
		trimmed = "http://" + host + ":" + strconv.Itoa(port)
	}
	trimmed = strings.TrimRight(trimmed, "/")
	if !strings.HasSuffix(trimmed, "/v1") {
		trimmed += "/v1"
	}
	return trimmed + "/"
}

func QueryModels(ctx context.Context, baseURL string) ([]ModelInfo, error) {
	baseURL = NormalizeBaseURL(baseURL, "", 0)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/models", nil)
	if err != nil {
		return nil, fmt.Errorf("build llama.cpp request: %w", err)
	}

	client := &http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("query llama.cpp models: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("llama.cpp model endpoint returned %s", resp.Status)
	}

	var payload struct {
		Data []struct {
			ID   string `json:"id"`
			Meta struct {
				Context int64 `json:"n_ctx_train"`
			} `json:"meta"`
		} `json:"data"`
		Models []struct {
			Model string `json:"model"`
			Name  string `json:"name"`
			Meta  struct {
				Context int64 `json:"n_ctx_train"`
			} `json:"meta"`
		} `json:"models"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("decode llama.cpp models: %w", err)
	}

	models := make([]ModelInfo, 0, max(len(payload.Data), len(payload.Models)))
	seen := make(map[string]struct{})
	for _, model := range payload.Data {
		id := strings.TrimSpace(model.ID)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		contextWindow := model.Meta.Context
		if contextWindow == 0 {
			contextWindow = 32768
		}
		models = append(models, ModelInfo{
			ID:            id,
			Name:          id,
			ContextWindow: contextWindow,
		})
	}
	for _, model := range payload.Models {
		id := strings.TrimSpace(cmp.Or(model.Model, model.Name))
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		contextWindow := model.Meta.Context
		if contextWindow == 0 {
			contextWindow = 32768
		}
		models = append(models, ModelInfo{
			ID:            id,
			Name:          cmp.Or(model.Name, id),
			ContextWindow: contextWindow,
		})
	}

	if len(models) == 0 {
		return nil, fmt.Errorf("llama.cpp returned no models")
	}
	return models, nil
}

// Benchmark sends a non-streaming chat completion request to llama.cpp.
func Benchmark(ctx context.Context, opts BenchmarkOptions) (BenchmarkResult, error) {
	baseURL := NormalizeBaseURL(opts.BaseURL, "", 0)
	if strings.TrimSpace(opts.Model) == "" {
		return BenchmarkResult{}, fmt.Errorf("benchmark model is required")
	}
	if strings.TrimSpace(opts.Prompt) == "" {
		opts.Prompt = "Write one concise sentence describing a useful software test."
	}
	if opts.MaxTokens <= 0 {
		opts.MaxTokens = 64
	}

	payload := struct {
		Model    string `json:"model"`
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
		MaxTokens   int     `json:"max_tokens"`
		Temperature float64 `json:"temperature"`
		Stream      bool    `json:"stream"`
	}{
		Model: opts.Model,
		Messages: []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		}{{Role: "user", Content: opts.Prompt}},
		MaxTokens:   opts.MaxTokens,
		Temperature: 0,
		Stream:      false,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return BenchmarkResult{}, fmt.Errorf("encode benchmark request: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		strings.TrimRight(baseURL, "/")+"/chat/completions",
		bytes.NewReader(body),
	)
	if err != nil {
		return BenchmarkResult{}, fmt.Errorf("build benchmark request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	start := time.Now()
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return BenchmarkResult{}, fmt.Errorf("run llama.cpp benchmark: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, resp.Body)
		return BenchmarkResult{}, fmt.Errorf("llama.cpp benchmark returned %s", resp.Status)
	}

	var response struct {
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
			TotalTokens      int `json:"total_tokens"`
		} `json:"usage"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return BenchmarkResult{}, fmt.Errorf("decode llama.cpp benchmark response: %w", err)
	}

	promptTokens := response.Usage.PromptTokens
	completionTokens := response.Usage.CompletionTokens
	if promptTokens == 0 {
		promptTokens = len(strings.Fields(opts.Prompt))
	}
	if completionTokens == 0 && len(response.Choices) > 0 {
		completionTokens = len(strings.Fields(response.Choices[0].Message.Content))
	}
	totalTokens := response.Usage.TotalTokens
	if totalTokens == 0 {
		totalTokens = promptTokens + completionTokens
	}
	duration := time.Since(start)
	result := BenchmarkResult{
		Model:            cmp.Or(response.Model, opts.Model),
		PromptTokens:     promptTokens,
		CompletionTokens: completionTokens,
		TotalTokens:      totalTokens,
		Duration:         duration,
		HTTPStatus:       resp.StatusCode,
	}
	if duration > 0 {
		result.TokensPerSecond = float64(completionTokens) / duration.Seconds()
	}
	return result, nil
}

func WaitUntilReady(ctx context.Context, baseURL string, interval time.Duration) ([]ModelInfo, error) {
	if interval <= 0 {
		interval = 250 * time.Millisecond
	}

	var lastErr error
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		models, err := QueryModels(ctx, baseURL)
		if err == nil {
			return models, nil
		}
		lastErr = err

		select {
		case <-ctx.Done():
			if lastErr == nil {
				lastErr = ctx.Err()
			}
			return nil, lastErr
		case <-ticker.C:
		}
	}
}

func ProviderFromURL(ctx context.Context, baseURL string) (catwalk.Provider, error) {
	baseURL = NormalizeBaseURL(baseURL, "", 0)
	models, err := QueryModels(ctx, baseURL)
	if err != nil {
		return catwalk.Provider{}, err
	}

	providerModels := make([]catwalk.Model, 0, len(models))
	for _, model := range models {
		contextWindow := model.ContextWindow
		if contextWindow == 0 {
			contextWindow = 32768
		}
		providerModels = append(providerModels, catwalk.Model{
			ID:               model.ID,
			Name:             cmp.Or(model.Name, model.ID),
			ContextWindow:    contextWindow,
			DefaultMaxTokens: min(int64(8192), contextWindow),
		})
	}

	large, small := SelectDefaultModels(models)

	return catwalk.Provider{
		Name:                "llama.cpp",
		ID:                  catwalk.InferenceProvider("llamacpp"),
		APIEndpoint:         baseURL,
		Type:                catwalk.TypeOpenAICompat,
		DefaultLargeModelID: large.ID,
		DefaultSmallModelID: small.ID,
		Models:              providerModels,
	}, nil
}

func SelectDefaultModels(models []ModelInfo) (ModelInfo, ModelInfo) {
	if len(models) == 0 {
		return ModelInfo{}, ModelInfo{}
	}
	if len(models) == 1 {
		return models[0], models[0]
	}

	bestLarge := models[0]
	bestSmall := models[0]
	bestLargeScore := scoreLocalModel(models[0], false)
	bestSmallScore := scoreLocalModel(models[0], true)

	for _, model := range models[1:] {
		if score := scoreLocalModel(model, false); score > bestLargeScore {
			bestLarge = model
			bestLargeScore = score
		}
		if score := scoreLocalModel(model, true); score > bestSmallScore {
			bestSmall = model
			bestSmallScore = score
		}
	}

	return bestLarge, bestSmall
}

func scoreLocalModel(model ModelInfo, preferSmall bool) int {
	text := strings.ToLower(strings.TrimSpace(model.ID + " " + model.Name))
	contextWindow := model.ContextWindow
	if contextWindow <= 0 {
		contextWindow = 32768
	}

	coding := 0
	coding += 90 * countKeywords(text, "coder", "codestral", "starcoder", "codellama", "devstral")
	coding += 70 * countKeywords(text, "code", "program", "developer")
	coding += 55 * countKeywords(text, "qwen", "deepseek", "gpt-oss", "oss")
	coding += 30 * countKeywords(text, "instruct", "assistant", "chat")
	coding += 16 * countKeywords(text, "q4", "iq4", "f16", "bf16")
	coding -= 180 * countKeywords(text, "embed", "embedding", "rerank")
	coding -= 120 * countKeywords(text, "vision", "vl", "image", "audio", "speech", "whisper")
	coding -= 90 * countKeywords(text, "guard", "safety", "moderation")

	size := parseBillionSize(text)
	sizeScore := 0.0
	if size > 0 {
		if preferSmall {
			target := 4.0
			if strings.Contains(text, "mini") {
				target = 3.0
			}
			sizeScore = 180.0 - math.Abs(size-target)*42.0
			if size > 12 {
				sizeScore -= (size - 12) * 28.0
			}
		} else {
			sizeScore = math.Min(size, 34.0) * 18.0
			if size > 48 {
				sizeScore -= (size - 48) * 8.0
			}
		}
	}

	contextScore := math.Min(float64(contextWindow), 131072.0) / 2048.0
	if preferSmall {
		contextScore = math.Min(float64(contextWindow), 65536.0) / 4096.0
	}

	score := float64(coding)*12.0 + sizeScore + contextScore
	if preferSmall && strings.Contains(text, "mini") {
		score += 25
	}
	if !preferSmall && strings.Contains(text, "thinking") {
		score += 18
	}

	return int(math.Round(score))
}

func countKeywords(text string, keywords ...string) int {
	total := 0
	for _, keyword := range keywords {
		if strings.Contains(text, keyword) {
			total++
		}
	}
	return total
}

func parseBillionSize(text string) float64 {
	match := billionSizePattern.FindStringSubmatch(text)
	if len(match) != 2 {
		return 0
	}
	value, err := strconv.ParseFloat(match[1], 64)
	if err != nil {
		return 0
	}
	return value
}
