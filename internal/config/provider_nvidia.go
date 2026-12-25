package config

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"charm.land/catwalk/pkg/catwalk"
	"github.com/salamey/salamey/internal/csync"
	"github.com/salamey/salamey/internal/env"
)

const (
	nvidiaProviderID      = "nvidia"
	nvidiaProviderName    = "NVIDIA"
	nvidiaProviderBaseURL = "https://integrate.api.nvidia.com/v1"
	nvidiaAPIKeyEnv       = "NVIDIA_API_KEY"
)

type nvidiaModelsResponse struct {
	Data []struct {
		ID             string `json:"id"`
		Name           string `json:"name"`
		ContextLength  int64  `json:"context_length"`
		MaxTokens      int64  `json:"max_tokens"`
		MaxInputTokens int64  `json:"max_input_tokens"`
		Metadata       struct {
			ContextLength  int64 `json:"context_length"`
			MaxTokens      int64 `json:"max_tokens"`
			MaxInputTokens int64 `json:"max_input_tokens"`
		} `json:"metadata"`
	} `json:"data"`
}

func nvidiaProvider(ctx context.Context, cfg *Config) (catwalk.Provider, error) {
	fallback := staticNVIDIAProvider()
	fallback.APIEndpoint = nvidiaBaseURL(cfg)
	fallback.APIKey = nvidiaAPIKeyTemplate(cfg)

	apiKey := nvidiaResolvedAPIKey(cfg)
	if apiKey == "" {
		return fallback, fmt.Errorf("nvidia api key not configured")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(fallback.APIEndpoint, "/")+"/models", nil)
	if err != nil {
		return fallback, fmt.Errorf("build nvidia models request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fallback, fmt.Errorf("query nvidia models: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fallback, fmt.Errorf("nvidia model endpoint returned %s", resp.Status)
	}

	var payload nvidiaModelsResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return fallback, fmt.Errorf("decode nvidia models: %w", err)
	}

	models := make([]catwalk.Model, 0, len(payload.Data))
	seen := make(map[string]struct{}, len(payload.Data))
	for _, item := range payload.Data {
		id := strings.TrimSpace(item.ID)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}

		contextWindow := max(item.ContextLength, item.Metadata.ContextLength, item.MaxInputTokens, item.Metadata.MaxInputTokens)
		if contextWindow == 0 {
			contextWindow = 32768
		}
		maxTokens := max(item.MaxTokens, item.Metadata.MaxTokens)
		if maxTokens == 0 {
			maxTokens = min(int64(8192), contextWindow)
		}

		model := catwalk.Model{
			ID:               id,
			Name:             firstNonEmpty(item.Name, id),
			ContextWindow:    contextWindow,
			DefaultMaxTokens: maxTokens,
			CanReason:        looksReasoningCapable(id),
		}
		if model.CanReason {
			model.ReasoningLevels = []string{"low", "medium", "high"}
			model.DefaultReasoningEffort = "medium"
		}
		models = append(models, model)
	}

	if len(models) == 0 {
		return fallback, fmt.Errorf("nvidia returned no models")
	}

	slices.SortFunc(models, func(a, b catwalk.Model) int {
		return strings.Compare(a.ID, b.ID)
	})

	largeID, smallID := pickNVIDIADefaults(models, fallback)
	return catwalk.Provider{
		Name:                nvidiaProviderName,
		ID:                  catwalk.InferenceProvider(nvidiaProviderID),
		APIKey:              fallback.APIKey,
		APIEndpoint:         fallback.APIEndpoint,
		Type:                catwalk.TypeOpenAICompat,
		DefaultLargeModelID: largeID,
		DefaultSmallModelID: smallID,
		Models:              models,
	}, nil
}

func SyncNVIDIAProvider(ctx context.Context, cfg *Config) error {
	if cfg == nil {
		return fmt.Errorf("config not loaded")
	}
	if cfg.Providers == nil {
		cfg.Providers = csync.NewMap[string, ProviderConfig]()
	}

	provider, err := nvidiaProvider(ctx, cfg)
	if err != nil {
		return err
	}

	pc := ProviderConfig{
		ID:           string(provider.ID),
		Name:         provider.Name,
		BaseURL:      provider.APIEndpoint,
		Type:         provider.Type,
		Models:       provider.Models,
		ExtraHeaders: map[string]string{},
		ExtraParams:  map[string]string{},
	}
	if existing, ok := cfg.Providers.Get(nvidiaProviderID); ok {
		pc.APIKey = existing.APIKey
		pc.APIKeyTemplate = existing.APIKeyTemplate
		pc.OAuthToken = existing.OAuthToken
		pc.Disable = existing.Disable
		pc.SystemPromptPrefix = existing.SystemPromptPrefix
		pc.ExtraHeaders = maps.Clone(existing.ExtraHeaders)
		pc.ExtraBody = maps.Clone(existing.ExtraBody)
		pc.ProviderOptions = maps.Clone(existing.ProviderOptions)
		pc.ExtraParams = maps.Clone(existing.ExtraParams)
	}
	cfg.Providers.Set(nvidiaProviderID, pc)
	slog.Info("Refreshed NVIDIA provider catalog", "models", len(provider.Models), "baseURL", provider.APIEndpoint)
	return nil
}

func staticNVIDIAProvider() catwalk.Provider {
	models := []catwalk.Model{
		nvidiaModel("qwen/qwen3-coder-480b-a35b-instruct", "Qwen3 Coder 480B", 262144, 16384, true),
		nvidiaModel("qwen/qwen3-next-80b-a3b-thinking", "Qwen3 Next 80B Thinking", 262144, 16384, true),
		nvidiaModel("qwen/qwen3-235b-a22b-thinking-2507", "Qwen3 235B Thinking", 262144, 16384, true),
		nvidiaModel("qwen/qwen3-235b-a22b-instruct-2507", "Qwen3 235B Instruct", 262144, 16384, false),
		nvidiaModel("qwen/qwen3-30b-a3b-instruct-2507", "Qwen3 30B Instruct", 131072, 8192, false),
		nvidiaModel("deepseek-ai/deepseek-r1-0528", "DeepSeek R1 0528", 163840, 16384, true),
		nvidiaModel("deepseek-ai/deepseek-v3.1", "DeepSeek V3.1", 131072, 16384, false),
		nvidiaModel("moonshotai/kimi-k2-instruct", "Kimi K2 Instruct", 131072, 16384, false),
		nvidiaModel("moonshotai/kimi-k2-instruct-0905", "Kimi K2 Instruct 0905", 131072, 16384, false),
		nvidiaModel("meta/llama-3.3-70b-instruct", "Llama 3.3 70B Instruct", 131072, 8192, false),
		nvidiaModel("meta/llama-4-maverick-17b-128e-instruct", "Llama 4 Maverick", 262144, 16384, false),
		nvidiaModel("meta/llama-4-scout-17b-16e-instruct", "Llama 4 Scout", 262144, 16384, false),
		nvidiaModel("openai/gpt-oss-120b", "GPT-OSS 120B", 131072, 8192, false),
		nvidiaModel("openai/gpt-oss-20b", "GPT-OSS 20B", 131072, 8192, false),
		nvidiaModel("microsoft/phi-4", "Phi-4", 131072, 8192, false),
		nvidiaModel("nvidia/llama-3.1-nemotron-ultra-253b-v1", "Nemotron Ultra 253B", 131072, 8192, true),
		nvidiaModel("nvidia/llama-3.3-nemotron-super-49b-v1.5", "Nemotron Super 49B", 131072, 8192, true),
		nvidiaModel("nvidia/llama-3.1-nemotron-nano-v1.1", "Nemotron Nano", 131072, 8192, false),
		nvidiaModel("nvidia/nemotron-mini-4b-instruct", "Nemotron Mini 4B", 32768, 4096, false),
		nvidiaModel("nvidia/llama-3.1-nemoguard-8b-topic-control", "NeMoGuard Topic Control", 32768, 4096, false),
		nvidiaModel("nvidia/llama-3.1-nemoguard-8b-content-safety", "NeMoGuard Content Safety", 32768, 4096, false),
		nvidiaModel("nvidia/llama-3.1-nemoguard-8b-jailbreak", "NeMoGuard Jailbreak", 32768, 4096, false),
	}

	return catwalk.Provider{
		Name:                nvidiaProviderName,
		ID:                  catwalk.InferenceProvider(nvidiaProviderID),
		APIKey:              defaultNVIDIAAPIKeyTemplate(),
		APIEndpoint:         nvidiaProviderBaseURL,
		Type:                catwalk.TypeOpenAICompat,
		DefaultLargeModelID: "qwen/qwen3-coder-480b-a35b-instruct",
		DefaultSmallModelID: "openai/gpt-oss-20b",
		Models:              models,
	}
}

func nvidiaResolvedAPIKey(cfg *Config) string {
	resolver := NewShellVariableResolver(env.New())
	if cfg != nil && cfg.Providers != nil {
		if provider, ok := cfg.Providers.Get(nvidiaProviderID); ok && strings.TrimSpace(provider.APIKey) != "" {
			resolved, err := resolver.ResolveValue(provider.APIKey)
			if err == nil && strings.TrimSpace(resolved) != "" {
				return strings.TrimSpace(resolved)
			}
		}
	}
	if value, ok := lookupCompatEnv(nvidiaAPIKeyEnv); ok && strings.TrimSpace(value) != "" {
		return strings.TrimSpace(value)
	}
	if value := strings.TrimSpace(os.Getenv(nvidiaAPIKeyEnv)); value != "" {
		return value
	}
	if value := strings.TrimSpace(os.Getenv("NVIDIA_NIM_API_KEY")); value != "" {
		return value
	}
	return ""
}

func nvidiaAPIKeyTemplate(cfg *Config) string {
	if cfg != nil && cfg.Providers != nil {
		if provider, ok := cfg.Providers.Get(nvidiaProviderID); ok && strings.TrimSpace(provider.APIKey) != "" {
			return strings.TrimSpace(provider.APIKey)
		}
	}
	if _, ok := lookupCompatEnv(nvidiaAPIKeyEnv); ok {
		return "$" + nvidiaAPIKeyEnv
	}
	if _, ok := os.LookupEnv(nvidiaAPIKeyEnv); ok {
		return "$" + nvidiaAPIKeyEnv
	}
	if _, ok := os.LookupEnv("NVIDIA_NIM_API_KEY"); ok {
		return "$NVIDIA_NIM_API_KEY"
	}
	return defaultNVIDIAAPIKeyTemplate()
}

func nvidiaBaseURL(cfg *Config) string {
	baseURL := ""
	if cfg != nil && cfg.Providers != nil {
		if provider, ok := cfg.Providers.Get(nvidiaProviderID); ok {
			baseURL = strings.TrimSpace(provider.BaseURL)
		}
	}
	if baseURL == "" {
		if envURL, ok := lookupCompatEnv("NVIDIA_BASE_URL"); ok {
			baseURL = envURL
		}
	}
	if baseURL == "" {
		baseURL = os.Getenv("NVIDIA_BASE_URL")
	}
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = nvidiaProviderBaseURL
	}
	if !strings.HasSuffix(baseURL, "/v1") {
		baseURL += "/v1"
	}
	return baseURL
}

func defaultNVIDIAAPIKeyTemplate() string {
	return "$" + nvidiaAPIKeyEnv
}

func pickNVIDIADefaults(models []catwalk.Model, fallback catwalk.Provider) (string, string) {
	largeID := pickNVIDIAModel(models,
		fallback.DefaultLargeModelID,
		"qwen/qwen3-next-80b-a3b-thinking",
		"deepseek-ai/deepseek-r1-0528",
		"meta/llama-3.3-70b-instruct",
	)
	smallID := pickNVIDIAModel(models,
		fallback.DefaultSmallModelID,
		"nvidia/nemotron-mini-4b-instruct",
		"meta/llama-3.1-8b-instruct",
		"google/gemma-2-9b-it",
	)
	if smallID == "" {
		smallID = largeID
	}
	if largeID == "" && len(models) > 0 {
		largeID = models[0].ID
	}
	return largeID, smallID
}

func pickNVIDIAModel(models []catwalk.Model, preferred ...string) string {
	for _, want := range preferred {
		for _, model := range models {
			if model.ID == want {
				return model.ID
			}
		}
	}
	if len(models) == 0 {
		return ""
	}
	return models[0].ID
}

func looksReasoningCapable(id string) bool {
	lower := strings.ToLower(id)
	return strings.Contains(lower, "reason") ||
		strings.Contains(lower, "thinking") ||
		strings.Contains(lower, "r1") ||
		strings.Contains(lower, "nemotron")
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
}

func nvidiaModel(id, name string, contextWindow, maxTokens int64, canReason bool) catwalk.Model {
	model := catwalk.Model{
		ID:               id,
		Name:             name,
		ContextWindow:    contextWindow,
		DefaultMaxTokens: maxTokens,
		CanReason:        canReason,
	}
	if canReason {
		model.ReasoningLevels = []string{"low", "medium", "high"}
		model.DefaultReasoningEffort = "medium"
	}
	return model
}
