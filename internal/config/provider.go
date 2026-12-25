package config

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"charm.land/catwalk/pkg/catwalk"
	"charm.land/catwalk/pkg/embedded"
	"github.com/charmbracelet/x/etag"
	"github.com/salamey/salamey/internal/agent/hyper"
	"github.com/salamey/salamey/internal/csync"
	"github.com/salamey/salamey/internal/home"
	"github.com/salamey/salamey/internal/llamacpp"
)

type syncer[T any] interface {
	Get(context.Context) (T, error)
}

var (
	providerOnce sync.Once
	providerList []catwalk.Provider
	providerErr  error
)

// file to cache provider data
func cachePathFor(name string) string {
	xdgDataHome := os.Getenv("XDG_DATA_HOME")
	if xdgDataHome != "" {
		return filepath.Join(xdgDataHome, RuntimeAppName(), name+".json")
	}

	// return the path to the main data directory
	// for windows, it should be in `%LOCALAPPDATA%/crush/`
	// for linux and macOS, it should be in `$HOME/.local/share/crush/`
	if runtime.GOOS == "windows" {
		localAppData := os.Getenv("LOCALAPPDATA")
		if localAppData == "" {
			localAppData = filepath.Join(os.Getenv("USERPROFILE"), "AppData", "Local")
		}
		return filepath.Join(localAppData, RuntimeAppName(), name+".json")
	}

	return filepath.Join(home.Dir(), ".local", "share", RuntimeAppName(), name+".json")
}

// UpdateProviders updates the Catwalk providers list from a specified source.
func UpdateProviders(pathOrURL string) error {
	var providers []catwalk.Provider
	pathOrURL = cmp.Or(pathOrURL, os.Getenv("CATWALK_URL"), defaultCatwalkURL)

	switch {
	case pathOrURL == "embedded":
		providers = embedded.GetAll()
	case strings.HasPrefix(pathOrURL, "http://") || strings.HasPrefix(pathOrURL, "https://"):
		var err error
		providers, err = catwalk.NewWithURL(pathOrURL).GetProviders(context.Background(), "")
		if err != nil {
			return fmt.Errorf("failed to fetch providers from Catwalk: %w", err)
		}
	default:
		content, err := os.ReadFile(pathOrURL)
		if err != nil {
			return fmt.Errorf("failed to read file: %w", err)
		}
		if err := json.Unmarshal(content, &providers); err != nil {
			return fmt.Errorf("failed to unmarshal provider data: %w", err)
		}
		if len(providers) == 0 {
			return fmt.Errorf("no providers found in the provided source")
		}
	}

	if err := newCache[[]catwalk.Provider](cachePathFor("providers")).Store(providers); err != nil {
		return fmt.Errorf("failed to save providers to cache: %w", err)
	}

	slog.Info("Providers updated successfully", "count", len(providers), "from", pathOrURL, "to", cachePathFor)
	return nil
}

// UpdateHyper updates the Hyper provider information from a specified URL.
func UpdateHyper(pathOrURL string) error {
	if !hyper.Enabled() {
		return fmt.Errorf("hyper not enabled")
	}
	var provider catwalk.Provider
	pathOrURL = cmp.Or(pathOrURL, hyper.BaseURL())

	switch {
	case pathOrURL == "embedded":
		provider = hyper.Embedded()
	case strings.HasPrefix(pathOrURL, "http://") || strings.HasPrefix(pathOrURL, "https://"):
		client := realHyperClient{baseURL: pathOrURL}
		var err error
		provider, err = client.Get(context.Background(), "")
		if err != nil {
			return fmt.Errorf("failed to fetch provider from Hyper: %w", err)
		}
	default:
		content, err := os.ReadFile(pathOrURL)
		if err != nil {
			return fmt.Errorf("failed to read file: %w", err)
		}
		if err := json.Unmarshal(content, &provider); err != nil {
			return fmt.Errorf("failed to unmarshal provider data: %w", err)
		}
	}

	if err := newCache[catwalk.Provider](cachePathFor("hyper")).Store(provider); err != nil {
		return fmt.Errorf("failed to save Hyper provider to cache: %w", err)
	}

	slog.Info("Hyper provider updated successfully", "from", pathOrURL, "to", cachePathFor("hyper"))
	return nil
}

var (
	catwalkSyncer = &catwalkSync{}
	hyperSyncer   = &hyperSync{}
)

// Providers returns the list of providers, taking into account cached results
// and whether or not auto update is enabled.
//
// It will:
// 1. if auto update is disabled, it'll return the embedded providers at the
// time of release.
// 2. load the cached providers
// 3. try to get the fresh list of providers, and return either this new list,
// the cached list, or the embedded list if all others fail.
func Providers(cfg *Config) ([]catwalk.Provider, error) {
	providerOnce.Do(func() {
		var wg sync.WaitGroup
		var errs []error
		providers := csync.NewSlice[catwalk.Provider]()
		autoupdate := !cfg.Options.DisableProviderAutoUpdate
		customProvidersOnly := cfg.Options.DisableDefaultProviders

		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()

		wg.Go(func() {
			if customProvidersOnly {
				return
			}
			catwalkURL := cmp.Or(os.Getenv("CATWALK_URL"), defaultCatwalkURL)
			client := catwalk.NewWithURL(catwalkURL)
			path := cachePathFor("providers")
			catwalkSyncer.Init(client, path, autoupdate)

			items, err := catwalkSyncer.Get(ctx)
			if err != nil {
				catwalkURL := fmt.Sprintf("%s/v2/providers", cmp.Or(os.Getenv("CATWALK_URL"), defaultCatwalkURL))
				errs = append(errs, fmt.Errorf("SALAMEY was unable to fetch an updated list of providers from %s. Consider setting SALAMEY_DISABLE_PROVIDER_AUTO_UPDATE=1 to use the embedded providers bundled with this SALAMEY release. CRUSH_DISABLE_PROVIDER_AUTO_UPDATE remains accepted for compatibility. You can also update providers manually with salamey update-providers. For more info see salamey update-providers --help.\n\nCause: %w", catwalkURL, err)) //nolint:staticcheck
				return
			}
			providers.Append(items...)
		})

		wg.Go(func() {
			if customProvidersOnly || !hyper.Enabled() {
				return
			}
			path := cachePathFor("hyper")
			hyperSyncer.Init(realHyperClient{baseURL: hyper.BaseURL()}, path, autoupdate)

			item, err := hyperSyncer.Get(ctx)
			if err != nil {
				errs = append(errs, fmt.Errorf("SALAMEY was unable to fetch updated information from Hyper: %w", err)) //nolint:staticcheck
				return
			}
			providers.Append(item)
		})

		wg.Wait()

		providerList = slices.Collect(providers.Seq())
		providerErr = errors.Join(errs...)
	})

	providers := slices.Clone(providerList)
	if cfg != nil && cfg.Options != nil && !cfg.Options.DisableDefaultProviders {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		nvidia, err := nvidiaProvider(ctx, cfg)
		cancel()
		if err != nil {
			slog.Debug("Using static NVIDIA provider catalog", "err", err)
			nvidia = staticNVIDIAProvider()
		}
		providers = appendProviderIfMissing(providers, nvidia)
	}
	if !testing.Testing() {
		// Quick check: is llama already running? Only wait 2s for this probe.
		pingCtx, pingCancel := context.WithTimeout(context.Background(), 2*time.Second)
		provider, err := localLlamaProviderFromURL(pingCtx, localLlamaBaseURL(cfg))
		pingCancel()
		if err == nil {
			providers = prependProvider(providers, provider)
		} else if shouldAutoStartLocalLlama(cfg) {
			// Auto-start needs full model-load timeout — don't use the 2s probe context.
			startCtx, startCancel := context.WithTimeout(context.Background(), 3*time.Minute)
			manager := llamacpp.NewManager(cfg.Options.DataDirectory)
			if _, startErr := manager.Start(startCtx, localLlamaStartOptions(cfg)); startErr != nil {
				slog.Warn("Failed to auto-start llama.cpp", "error", startErr)
			} else {
				provider, err = localLlamaProviderFromURL(startCtx, localLlamaBaseURL(cfg))
				if err == nil {
					slog.Info("Successfully auto-started llama.cpp")
					providers = prependProvider(providers, provider)
				}
			}
			startCancel()
		}
	}
	return providers, providerErr
}

func localLlamaProvider(ctx context.Context, cfg *Config) (catwalk.Provider, error) {
	if cfg != nil && cfg.Options != nil && cfg.Options.LlamaCPP != nil && cfg.Options.LlamaCPP.Disabled {
		return catwalk.Provider{}, fmt.Errorf("local llama.cpp runtime disabled")
	}

	baseURL := localLlamaBaseURL(cfg)
	if envURL, ok := lookupCompatEnv("LLAMA_BASE_URL"); ok && strings.TrimSpace(envURL) != "" {
		baseURL = envURL
	}
	provider, err := localLlamaProviderFromURL(ctx, baseURL)
	if err != nil {
		if shouldAutoStartLocalLlama(cfg) {
			manager := llamacpp.NewManager(cfg.Options.DataDirectory)
			if _, startErr := manager.Start(ctx, localLlamaStartOptions(cfg)); startErr != nil {
				slog.Warn("Failed to auto-start llama.cpp", "baseURL", baseURL, "error", startErr)
			} else {
				provider, err = localLlamaProviderFromURL(ctx, baseURL)
				if err == nil {
					slog.Info("Successfully auto-started llama.cpp", "baseURL", baseURL)
					return provider, nil
				}
			}
		}
		slog.Warn("Failed to connect to llama.cpp server", "baseURL", baseURL, "error", err)
		if fallback, ok := fallbackLocalLlamaProvider(cfg, baseURL); ok {
			slog.Info("Using fallback llama.cpp provider metadata", "baseURL", baseURL, "models", len(fallback.Models))
			return fallback, nil
		}
		slog.Info("To use llama.cpp with salamey, start the server with: llama.cpp/server -m <model.gguf> --host 127.0.0.1 --port 8080")
		return catwalk.Provider{}, err
	}
	slog.Info("Successfully connected to llama.cpp server", "baseURL", baseURL, "models", len(provider.Models))
	return provider, nil
}

func localLlamaProviderFromURL(ctx context.Context, baseURL string) (catwalk.Provider, error) {
	return llamacpp.ProviderFromURL(ctx, baseURL)
}

func fallbackLocalLlamaProvider(cfg *Config, baseURL string) (catwalk.Provider, bool) {
	if cfg == nil {
		return catwalk.Provider{}, false
	}

	modelIDs := make([]string, 0, 4)
	addModelID := func(id string) {
		id = normalizeLocalLlamaModelID(id)
		if id == "" || slices.Contains(modelIDs, id) {
			return
		}
		modelIDs = append(modelIDs, id)
	}

	if cfg.Options != nil && cfg.Options.LlamaCPP != nil {
		addModelID(cfg.Options.LlamaCPP.Model)
	}
	if model, ok := cfg.Models[SelectedModelTypeLarge]; ok && strings.TrimSpace(model.Provider) == "llamacpp" {
		addModelID(model.Model)
	}
	if model, ok := cfg.Models[SelectedModelTypeSmall]; ok && strings.TrimSpace(model.Provider) == "llamacpp" {
		addModelID(model.Model)
	}
	for _, recent := range cfg.RecentModels {
		for _, model := range recent {
			if strings.TrimSpace(model.Provider) == "llamacpp" {
				addModelID(model.Model)
			}
		}
	}
	if providerCfg, ok := cfg.Providers.Get("llamacpp"); ok {
		for _, model := range providerCfg.Models {
			addModelID(model.ID)
		}
	}
	if len(modelIDs) == 0 {
		return catwalk.Provider{}, false
	}

	contextWindow := int64(32768)
	if cfg.Options != nil && cfg.Options.LlamaCPP != nil && cfg.Options.LlamaCPP.ContextSize > 0 {
		contextWindow = int64(cfg.Options.LlamaCPP.ContextSize)
	}

	models := make([]catwalk.Model, 0, len(modelIDs))
	modelInfos := make([]llamacpp.ModelInfo, 0, len(modelIDs))
	for _, id := range modelIDs {
		models = append(models, catwalk.Model{
			ID:               id,
			Name:             id,
			ContextWindow:    contextWindow,
			DefaultMaxTokens: min(int64(8192), contextWindow),
		})
		modelInfos = append(modelInfos, llamacpp.ModelInfo{
			ID:            id,
			Name:          id,
			ContextWindow: contextWindow,
		})
	}

	large, small := llamacpp.SelectDefaultModels(modelInfos)
	largeID := large.ID
	if model, ok := cfg.Models[SelectedModelTypeLarge]; ok && strings.TrimSpace(model.Provider) == "llamacpp" {
		if id := normalizeLocalLlamaModelID(model.Model); id != "" {
			largeID = id
		}
	}
	smallID := cmp.Or(small.ID, largeID)
	if model, ok := cfg.Models[SelectedModelTypeSmall]; ok && strings.TrimSpace(model.Provider) == "llamacpp" {
		if id := normalizeLocalLlamaModelID(model.Model); id != "" {
			smallID = id
		}
	}

	return catwalk.Provider{
		Name:                "llama.cpp",
		ID:                  catwalk.InferenceProvider("llamacpp"),
		APIEndpoint:         normalizeLlamaBaseURL(baseURL),
		Type:                catwalk.TypeOpenAICompat,
		DefaultLargeModelID: largeID,
		DefaultSmallModelID: smallID,
		Models:              models,
	}, true
}

func normalizeLocalLlamaModelID(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	if strings.ContainsAny(id, `/\\`) {
		return filepath.Base(id)
	}
	return id
}

func ProviderUsesKeylessLocalAuth(providerID, baseURL string) bool {
	if providerID == "llamacpp" {
		return true
	}
	baseURL = strings.ToLower(strings.TrimSpace(baseURL))
	if baseURL == "" {
		return false
	}
	return strings.HasPrefix(baseURL, "http://127.0.0.1:") ||
		strings.HasPrefix(baseURL, "http://localhost:") ||
		strings.HasPrefix(baseURL, "https://127.0.0.1:") ||
		strings.HasPrefix(baseURL, "https://localhost:")
}

func normalizeLlamaBaseURL(baseURL string) string {
	return llamacpp.NormalizeBaseURL(baseURL, "", 0)
}

func localLlamaBaseURL(cfg *Config) string {
	if cfg != nil && cfg.Options != nil && cfg.Options.LlamaCPP != nil {
		opts := cfg.Options.LlamaCPP
		return llamacpp.NormalizeBaseURL(opts.BaseURL, opts.Host, opts.Port)
	}
	return llamacpp.DefaultBaseURL
}

func shouldAutoStartLocalLlama(cfg *Config) bool {
	if cfg == nil || cfg.Options == nil || cfg.Options.LlamaCPP == nil {
		return false
	}
	opts := cfg.Options.LlamaCPP
	return !opts.Disabled && opts.AutoStart && strings.TrimSpace(opts.Model) != ""
}

func localLlamaStartOptions(cfg *Config) llamacpp.StartOptions {
	opts := cfg.Options.LlamaCPP
	timeout := time.Duration(opts.HealthcheckTimeout) * time.Second
	return llamacpp.StartOptions{
		Command:            opts.Command,
		Args:               slices.Clone(opts.Args),
		Env:                maps.Clone(opts.Env),
		BaseURL:            localLlamaBaseURL(cfg),
		ModelPath:          opts.Model,
		Host:               opts.Host,
		Port:               opts.Port,
		WorkingDir:         opts.WorkingDir,
		HealthcheckTimeout: timeout,
		ContextSize:        opts.ContextSize,
		GPULayers:          opts.GPULayers,
		Threads:            opts.Threads,
		Parallel:           opts.Parallel,
		FlashAttention:     opts.FlashAttention,
		NoMMap:             opts.NoMMap,
	}
}

func appendProviderIfMissing(providers []catwalk.Provider, provider catwalk.Provider) []catwalk.Provider {
	for i, existing := range providers {
		if existing.ID != provider.ID {
			continue
		}
		providers[i] = provider
		return providers
	}
	return append(providers, provider)
}

func prependProvider(providers []catwalk.Provider, provider catwalk.Provider) []catwalk.Provider {
	for i, existing := range providers {
		if existing.ID != provider.ID {
			continue
		}
		providers = append(providers[:i], providers[i+1:]...)
		break
	}
	return append([]catwalk.Provider{provider}, providers...)
}

type cache[T any] struct {
	path string
}

func newCache[T any](path string) cache[T] {
	return cache[T]{path: path}
}

func (c cache[T]) Get() (T, string, error) {
	var v T
	data, err := os.ReadFile(c.path)
	if err != nil {
		return v, "", fmt.Errorf("failed to read provider cache file: %w", err)
	}

	if err := json.Unmarshal(data, &v); err != nil {
		return v, "", fmt.Errorf("failed to unmarshal provider data from cache: %w", err)
	}

	return v, etag.Of(data), nil
}

func (c cache[T]) Store(v T) error {
	slog.Info("Saving provider data to disk", "path", c.path)
	if err := os.MkdirAll(filepath.Dir(c.path), 0o755); err != nil {
		return fmt.Errorf("failed to create directory for provider cache: %w", err)
	}

	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("failed to marshal provider data: %w", err)
	}

	if err := os.WriteFile(c.path, data, 0o644); err != nil {
		return fmt.Errorf("failed to write provider data to cache: %w", err)
	}
	return nil
}
