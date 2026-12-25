package cmd

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/salamey/salamey/internal/config"
	"github.com/salamey/salamey/internal/gguf/registry"
	"github.com/salamey/salamey/internal/llamacpp"
	"github.com/spf13/cobra"
)

var llamaCmd = &cobra.Command{
	Use:   "llama",
	Short: "Manage a local llama.cpp runtime for direct GGUF usage",
}

var llamaStartCmd = &cobra.Command{
	Use:   "start",
	Short: "Launch llama.cpp with a GGUF model and wire SALAMEY to it",
	RunE: func(cmd *cobra.Command, _ []string) error {
		cfg, err := loadLlamaConfig(cmd)
		if err != nil {
			return err
		}

		opts, err := mergedLlamaOptions(cmd, cfg.Options.LlamaCPP)
		if err != nil {
			return err
		}
		opts, _ = applyRecommendedLlamaOptions(opts)
		if !cmd.Flags().Changed("auto-start") && (cfg.Options == nil || cfg.Options.LlamaCPP == nil || !cfg.Options.LlamaCPP.AutoStart) {
			opts.AutoStart = true
		}

		manager := llamacpp.NewManager(cfg.Options.DataDirectory)
		status, err := manager.Start(cmd.Context(), toLlamaStartOptions(opts))
		if err != nil {
			return err
		}

		if err := persistLlamaOptions(cfg, opts); err != nil {
			return err
		}
		selectModel, _ := cmd.Flags().GetBool("select")
		if selectModel && len(status.Models) > 0 {
			if err := selectLocalLlamaModels(cfg, status.Models); err != nil {
				return err
			}
		}

		tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "FIELD\tVALUE")
		_, _ = fmt.Fprintf(tw, "status\tstarted\n")
		if status.State != nil {
			_, _ = fmt.Fprintf(tw, "pid\t%d\n", status.State.PID)
			_, _ = fmt.Fprintf(tw, "log\t%s\n", status.State.LogPath)
		}
		_, _ = fmt.Fprintf(tw, "base_url\t%s\n", status.BaseURL)
		_, _ = fmt.Fprintf(tw, "model_path\t%s\n", opts.Model)
		if len(status.Models) > 0 {
			ids := make([]string, 0, len(status.Models))
			for _, model := range status.Models {
				ids = append(ids, model.ID)
			}
			_, _ = fmt.Fprintf(tw, "models\t%s\n", strings.Join(ids, ", "))
		}
		return tw.Flush()
	},
}

var llamaStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Report local llama.cpp runtime status",
	RunE: func(cmd *cobra.Command, _ []string) error {
		cfg, err := loadLlamaConfigLight(cmd)
		if err != nil {
			return err
		}

		opts, err := mergedLlamaOptions(cmd, cfg.Options.LlamaCPP)
		if err != nil {
			return err
		}

		manager := llamacpp.NewManager(cfg.Options.DataDirectory)
		status, err := manager.Status(cmd.Context(), llamacpp.NormalizeBaseURL(opts.BaseURL, opts.Host, opts.Port))
		if err != nil {
			return err
		}

		tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "FIELD\tVALUE")
		_, _ = fmt.Fprintf(tw, "managed\t%t\n", status.Managed)
		_, _ = fmt.Fprintf(tw, "reachable\t%t\n", status.Reachable)
		_, _ = fmt.Fprintf(tw, "base_url\t%s\n", status.BaseURL)
		if status.State != nil {
			_, _ = fmt.Fprintf(tw, "pid\t%d\n", status.State.PID)
			_, _ = fmt.Fprintf(tw, "pid_running\t%t\n", status.PIDRunning)
			_, _ = fmt.Fprintf(tw, "model_path\t%s\n", status.State.ModelPath)
			_, _ = fmt.Fprintf(tw, "log\t%s\n", status.State.LogPath)
		}
		if len(status.Models) > 0 {
			ids := make([]string, 0, len(status.Models))
			for _, model := range status.Models {
				ids = append(ids, model.ID)
			}
			_, _ = fmt.Fprintf(tw, "models\t%s\n", strings.Join(ids, ", "))
		}
		if status.LastError != nil {
			_, _ = fmt.Fprintf(tw, "error\t%s\n", status.LastError)
		}
		return tw.Flush()
	},
}

var llamaLoadCmd = &cobra.Command{
	Use:   "load <model>",
	Short: "Load a registered or local GGUF model into llama.cpp",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadLlamaConfig(cmd)
		if err != nil {
			return err
		}

		modelPath, err := resolveLlamaModel(cfg, args[0])
		if err != nil {
			return err
		}

		opts, err := mergedLlamaOptions(cmd, cfg.Options.LlamaCPP)
		if err != nil {
			return err
		}
		opts.Model = modelPath
		opts, _ = applyRecommendedLlamaOptions(opts)
		opts.AutoStart = true

		manager := llamacpp.NewManager(cfg.Options.DataDirectory)
		status, err := manager.Start(cmd.Context(), toLlamaStartOptions(opts))
		if err != nil {
			return err
		}
		if err := persistLlamaOptions(cfg, opts); err != nil {
			return err
		}
		if len(status.Models) > 0 {
			if err := selectLocalLlamaModels(cfg, status.Models); err != nil {
				return err
			}
		}

		printLlamaStatus(cmd, status, "loaded", opts.Model)
		return nil
	},
}

var llamaSwitchCmd = &cobra.Command{
	Use:   "switch <model>",
	Short: "Select a registered GGUF model without restarting llama.cpp",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := loadLlamaConfig(cmd)
		if err != nil {
			return err
		}

		modelPath, err := resolveLlamaModel(cfg, args[0])
		if err != nil {
			return err
		}
		modelID := filepath.Base(modelPath)
		model := config.SelectedModel{
			Provider:  "llamacpp",
			Model:     modelID,
			MaxTokens: 8192,
		}
		role, _ := cmd.Flags().GetString("role")
		switch role {
		case "large":
			if err := cfg.UpdatePreferredModel(config.SelectedModelTypeLarge, model); err != nil {
				return err
			}
		case "small":
			if err := cfg.UpdatePreferredModel(config.SelectedModelTypeSmall, model); err != nil {
				return err
			}
		case "both":
			if err := cfg.UpdatePreferredModel(config.SelectedModelTypeLarge, model); err != nil {
				return err
			}
			if err := cfg.UpdatePreferredModel(config.SelectedModelTypeSmall, model); err != nil {
				return err
			}
		default:
			return fmt.Errorf("invalid role %q, expected large, small, or both", role)
		}

		if err := persistLlamaOptions(cfg, func() *config.LlamaCPPOptions {
			opts := cloneLlamaOptions(cfg.Options.LlamaCPP)
			opts.Model = modelPath
			return opts
		}()); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Switched %s model to %s\n", role, modelID)
		return nil
	},
}

var llamaDoctorCmd = &cobra.Command{
	Use:   "doctor",
	Short: "Inspect local llama.cpp readiness and recommended runtime tuning",
	RunE: func(cmd *cobra.Command, _ []string) error {
		cfg, err := loadLlamaConfigLight(cmd)
		if err != nil {
			return err
		}

		opts, err := mergedLlamaOptions(cmd, cfg.Options.LlamaCPP)
		if err != nil {
			return err
		}

		manager := llamacpp.NewManager(cfg.Options.DataDirectory)
		status, err := manager.Status(cmd.Context(), llamacpp.NormalizeBaseURL(opts.BaseURL, opts.Host, opts.Port))
		if err != nil {
			return err
		}
		rec := llamacpp.RecommendOptions(toLlamaStartOptions(opts))

		tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "FIELD\tVALUE")
		_, _ = fmt.Fprintf(tw, "reachable\t%t\n", status.Reachable)
		_, _ = fmt.Fprintf(tw, "managed\t%t\n", status.Managed)
		_, _ = fmt.Fprintf(tw, "base_url\t%s\n", status.BaseURL)
		if status.State != nil {
			_, _ = fmt.Fprintf(tw, "model_path\t%s\n", status.State.ModelPath)
			_, _ = fmt.Fprintf(tw, "pid\t%d\n", status.State.PID)
			_, _ = fmt.Fprintf(tw, "pid_running\t%t\n", status.PIDRunning)
			_, _ = fmt.Fprintf(tw, "log\t%s\n", status.State.LogPath)
		} else {
			_, _ = fmt.Fprintf(tw, "model_path\t%s\n", opts.Model)
		}
		_, _ = fmt.Fprintf(tw, "threads.current\t%d\n", opts.Threads)
		_, _ = fmt.Fprintf(tw, "threads.recommended\t%d\n", rec.Threads)
		_, _ = fmt.Fprintf(tw, "parallel.current\t%d\n", opts.Parallel)
		_, _ = fmt.Fprintf(tw, "parallel.recommended\t%d\n", rec.Parallel)
		_, _ = fmt.Fprintf(tw, "ctx.current\t%d\n", opts.ContextSize)
		_, _ = fmt.Fprintf(tw, "ctx.recommended\t%d\n", rec.ContextSize)
		_, _ = fmt.Fprintf(tw, "developer_preset.recommended\t%s\n", config.LlamaLocalDeveloperPreset)
		_, _ = fmt.Fprintf(tw, "sampling.large.recommended\t%s\n", config.LlamaLocalLargePreset)
		_, _ = fmt.Fprintf(tw, "sampling.small.recommended\t%s\n", config.LlamaLocalSmallPreset)
		for i, note := range rec.Notes {
			_, _ = fmt.Fprintf(tw, "note.%d\t%s\n", i+1, note)
		}
		if status.LastError != nil {
			_, _ = fmt.Fprintf(tw, "error\t%s\n", status.LastError)
		}
		return tw.Flush()
	},
}

var llamaStopCmd = &cobra.Command{
	Use:   "stop",
	Short: "Stop the managed llama.cpp runtime",
	RunE: func(cmd *cobra.Command, _ []string) error {
		cfg, err := loadLlamaConfigLight(cmd)
		if err != nil {
			return err
		}

		force, _ := cmd.Flags().GetBool("force")
		manager := llamacpp.NewManager(cfg.Options.DataDirectory)
		status, err := manager.Stop(cmd.Context(), force)
		if err != nil {
			return err
		}

		tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "FIELD\tVALUE")
		_, _ = fmt.Fprintf(tw, "status\tstopped\n")
		_, _ = fmt.Fprintf(tw, "base_url\t%s\n", status.BaseURL)
		if status.State != nil {
			_, _ = fmt.Fprintf(tw, "pid\t%d\n", status.State.PID)
		}
		return tw.Flush()
	},
}

var llamaOptimizeCmd = &cobra.Command{
	Use:   "optimize",
	Short: "Persist recommended local llama.cpp defaults for efficient local coding",
	RunE: func(cmd *cobra.Command, _ []string) error {
		cfg, err := loadLlamaConfig(cmd)
		if err != nil {
			return err
		}

		opts, err := mergedLlamaOptions(cmd, cfg.Options.LlamaCPP)
		if err != nil {
			return err
		}
		opts, rec := applyRecommendedLlamaOptions(opts)
		if !cmd.Flags().Changed("auto-start") {
			opts.AutoStart = true
		}
		if err := persistLlamaOptions(cfg, opts); err != nil {
			return err
		}

		applyPrompt, _ := cmd.Flags().GetBool("developer-preset")
		if applyPrompt {
			preset, _, err := config.ApplyDeveloperPromptPreset(config.NormalizeDeveloperPromptOptions(cfg.Options.DeveloperPrompt), config.LlamaLocalDeveloperPreset)
			if err != nil {
				return err
			}
			cfg.Options.DeveloperPrompt = &preset
			if err := cfg.SetConfigField("options.developer_prompt", preset); err != nil {
				return err
			}
		}

		selectModel, _ := cmd.Flags().GetBool("select")
		if selectModel {
			manager := llamacpp.NewManager(cfg.Options.DataDirectory)
			if status, err := manager.Status(cmd.Context(), opts.BaseURL); err == nil && status.Reachable && len(status.Models) > 0 {
				if err := selectLocalLlamaModels(cfg, status.Models); err != nil {
					return err
				}
			}
		}

		tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "FIELD\tVALUE")
		_, _ = fmt.Fprintf(tw, "status\toptimized\n")
		_, _ = fmt.Fprintf(tw, "threads\t%d\n", rec.Threads)
		_, _ = fmt.Fprintf(tw, "parallel\t%d\n", rec.Parallel)
		_, _ = fmt.Fprintf(tw, "ctx_size\t%d\n", rec.ContextSize)
		_, _ = fmt.Fprintf(tw, "auto_start\t%t\n", opts.AutoStart)
		return tw.Flush()
	},
}

func init() {
	llamaStartCmd.Flags().String("model", "", "Path to the GGUF model to launch")
	llamaStartCmd.Flags().String("command", "", "llama.cpp server command or absolute path")
	llamaStartCmd.Flags().StringArray("arg", nil, "Additional llama.cpp argument (repeatable)")
	llamaStartCmd.Flags().StringArray("env", nil, "Environment variable for llama.cpp in KEY=VALUE form")
	llamaStartCmd.Flags().String("base-url", "", "Explicit base URL for the local llama.cpp server")
	llamaStartCmd.Flags().String("host", "", "Host to bind the local llama.cpp server to")
	llamaStartCmd.Flags().Int("port", 0, "Port to bind the local llama.cpp server to")
	llamaStartCmd.Flags().String("working-dir", "", "Working directory for the local llama.cpp server process")
	llamaStartCmd.Flags().Int("healthcheck-timeout", 0, "Seconds to wait for llama.cpp readiness")
	llamaStartCmd.Flags().Int("ctx-size", 0, "Context size passed to llama.cpp")
	llamaStartCmd.Flags().Int("gpu-layers", 0, "GPU layer count passed to llama.cpp")
	llamaStartCmd.Flags().Int("threads", 0, "Thread count passed to llama.cpp")
	llamaStartCmd.Flags().Int("parallel", 0, "Parallel slot count passed to llama.cpp")
	llamaStartCmd.Flags().Bool("flash-attention", false, "Enable flash attention when launching llama.cpp")
	llamaStartCmd.Flags().Bool("no-mmap", false, "Disable mmap when launching llama.cpp")
	llamaStartCmd.Flags().Bool("auto-start", true, "Persist auto-start for this local llama.cpp runtime")
	llamaStartCmd.Flags().Bool("select", true, "Select the launched local model for SALAMEY large/small usage")

	llamaStatusCmd.Flags().String("base-url", "", "Base URL to probe instead of the configured local llama.cpp endpoint")
	llamaStatusCmd.Flags().String("host", "", "Host override used with --base-url omission")
	llamaStatusCmd.Flags().Int("port", 0, "Port override used with --base-url omission")
	llamaDoctorCmd.Flags().String("base-url", "", "Base URL to probe instead of the configured local llama.cpp endpoint")
	llamaDoctorCmd.Flags().String("host", "", "Host override used with --base-url omission")
	llamaDoctorCmd.Flags().Int("port", 0, "Port override used with --base-url omission")

	llamaStopCmd.Flags().Bool("force", false, "Force kill the managed llama.cpp runtime")
	llamaSwitchCmd.Flags().String("role", "both", "Model slot to update: large, small, or both")
	llamaOptimizeCmd.Flags().String("model", "", "Path to the GGUF model to optimize around")
	llamaOptimizeCmd.Flags().String("base-url", "", "Explicit base URL for the local llama.cpp server")
	llamaOptimizeCmd.Flags().String("host", "", "Host to bind the local llama.cpp server to")
	llamaOptimizeCmd.Flags().Int("port", 0, "Port to bind the local llama.cpp server to")
	llamaOptimizeCmd.Flags().Int("ctx-size", 0, "Context size override")
	llamaOptimizeCmd.Flags().Int("threads", 0, "Thread override")
	llamaOptimizeCmd.Flags().Int("parallel", 0, "Parallel slot override")
	llamaOptimizeCmd.Flags().Bool("auto-start", true, "Persist auto-start for this local llama.cpp runtime")
	llamaOptimizeCmd.Flags().Bool("select", true, "Select the reachable local model after optimizing")
	llamaOptimizeCmd.Flags().Bool("developer-preset", true, "Apply the borg-core developer prompt preset for local coding")

	llamaCmd.AddCommand(
		llamaStartCmd,
		llamaLoadCmd,
		llamaStatusCmd,
		llamaSwitchCmd,
		llamaDoctorCmd,
		llamaOptimizeCmd,
		llamaStopCmd,
	)
	rootCmd.AddCommand(llamaCmd)
}

func resolveLlamaModel(cfg *config.Config, model string) (string, error) {
	if info, err := os.Stat(model); err == nil && !info.IsDir() {
		return filepath.Abs(model)
	}

	reg := registry.NewRegistry(cfg.Options.DataDirectory)
	if err := reg.Load(); err != nil {
		return "", fmt.Errorf("load model registry: %w", err)
	}
	if entry, ok := reg.GetModel(model); ok {
		if entry.Status == registry.StatusMissing {
			return "", fmt.Errorf("model file missing: %s", entry.Path)
		}
		if _, err := os.Stat(entry.Path); err != nil {
			return "", fmt.Errorf("model file missing: %s", entry.Path)
		}
		return entry.Path, nil
	}
	for _, entry := range reg.ListModels(model) {
		if entry.Status != registry.StatusMissing {
			if _, err := os.Stat(entry.Path); err != nil {
				continue
			}
			return entry.Path, nil
		}
	}
	return "", fmt.Errorf("model not found: %s", model)
}

func printLlamaStatus(cmd *cobra.Command, status *llamacpp.Status, state, modelPath string) {
	tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "FIELD\tVALUE")
	_, _ = fmt.Fprintf(tw, "status\t%s\n", state)
	_, _ = fmt.Fprintf(tw, "base_url\t%s\n", status.BaseURL)
	_, _ = fmt.Fprintf(tw, "model_path\t%s\n", modelPath)
	if status.State != nil {
		_, _ = fmt.Fprintf(tw, "pid\t%d\n", status.State.PID)
		_, _ = fmt.Fprintf(tw, "log\t%s\n", status.State.LogPath)
	}
	_ = tw.Flush()
}

func loadLlamaConfig(cmd *cobra.Command) (*config.Config, error) {
	cwd, err := ResolveCwd(cmd)
	if err != nil {
		return nil, err
	}
	dataDir, _ := cmd.Flags().GetString("data-dir")
	debug, _ := cmd.Flags().GetBool("debug")

	restorePrimary, hadPrimary := os.LookupEnv("SALAMEY_DISABLE_PROVIDER_AUTO_UPDATE")
	restoreCompat, hadCompat := os.LookupEnv("CRUSH_DISABLE_PROVIDER_AUTO_UPDATE")
	_ = os.Setenv("SALAMEY_DISABLE_PROVIDER_AUTO_UPDATE", "1")
	_ = os.Setenv("CRUSH_DISABLE_PROVIDER_AUTO_UPDATE", "1")
	defer func() {
		if hadPrimary {
			_ = os.Setenv("SALAMEY_DISABLE_PROVIDER_AUTO_UPDATE", restorePrimary)
		} else {
			_ = os.Unsetenv("SALAMEY_DISABLE_PROVIDER_AUTO_UPDATE")
		}
		if hadCompat {
			_ = os.Setenv("CRUSH_DISABLE_PROVIDER_AUTO_UPDATE", restoreCompat)
		} else {
			_ = os.Unsetenv("CRUSH_DISABLE_PROVIDER_AUTO_UPDATE")
		}
	}()

	return config.Init(cwd, dataDir, debug)
}

func loadLlamaConfigLight(cmd *cobra.Command) (*config.Config, error) {
	cwd, err := ResolveCwd(cmd)
	if err != nil {
		return nil, err
	}
	dataDir, _ := cmd.Flags().GetString("data-dir")
	paths := []string{config.GlobalConfig(), config.GlobalConfigData()}
	paths = append(paths, findProjectConfigs(cwd)...)

	cfg, err := loadDoctorConfig(paths)
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		cfg = &config.Config{}
	}
	if cfg.Options == nil {
		cfg.Options = &config.Options{}
	}
	if cfg.Options.LlamaCPP == nil {
		cfg.Options.LlamaCPP = &config.LlamaCPPOptions{}
	}
	if cfg.Models == nil {
		cfg.Models = make(map[config.SelectedModelType]config.SelectedModel)
	}
	if cfg.RecentModels == nil {
		cfg.RecentModels = make(map[config.SelectedModelType][]config.SelectedModel)
	}
	cfg.Options.DataDirectory = resolveDoctorDataDir(cwd, dataDir, cfg)
	if cfg.Options.LlamaCPP.Command == "" {
		cfg.Options.LlamaCPP.Command = "llama-server"
	}
	if cfg.Options.LlamaCPP.Host == "" {
		cfg.Options.LlamaCPP.Host = "127.0.0.1"
	}
	if cfg.Options.LlamaCPP.Port == 0 {
		cfg.Options.LlamaCPP.Port = 8080
	}
	if cfg.Options.LlamaCPP.HealthcheckTimeout == 0 {
		cfg.Options.LlamaCPP.HealthcheckTimeout = 20
	}
	return cfg, nil
}

func mergedLlamaOptions(cmd *cobra.Command, base *config.LlamaCPPOptions) (*config.LlamaCPPOptions, error) {
	opts := cloneLlamaOptions(base)
	flags := cmd.Flags()

	if flags.Changed("model") {
		model, _ := flags.GetString("model")
		opts.Model = model
	}
	if flags.Changed("command") {
		command, _ := flags.GetString("command")
		opts.Command = command
	}
	if flags.Changed("arg") {
		args, _ := flags.GetStringArray("arg")
		opts.Args = args
	}
	if flags.Changed("env") {
		envPairs, _ := flags.GetStringArray("env")
		envMap, err := parseEnvPairs(envPairs)
		if err != nil {
			return nil, err
		}
		opts.Env = envMap
	}
	if flags.Changed("base-url") {
		baseURL, _ := flags.GetString("base-url")
		opts.BaseURL = baseURL
	}
	if flags.Changed("host") {
		host, _ := flags.GetString("host")
		opts.Host = host
	}
	if flags.Changed("port") {
		port, _ := flags.GetInt("port")
		opts.Port = port
	}
	if flags.Changed("working-dir") {
		workingDir, _ := flags.GetString("working-dir")
		opts.WorkingDir = workingDir
	}
	if flags.Changed("healthcheck-timeout") {
		timeout, _ := flags.GetInt("healthcheck-timeout")
		opts.HealthcheckTimeout = timeout
	}
	if flags.Changed("ctx-size") {
		value, _ := flags.GetInt("ctx-size")
		opts.ContextSize = value
	}
	if flags.Changed("gpu-layers") {
		value, _ := flags.GetInt("gpu-layers")
		opts.GPULayers = value
	}
	if flags.Changed("threads") {
		value, _ := flags.GetInt("threads")
		opts.Threads = value
	}
	if flags.Changed("parallel") {
		value, _ := flags.GetInt("parallel")
		opts.Parallel = value
	}
	if flags.Changed("flash-attention") {
		value, _ := flags.GetBool("flash-attention")
		opts.FlashAttention = &value
	}
	if flags.Changed("no-mmap") {
		value, _ := flags.GetBool("no-mmap")
		opts.NoMMap = &value
	}
	if flags.Changed("auto-start") {
		value, _ := flags.GetBool("auto-start")
		opts.AutoStart = value
	}

	opts.BaseURL = llamacpp.NormalizeBaseURL(opts.BaseURL, opts.Host, opts.Port)
	if opts.HealthcheckTimeout == 0 {
		opts.HealthcheckTimeout = 20
	}
	if opts.Command == "" {
		opts.Command = "llama-server"
	}
	if opts.Host == "" {
		opts.Host = "127.0.0.1"
	}
	if opts.Port == 0 {
		opts.Port = 8080
	}
	if strings.TrimSpace(opts.Model) != "" {
		opts.Model = filepath.Clean(opts.Model)
	}
	return opts, nil
}

func applyRecommendedLlamaOptions(opts *config.LlamaCPPOptions) (*config.LlamaCPPOptions, llamacpp.Recommendation) {
	out := cloneLlamaOptions(opts)
	rec := llamacpp.RecommendOptions(toLlamaStartOptions(out))
	if out.Threads <= 0 {
		out.Threads = rec.Threads
	}
	if out.Parallel <= 0 {
		out.Parallel = rec.Parallel
	}
	if out.ContextSize <= 0 {
		out.ContextSize = rec.ContextSize
	}
	return out, rec
}

func toLlamaStartOptions(opts *config.LlamaCPPOptions) llamacpp.StartOptions {
	return llamacpp.StartOptions{
		Command:            opts.Command,
		Args:               append([]string(nil), opts.Args...),
		Env:                cloneStringMap(opts.Env),
		BaseURL:            opts.BaseURL,
		ModelPath:          opts.Model,
		Host:               opts.Host,
		Port:               opts.Port,
		WorkingDir:         opts.WorkingDir,
		HealthcheckTimeout: time.Duration(opts.HealthcheckTimeout) * time.Second,
		ContextSize:        opts.ContextSize,
		GPULayers:          opts.GPULayers,
		Threads:            opts.Threads,
		Parallel:           opts.Parallel,
		FlashAttention:     opts.FlashAttention,
		NoMMap:             opts.NoMMap,
	}
}

func persistLlamaOptions(cfg *config.Config, opts *config.LlamaCPPOptions) error {
	fields := []struct {
		key   string
		value any
	}{
		{"options.llama_cpp.command", opts.Command},
		{"options.llama_cpp.args", opts.Args},
		{"options.llama_cpp.env", opts.Env},
		{"options.llama_cpp.base_url", opts.BaseURL},
		{"options.llama_cpp.model", opts.Model},
		{"options.llama_cpp.host", opts.Host},
		{"options.llama_cpp.port", opts.Port},
		{"options.llama_cpp.working_dir", opts.WorkingDir},
		{"options.llama_cpp.auto_start", opts.AutoStart},
		{"options.llama_cpp.healthcheck_timeout", opts.HealthcheckTimeout},
		{"options.llama_cpp.context_size", opts.ContextSize},
		{"options.llama_cpp.gpu_layers", opts.GPULayers},
		{"options.llama_cpp.threads", opts.Threads},
		{"options.llama_cpp.parallel", opts.Parallel},
	}
	for _, field := range fields {
		if err := cfg.SetConfigField(field.key, field.value); err != nil {
			return err
		}
	}
	if opts.FlashAttention != nil {
		if err := cfg.SetConfigField("options.llama_cpp.flash_attention", *opts.FlashAttention); err != nil {
			return err
		}
	}
	if opts.NoMMap != nil {
		if err := cfg.SetConfigField("options.llama_cpp.no_mmap", *opts.NoMMap); err != nil {
			return err
		}
	}
	return nil
}

func selectLocalLlamaModels(cfg *config.Config, models []llamacpp.ModelInfo) error {
	largeInfo, smallInfo := llamacpp.SelectDefaultModels(models)
	if strings.TrimSpace(largeInfo.ID) == "" {
		return fmt.Errorf("llama.cpp returned no selectable models")
	}

	largeContextWindow := largeInfo.ContextWindow
	if largeContextWindow == 0 {
		largeContextWindow = 32768
	}
	large := config.SelectedModel{
		Provider:  "llamacpp",
		Model:     largeInfo.ID,
		MaxTokens: min(int64(8192), largeContextWindow),
	}

	smallContextWindow := smallInfo.ContextWindow
	if smallContextWindow == 0 {
		smallContextWindow = 32768
	}
	small := config.SelectedModel{
		Provider:  "llamacpp",
		Model:     cmp.Or(strings.TrimSpace(smallInfo.ID), largeInfo.ID),
		MaxTokens: min(int64(4096), smallContextWindow),
	}
	if err := cfg.UpdatePreferredModel(config.SelectedModelTypeLarge, large); err != nil {
		return err
	}
	return cfg.UpdatePreferredModel(config.SelectedModelTypeSmall, small)
}

func cloneLlamaOptions(base *config.LlamaCPPOptions) *config.LlamaCPPOptions {
	if base == nil {
		return &config.LlamaCPPOptions{}
	}
	out := *base
	out.Args = append([]string(nil), base.Args...)
	out.Env = cloneStringMap(base.Env)
	if base.FlashAttention != nil {
		value := *base.FlashAttention
		out.FlashAttention = &value
	}
	if base.NoMMap != nil {
		value := *base.NoMMap
		out.NoMMap = &value
	}
	return &out
}

func cloneStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

func parseEnvPairs(items []string) (map[string]string, error) {
	if len(items) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(items))
	for _, item := range items {
		key, value, ok := strings.Cut(item, "=")
		if !ok || key == "" {
			return nil, fmt.Errorf("invalid env entry %q, expected KEY=VALUE", item)
		}
		out[key] = value
	}
	return out, nil
}
