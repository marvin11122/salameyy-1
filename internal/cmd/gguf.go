package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/salamey/salamey/internal/config"
	"github.com/salamey/salamey/internal/gguf"
	"github.com/salamey/salamey/internal/gguf/registry"
	"github.com/salamey/salamey/internal/llamacpp"
	"github.com/spf13/cobra"
)

var ggufCmd = &cobra.Command{
	Use:   "gguf",
	Short: "Manage GGUF models for local inference",
	Long:  `Manage GGUF models including registration, scanning, downloading, and loading for local inference with llama.cpp.`,
}

var ggufListCmd = &cobra.Command{
	Use:     "list",
	Short:   "List registered GGUF models",
	Aliases: []string{"ls"},
	RunE: func(cmd *cobra.Command, _ []string) error {
		cfg, err := loadGGUFConfig(cmd)
		if err != nil {
			return err
		}

		reg := registry.NewRegistry(cfg.Options.DataDirectory)
		if err := reg.Load(); err != nil {
			return fmt.Errorf("load registry: %w", err)
		}

		filter, _ := cmd.Flags().GetString("filter")
		var filterArgs []string
		if filter != "" {
			filterArgs = strings.Split(filter, ",")
		}

		models := reg.ListModels(filterArgs...)
		if len(models) == 0 {
			fmt.Fprintln(cmd.OutOrStdout(), "No models registered. Use 'salamey gguf add <path>' or 'salamey gguf scan <dir>' to add models.")
			return nil
		}

		tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "ID\tNAME\tARCH\tPARAMS\tCTX\tQUANT\tSIZE\tSTATUS")
		for _, m := range models {
			_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%d\t%s\t%.2fGB\t%s\n",
				m.ID,
				m.GetDisplayName(),
				m.GetArchitecture(),
				m.GetParameterCount(),
				m.GetContextLength(),
				m.GetQuantType(),
				m.GetFileSizeGB(),
				m.Status,
			)
		}
		return tw.Flush()
	},
}

var ggufAddCmd = &cobra.Command{
	Use:   "add <path>",
	Short: "Add a GGUF model to the registry",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadGGUFConfig(cmd)
		if err != nil {
			return err
		}

		path := args[0]
		absPath, err := filepath.Abs(path)
		if err != nil {
			return fmt.Errorf("resolve path: %w", err)
		}

		if _, err := os.Stat(absPath); err != nil {
			return fmt.Errorf("file not found: %s", path)
		}

		reg := registry.NewRegistry(cfg.Options.DataDirectory)
		if err := reg.Load(); err != nil {
			return fmt.Errorf("load registry: %w", err)
		}

		entry, err := reg.AddModel(absPath)
		if err != nil {
			return fmt.Errorf("add model: %w", err)
		}

		if err := reg.Save(); err != nil {
			return fmt.Errorf("save registry: %w", err)
		}

		fmt.Fprintf(cmd.OutOrStdout(), "Added model: %s (ID: %s)\n", entry.GetDisplayName(), entry.ID)
		return nil
	},
}

var ggufScanCmd = &cobra.Command{
	Use:   "scan [directory]",
	Short: "Scan for GGUF files in a directory",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadGGUFConfig(cmd)
		if err != nil {
			return err
		}

		dir := "."
		if len(args) > 0 {
			dir = args[0]
		}

		recursive, _ := cmd.Flags().GetBool("recursive")

		var dirs []string
		if recursive {
			dirs = []string{dir}
		} else {
			dirs = []string{dir}
		}

		reg := registry.NewRegistry(cfg.Options.DataDirectory)
		if err := reg.Load(); err != nil {
			return fmt.Errorf("load registry: %w", err)
		}

		discovered, err := reg.Discover(dirs...)
		if err != nil {
			return fmt.Errorf("scan directory: %w", err)
		}

		if len(discovered) == 0 {
			fmt.Fprintln(cmd.OutOrStdout(), "No GGUF files found.")
			return nil
		}

		if err := reg.Save(); err != nil {
			return fmt.Errorf("save registry: %w", err)
		}

		fmt.Fprintf(cmd.OutOrStdout(), "Discovered %d model(s):\n", len(discovered))
		for _, m := range discovered {
			fmt.Fprintf(cmd.OutOrStdout(), "  - %s (ID: %s)\n", m.GetDisplayName(), m.ID)
		}
		return nil
	},
}

var ggufInfoCmd = &cobra.Command{
	Use:   "info <path>",
	Short: "Show detailed information about a GGUF model",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		path := args[0]
		absPath, err := filepath.Abs(path)
		if err != nil {
			return fmt.Errorf("resolve path: %w", err)
		}

		if _, err := os.Stat(absPath); err != nil {
			return fmt.Errorf("file not found: %s", path)
		}

		meta, err := gguf.Parse(absPath)
		if err != nil {
			return fmt.Errorf("parse GGUF: %w", err)
		}

		tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "FIELD\tVALUE")
		_, _ = fmt.Fprintf(tw, "file_path\t%s\n", meta.FilePath)
		_, _ = fmt.Fprintf(tw, "file_size\t%.2f GB\n", float64(meta.FileSize)/(1024*1024*1024))
		_, _ = fmt.Fprintf(tw, "gguf_version\t%d\n", meta.Version)
		_, _ = fmt.Fprintf(tw, "tensor_count\t%d\n", meta.TensorCount)

		if meta.Name != "" {
			_, _ = fmt.Fprintf(tw, "name\t%s\n", meta.Name)
		}
		if meta.Architecture != "" {
			_, _ = fmt.Fprintf(tw, "architecture\t%s\n", meta.Architecture)
		}
		if meta.Description != "" {
			_, _ = fmt.Fprintf(tw, "description\t%s\n", meta.Description)
		}
		if meta.Author != "" {
			_, _ = fmt.Fprintf(tw, "author\t%s\n", meta.Author)
		}
		if meta.License != "" {
			_, _ = fmt.Fprintf(tw, "license\t%s\n", meta.License)
		}

		_, _ = fmt.Fprintf(tw, "parameters\t%s\n", meta.ParameterCountString())
		_, _ = fmt.Fprintf(tw, "context_length\t%d\n", meta.ContextLength)
		_, _ = fmt.Fprintf(tw, "embedding_length\t%d\n", meta.EmbeddingLength)
		_, _ = fmt.Fprintf(tw, "layer_count\t%d\n", meta.LayerCount)
		_, _ = fmt.Fprintf(tw, "attention_heads\t%d\n", meta.AttentionHeadCount)
		_, _ = fmt.Fprintf(tw, "attention_heads_kv\t%d\n", meta.AttentionHeadCountKV)
		_, _ = fmt.Fprintf(tw, "feed_forward_length\t%d\n", meta.FeedForwardLength)
		_, _ = fmt.Fprintf(tw, "rope_dimensions\t%d\n", meta.RopeDimensionalCount)
		_, _ = fmt.Fprintf(tw, "quantization\t%s\n", meta.QuantType())
		_, _ = fmt.Fprintf(tw, "est_memory_needed\t%.2f GB\n", meta.EstimatedMemoryGB())

		return tw.Flush()
	},
}

var ggufCompareCmd = &cobra.Command{
	Use:   "compare <model> <model>...",
	Short: "Compare registered GGUF model metadata",
	Args:  cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadGGUFConfig(cmd)
		if err != nil {
			return err
		}
		reg := registry.NewRegistry(cfg.Options.DataDirectory)
		if err := reg.Load(); err != nil {
			return fmt.Errorf("load registry: %w", err)
		}

		entries := make([]*registry.ModelEntry, 0, len(args))
		for _, model := range args {
			entry, err := findRegisteredModel(reg, model)
			if err != nil {
				return err
			}
			entries = append(entries, entry)
		}

		tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "ID\tNAME\tARCH\tPARAMS\tCTX\tQUANT\tMEMORY\tPATH")
		for _, entry := range entries {
			_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%d\t%s\t%.2fGB\t%s\n",
				entry.ID,
				entry.GetDisplayName(),
				entry.GetArchitecture(),
				entry.GetParameterCount(),
				entry.GetContextLength(),
				entry.GetQuantType(),
				entry.GetEstimatedMemoryGB(),
				entry.Path,
			)
		}
		return tw.Flush()
	},
}

var ggufDownloadCmd = &cobra.Command{
	Use:   "download <repo-id>",
	Short: "Download a GGUF model from HuggingFace",
	Long: `Download a GGUF model from HuggingFace Hub.

Format: repo-id[/revision][/filename]
Examples:
  salamey gguf download TheBloke/Llama-2-7B-GGUF
  salamey gguf download TheBloke/Llama-2-7B-GGUF/main/llama-2-7b.Q4_K_M.gguf`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		repo := args[0]
		outputDir, _ := cmd.Flags().GetString("output-dir")

		parts := strings.Split(repo, "/")
		if len(parts) < 2 {
			return fmt.Errorf("invalid repo format, expected: org/repo[/revision][/filename]")
		}

		org := parts[0]
		repoName := parts[1]
		revision := "main"
		filename := ""

		if len(parts) >= 3 {
			revision = parts[2]
		}
		if len(parts) >= 4 {
			filename = parts[3]
		}

		if outputDir == "" {
			homeDir, err := os.UserHomeDir()
			if err != nil {
				return fmt.Errorf("get home dir: %w", err)
			}
			outputDir = filepath.Join(homeDir, ".salamey", "models", "gguf")
		}

		if err := os.MkdirAll(outputDir, 0o755); err != nil {
			return fmt.Errorf("create output dir: %w", err)
		}

		if filename == "" {
			fmt.Fprintf(cmd.OutOrStdout(), "Fetching model list from %s/%s...\n", org, repoName)
			files, err := listHuggingFaceFiles(org, repoName, revision, ".gguf")
			if err != nil {
				return fmt.Errorf("list files: %w", err)
			}
			if len(files) == 0 {
				return fmt.Errorf("no GGUF files found in %s/%s", org, repoName)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Found %d GGUF file(s):\n", len(files))
			for i, f := range files {
				fmt.Fprintf(cmd.OutOrStdout(), "  [%d] %s\n", i+1, f)
			}
			// Use the first (usually largest) file
			filename = files[0]
			fmt.Fprintf(cmd.OutOrStdout(), "Downloading: %s\n", filename)
		}

		url := fmt.Sprintf("https://huggingface.co/%s/%s/resolve/%s/%s", org, repoName, revision, filename)
		relativeFilename := filepath.Clean(filepath.FromSlash(filename))
		if relativeFilename == "." || relativeFilename == ".." ||
			strings.HasPrefix(relativeFilename, ".."+string(filepath.Separator)) ||
			filepath.IsAbs(relativeFilename) {
			return fmt.Errorf("invalid model filename %q", filename)
		}
		outputPath := filepath.Join(outputDir, relativeFilename)
		if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
			return fmt.Errorf("create model output directory: %w", err)
		}

		if err := downloadFile(url, outputPath, cmd.OutOrStdout()); err != nil {
			return fmt.Errorf("download: %w", err)
		}

		fmt.Fprintf(cmd.OutOrStdout(), "Downloaded to: %s\n", outputPath)

		// Optionally add to registry
		addToRegistry, _ := cmd.Flags().GetBool("add")
		if addToRegistry {
			cfg, err := loadGGUFConfig(cmd)
			if err != nil {
				return err
			}
			reg := registry.NewRegistry(cfg.Options.DataDirectory)
			if err := reg.Load(); err != nil {
				return fmt.Errorf("load registry: %w", err)
			}
			entry, err := reg.AddModel(outputPath)
			if err != nil {
				return fmt.Errorf("add to registry: %w", err)
			}
			if err := reg.Save(); err != nil {
				return fmt.Errorf("save registry: %w", err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Added to registry: %s (ID: %s)\n", entry.GetDisplayName(), entry.ID)
		}

		return nil
	},
}

var ggufLoadCmd = &cobra.Command{
	Use:   "load <model>",
	Short: "Start llama.cpp with a registered GGUF model",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadGGUFConfig(cmd)
		if err != nil {
			return err
		}

		modelID := args[0]

		reg := registry.NewRegistry(cfg.Options.DataDirectory)
		if err := reg.Load(); err != nil {
			return fmt.Errorf("load registry: %w", err)
		}

		// Try to find by ID or name
		entry, ok := reg.GetModel(modelID)
		if !ok {
			// Search by name
			models := reg.ListModels(modelID)
			if len(models) == 0 {
				return fmt.Errorf("model not found: %s", modelID)
			}
			entry = models[0]
		}

		if entry.Status == registry.StatusMissing {
			return fmt.Errorf("model file missing: %s", entry.Path)
		}

		port, _ := cmd.Flags().GetInt("port")
		gpuLayers, _ := cmd.Flags().GetInt("gpu-layers")
		ctxSize, _ := cmd.Flags().GetInt("ctx-size")
		threads, _ := cmd.Flags().GetInt("threads")

		opts := llamacpp.StartOptions{
			Command:     "llama-server",
			ModelPath:   entry.Path,
			Port:        port,
			GPULayers:   gpuLayers,
			ContextSize: ctxSize,
			Threads:     threads,
		}

		if opts.Port == 0 {
			opts.Port = 8080
		}
		if opts.GPULayers == 0 {
			opts.GPULayers = -1 // Use all available GPU layers
		}

		manager := llamacpp.NewManager(cfg.Options.DataDirectory)
		fmt.Fprintf(cmd.OutOrStdout(), "Starting llama.cpp with model: %s\n", entry.GetDisplayName())

		status, err := manager.Start(cmd.Context(), opts)
		if err != nil {
			return fmt.Errorf("start llama.cpp: %w", err)
		}

		if err := reg.MarkUsed(entry.ID); err != nil {
			// Non-fatal
			fmt.Fprintf(cmd.ErrOrStderr(), "Warning: failed to update usage stats: %v\n", err)
		}
		if err := reg.Save(); err != nil {
			// Non-fatal
			fmt.Fprintf(cmd.ErrOrStderr(), "Warning: failed to save registry: %v\n", err)
		}

		tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "FIELD\tVALUE")
		_, _ = fmt.Fprintf(tw, "status\tstarted\n")
		_, _ = fmt.Fprintf(tw, "base_url\t%s\n", status.BaseURL)
		_, _ = fmt.Fprintf(tw, "model\t%s\n", entry.GetDisplayName())
		_, _ = fmt.Fprintf(tw, "path\t%s\n", entry.Path)
		if status.State != nil {
			_, _ = fmt.Fprintf(tw, "pid\t%d\n", status.State.PID)
			_, _ = fmt.Fprintf(tw, "log\t%s\n", status.State.LogPath)
		}
		return tw.Flush()
	},
}

var ggufGPUCmd = &cobra.Command{
	Use:   "gpu",
	Short: "Show GPU information for local inference",
	RunE: func(cmd *cobra.Command, _ []string) error {
		info := detectGPUInfo()

		tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "FIELD\tVALUE")
		_, _ = fmt.Fprintf(tw, "platform\t%s\n", runtime.GOOS)
		_, _ = fmt.Fprintf(tw, "arch\t%s\n", runtime.GOARCH)

		if len(info.GPUs) == 0 {
			_, _ = fmt.Fprintln(tw, "gpu\tnone detected")
		} else {
			for i, gpu := range info.GPUs {
				_, _ = fmt.Fprintf(tw, "gpu.%d.name\t%s\n", i, gpu.Name)
				_, _ = fmt.Fprintf(tw, "gpu.%d.memory\t%s\n", i, gpu.Memory)
				_, _ = fmt.Fprintf(tw, "gpu.%d.type\t%s\n", i, gpu.Type)
			}
		}

		if info.CudaAvailable {
			_, _ = fmt.Fprintln(tw, "cuda\tavailable")
		} else {
			_, _ = fmt.Fprintln(tw, "cuda\tnot available")
		}

		if info.RocmAvailable {
			_, _ = fmt.Fprintln(tw, "rocm\tavailable")
		} else {
			_, _ = fmt.Fprintln(tw, "rocm\tnot available")
		}

		if info.MetalAvailable {
			_, _ = fmt.Fprintln(tw, "metal\tavailable")
		} else {
			_, _ = fmt.Fprintln(tw, "metal\tnot available")
		}

		return tw.Flush()
	},
}

var ggufBenchmarkCmd = &cobra.Command{
	Use:   "benchmark [model]",
	Short: "Benchmark a model exposed by the local llama.cpp server",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadLlamaConfigLight(cmd)
		if err != nil {
			return err
		}
		baseURL, _ := cmd.Flags().GetString("base-url")
		if baseURL == "" {
			baseURL = cfg.Options.LlamaCPP.BaseURL
		}

		manager := llamacpp.NewManager(cfg.Options.DataDirectory)
		status, err := manager.Status(cmd.Context(), baseURL)
		if err != nil {
			return err
		}
		if !status.Reachable || len(status.Models) == 0 {
			if status.LastError != nil {
				return fmt.Errorf("llama.cpp is not reachable: %w", status.LastError)
			}
			return fmt.Errorf("llama.cpp is not reachable at %s", status.BaseURL)
		}

		modelID := status.Models[0].ID
		if len(args) == 1 {
			modelID = args[0]
		}
		prompt, _ := cmd.Flags().GetString("prompt")
		maxTokens, _ := cmd.Flags().GetInt("max-tokens")
		iterations, _ := cmd.Flags().GetInt("iterations")
		if iterations < 1 {
			iterations = 1
		}

		results := make([]llamacpp.BenchmarkResult, 0, iterations)
		for i := 0; i < iterations; i++ {
			result, err := llamacpp.Benchmark(cmd.Context(), llamacpp.BenchmarkOptions{
				BaseURL:   status.BaseURL,
				Model:     modelID,
				Prompt:    prompt,
				MaxTokens: maxTokens,
			})
			if err != nil {
				return err
			}
			results = append(results, result)
		}

		var totalDuration time.Duration
		var totalCompletionTokens int
		for _, result := range results {
			totalDuration += result.Duration
			totalCompletionTokens += result.CompletionTokens
		}
		averageDuration := totalDuration / time.Duration(len(results))
		tokensPerSecond := 0.0
		if totalDuration > 0 {
			tokensPerSecond = float64(totalCompletionTokens) / totalDuration.Seconds()
		}

		tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "FIELD\tVALUE")
		_, _ = fmt.Fprintf(tw, "model\t%s\n", modelID)
		_, _ = fmt.Fprintf(tw, "base_url\t%s\n", status.BaseURL)
		_, _ = fmt.Fprintf(tw, "iterations\t%d\n", len(results))
		_, _ = fmt.Fprintf(tw, "avg_duration\t%s\n", averageDuration.Round(time.Millisecond))
		_, _ = fmt.Fprintf(tw, "completion_tokens\t%d\n", totalCompletionTokens)
		_, _ = fmt.Fprintf(tw, "completion_tokens_per_second\t%.2f\n", tokensPerSecond)
		return tw.Flush()
	},
}

type GPUInfo struct {
	GPUs           []GPU
	CudaAvailable  bool
	RocmAvailable  bool
	MetalAvailable bool
}

type GPU struct {
	Name   string
	Memory string
	Type   string
}

func detectGPUInfo() GPUInfo {
	info := GPUInfo{
		CudaAvailable:  detectCUDA(),
		RocmAvailable:  detectROCm(),
		MetalAvailable: detectMetal(),
	}

	// Try to detect NVIDIA GPUs
	if info.CudaAvailable {
		if gpus := detectNvidiaGPUs(); len(gpus) > 0 {
			info.GPUs = append(info.GPUs, gpus...)
		}
	}

	// Try to detect AMD GPUs
	if info.RocmAvailable {
		if gpus := detectAMDGPUs(); len(gpus) > 0 {
			info.GPUs = append(info.GPUs, gpus...)
		}
	}

	// macOS Metal detection
	if info.MetalAvailable && runtime.GOOS == "darwin" {
		info.GPUs = append(info.GPUs, GPU{
			Name:   "Apple Silicon GPU",
			Memory: "shared",
			Type:   "metal",
		})
	}

	return info
}

func detectCUDA() bool {
	// Check for NVIDIA GPU via nvidia-smi
	if runtime.GOOS == "linux" || runtime.GOOS == "darwin" {
		_, err := os.Stat("/dev/nvidia0")
		return err == nil
	}
	return false
}

func detectROCm() bool {
	if runtime.GOOS == "linux" {
		_, err := os.Stat("/dev/kfd")
		return err == nil
	}
	return false
}

func detectMetal() bool {
	return runtime.GOOS == "darwin"
}

func detectNvidiaGPUs() []GPU {
	// Simplified detection - in production, would parse nvidia-smi output
	return nil
}

func detectAMDGPUs() []GPU {
	// Simplified detection - in production, would parse rocm-smi output
	return nil
}

func findRegisteredModel(reg *registry.Registry, query string) (*registry.ModelEntry, error) {
	if entry, ok := reg.GetModel(query); ok {
		return entry, nil
	}
	if entry, ok := reg.GetModelByPath(query); ok {
		return entry, nil
	}
	models := reg.ListModels(query)
	if len(models) == 0 {
		return nil, fmt.Errorf("model not found: %s", query)
	}
	return models[0], nil
}

func listHuggingFaceFiles(org, repo, revision, suffix string) ([]string, error) {
	apiURL := fmt.Sprintf("https://huggingface.co/api/models/%s/%s/tree/%s", org, repo, revision)

	resp, err := http.Get(apiURL)
	if err != nil {
		return nil, fmt.Errorf("fetch file list: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("huggingface API returned status %d", resp.StatusCode)
	}

	var items []struct {
		Path string `json:"path"`
		Type string `json:"type"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		return nil, fmt.Errorf("decode file list: %w", err)
	}

	var files []string
	for _, item := range items {
		if item.Type == "file" && strings.HasSuffix(strings.ToLower(item.Path), suffix) {
			files = append(files, item.Path)
		}
	}

	return files, nil
}

func downloadFile(url, outputPath string, progress io.Writer) error {
	resp, err := http.Get(url)
	if err != nil {
		return fmt.Errorf("download request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download returned status %d", resp.StatusCode)
	}

	out, err := os.Create(outputPath)
	if err != nil {
		return fmt.Errorf("create output file: %w", err)
	}
	defer out.Close()

	// Simple progress display
	contentLength := resp.ContentLength
	var downloaded int64
	buf := make([]byte, 32*1024)
	startTime := time.Now()

	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := out.Write(buf[:n]); err != nil {
				return fmt.Errorf("write file: %w", err)
			}
			downloaded += int64(n)
			if contentLength > 0 && progress != nil {
				pct := float64(downloaded) / float64(contentLength) * 100
				elapsed := time.Since(startTime).Seconds()
				speed := float64(downloaded) / (1024 * 1024) / elapsed
				fmt.Fprintf(progress, "\rDownloading: %.1f%% (%.1f MB / %.1f MB) %.1f MB/s",
					pct,
					float64(downloaded)/(1024*1024),
					float64(contentLength)/(1024*1024),
					speed,
				)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return fmt.Errorf("read download: %w", readErr)
		}
	}

	if progress != nil {
		fmt.Fprintln(progress)
	}

	return nil
}

func loadGGUFConfig(cmd *cobra.Command) (*config.Config, error) {
	cwd, err := ResolveCwd(cmd)
	if err != nil {
		return nil, err
	}
	dataDir, _ := cmd.Flags().GetString("data-dir")
	debug, _ := cmd.Flags().GetBool("debug")
	return config.Init(cwd, dataDir, debug)
}

func init() {
	ggufListCmd.Flags().StringP("filter", "f", "", "Filter models by name or tag (comma-separated)")

	ggufScanCmd.Flags().BoolP("recursive", "r", true, "Scan directories recursively")

	ggufDownloadCmd.Flags().StringP("output-dir", "o", "", "Output directory for downloaded model")
	ggufDownloadCmd.Flags().BoolP("add", "a", true, "Add downloaded model to registry")

	ggufLoadCmd.Flags().IntP("port", "p", 8080, "Port for llama.cpp server")
	ggufLoadCmd.Flags().IntP("gpu-layers", "g", -1, "Number of GPU layers (-1 for all)")
	ggufLoadCmd.Flags().IntP("ctx-size", "c", 0, "Context size (0 for model default)")
	ggufLoadCmd.Flags().IntP("threads", "t", 0, "Number of CPU threads (0 for auto)")
	ggufBenchmarkCmd.Flags().String("base-url", "", "Base URL of the local llama.cpp server")
	ggufBenchmarkCmd.Flags().String("prompt", "", "Prompt to send during the benchmark")
	ggufBenchmarkCmd.Flags().Int("max-tokens", 64, "Maximum completion tokens per iteration")
	ggufBenchmarkCmd.Flags().Int("iterations", 1, "Number of benchmark iterations")

	ggufCmd.AddCommand(
		ggufListCmd,
		ggufAddCmd,
		ggufScanCmd,
		ggufInfoCmd,
		ggufCompareCmd,
		ggufDownloadCmd,
		ggufLoadCmd,
		ggufGPUCmd,
		ggufBenchmarkCmd,
	)

	rootCmd.AddCommand(ggufCmd)
}
