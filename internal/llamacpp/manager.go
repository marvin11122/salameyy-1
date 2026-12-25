package llamacpp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/salamey/salamey/internal/gguf/gpu"
	"github.com/salamey/salamey/internal/gguf/registry"
)

type StartOptions struct {
	Command            string
	Args               []string
	Env                map[string]string
	BaseURL            string
	ModelPath          string
	Host               string
	Port               int
	WorkingDir         string
	HealthcheckTimeout time.Duration
	ContextSize        int
	GPULayers          int
	Threads            int
	Parallel           int
	FlashAttention     *bool
	NoMMap             *bool
}

type State struct {
	PID        int       `json:"pid"`
	Command    string    `json:"command"`
	Args       []string  `json:"args"`
	BaseURL    string    `json:"base_url"`
	ModelPath  string    `json:"model_path"`
	LogPath    string    `json:"log_path"`
	StartedAt  time.Time `json:"started_at"`
	WorkingDir string    `json:"working_dir,omitempty"`
}

type Status struct {
	BaseURL    string
	Managed    bool
	Reachable  bool
	PIDRunning bool
	Models     []ModelInfo
	State      *State
	LastError  error
}

// GPUConfig contains optimal GPU configuration for model loading.
type GPUConfig struct {
	GPUInfo            gpu.GPUInfo
	RecommendedLayers  int
	UseGPU             bool
	AvailableMemoryMB  int64
	EstimatedModelSize float64
}

// Stats contains server statistics.
type Stats struct {
	Uptime       time.Duration `json:"uptime"`
	Requests     int64         `json:"requests"`
	TokensPerSec float64       `json:"tokens_per_sec"`
	TotalTokens  int64         `json:"total_tokens"`
	Managed      bool          `json:"managed"`
	Reachable    bool          `json:"reachable"`
	ModelPath    string        `json:"model_path,omitempty"`
}

// HealthStatus contains detailed health information.
type HealthStatus struct {
	*Status
	SystemInfo *gpu.SystemInfo `json:"system_info"`
	GPUConfig  *GPUConfig      `json:"gpu_config,omitempty"`
	Uptime     time.Duration   `json:"uptime"`
}

type Manager struct {
	dataDir string
}

func NewManager(dataDir string) *Manager {
	return &Manager{dataDir: dataDir}
}

func (m *Manager) Start(ctx context.Context, opts StartOptions) (*Status, error) {
	opts = opts.withDefaults()
	if strings.TrimSpace(opts.ModelPath) == "" {
		return nil, fmt.Errorf("llama.cpp model path is required")
	}
	if _, err := os.Stat(opts.ModelPath); err != nil {
		return nil, fmt.Errorf("llama.cpp model path %q is not readable: %w", opts.ModelPath, err)
	}
	if status, err := m.Status(ctx, opts.BaseURL); err == nil && status.Reachable {
		return nil, fmt.Errorf("llama.cpp server already reachable at %s", status.BaseURL)
	}

	command, err := resolveCommand(opts.Command)
	if err != nil {
		return nil, err
	}

	logPath := m.logPath()
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return nil, fmt.Errorf("create llama.cpp log directory: %w", err)
	}
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open llama.cpp log file: %w", err)
	}
	defer logFile.Close()

	cmd := exec.Command(command, buildArgs(opts)...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Stdin = nil
	cmd.Dir = opts.WorkingDir
	cmd.Env = mergeEnv(os.Environ(), opts.Env)
	detachCommand(cmd)

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start llama.cpp: %w", err)
	}
	pid := cmd.Process.Pid
	_ = cmd.Process.Release()

	state := &State{
		PID:        pid,
		Command:    command,
		Args:       buildArgs(opts),
		BaseURL:    opts.BaseURL,
		ModelPath:  opts.ModelPath,
		LogPath:    logPath,
		StartedAt:  time.Now().UTC(),
		WorkingDir: opts.WorkingDir,
	}
	if err := m.saveState(state); err != nil {
		return nil, err
	}

	readyCtx, cancel := context.WithTimeout(ctx, opts.HealthcheckTimeout)
	defer cancel()
	models, err := WaitUntilReady(readyCtx, opts.BaseURL, 250*time.Millisecond)
	status := &Status{
		BaseURL:    opts.BaseURL,
		Managed:    true,
		PIDRunning: true,
		State:      state,
	}
	if err != nil {
		status.LastError = err
		return status, fmt.Errorf("llama.cpp started with pid %d but did not become ready within %s: %w", pid, opts.HealthcheckTimeout, err)
	}
	status.Reachable = true
	status.Models = models
	return status, nil
}

func (m *Manager) Status(ctx context.Context, baseURL string) (*Status, error) {
	state, err := m.LoadState()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	status := &Status{
		Managed: state != nil,
		State:   state,
	}
	if state != nil {
		status.BaseURL = state.BaseURL
		status.PIDRunning = processRunning(state.PID)
	}
	if strings.TrimSpace(baseURL) != "" {
		status.BaseURL = NormalizeBaseURL(baseURL, "", 0)
	}
	if status.BaseURL == "" {
		status.BaseURL = DefaultBaseURL
	}

	models, queryErr := QueryModels(ctx, status.BaseURL)
	if queryErr != nil {
		status.LastError = queryErr
		return status, nil
	}
	status.Reachable = true
	status.Models = models
	return status, nil
}

func (m *Manager) Stop(ctx context.Context, force bool) (*Status, error) {
	state, err := m.LoadState()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("no managed llama.cpp runtime found")
		}
		return nil, err
	}

	if state.PID > 0 {
		if err := signalProcess(state.PID, force); err != nil {
			return nil, err
		}
	}

	waitCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
timedWait:
	for processRunning(state.PID) {
		select {
		case <-waitCtx.Done():
			if force {
				return nil, fmt.Errorf("llama.cpp pid %d did not stop after forced termination", state.PID)
			}
			return nil, fmt.Errorf("llama.cpp pid %d did not stop before timeout", state.PID)
		case <-time.After(100 * time.Millisecond):
			continue timedWait
		}
	}

	if err := os.Remove(m.statePath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("remove llama.cpp state file: %w", err)
	}

	return &Status{
		BaseURL: state.BaseURL,
		Managed: false,
		State:   state,
	}, nil
}

func (m *Manager) LoadState() (*State, error) {
	data, err := os.ReadFile(m.statePath())
	if err != nil {
		return nil, err
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("decode llama.cpp state: %w", err)
	}
	return &state, nil
}

func (m *Manager) statePath() string {
	return filepath.Join(m.dataDir, "llama.cpp.json")
}

func (m *Manager) logPath() string {
	return filepath.Join(m.dataDir, "logs", "llama.cpp.log")
}

func (m *Manager) saveState(state *State) error {
	if err := os.MkdirAll(filepath.Dir(m.statePath()), 0o755); err != nil {
		return fmt.Errorf("create llama.cpp state directory: %w", err)
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("encode llama.cpp state: %w", err)
	}
	if err := os.WriteFile(m.statePath(), data, 0o600); err != nil {
		return fmt.Errorf("write llama.cpp state: %w", err)
	}
	return nil
}

func buildArgs(opts StartOptions) []string {
	args := []string{
		"-m", opts.ModelPath,
		"--host", opts.Host,
		"--port", strconv.Itoa(opts.Port),
	}
	if opts.ContextSize > 0 {
		args = append(args, "-c", strconv.Itoa(opts.ContextSize))
	}
	if opts.GPULayers != 0 {
		args = append(args, "-ngl", strconv.Itoa(opts.GPULayers))
	}
	if opts.Threads > 0 {
		args = append(args, "-t", strconv.Itoa(opts.Threads))
	}
	if opts.Parallel > 0 {
		args = append(args, "-np", strconv.Itoa(opts.Parallel))
	}
	if opts.FlashAttention != nil && *opts.FlashAttention {
		args = append(args, "-fa", "on")
	}
	if opts.NoMMap != nil && *opts.NoMMap {
		args = append(args, "--no-mmap")
	}
	return append(args, opts.Args...)
}

func resolveCommand(command string) (string, error) {
	candidates := []string{strings.TrimSpace(command)}
	if candidates[0] == "" {
		candidates = []string{"llama-server", "llama.cpp/server", "server"}
	}
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		path, err := exec.LookPath(candidate)
		if err == nil {
			return path, nil
		}
	}
	if strings.TrimSpace(command) != "" {
		return "", fmt.Errorf("unable to find llama.cpp command %q in PATH", command)
	}
	return "", fmt.Errorf("unable to find llama.cpp server binary in PATH; tried llama-server, llama.cpp/server, and server")
}

func mergeEnv(base []string, overrides map[string]string) []string {
	if len(overrides) == 0 {
		return base
	}
	merged := make(map[string]string, len(base)+len(overrides))
	for _, item := range base {
		key, value, ok := strings.Cut(item, "=")
		if !ok {
			continue
		}
		merged[key] = value
	}
	for key, value := range overrides {
		merged[key] = value
	}
	out := make([]string, 0, len(merged))
	for key, value := range merged {
		out = append(out, key+"="+value)
	}
	return out
}

func (o StartOptions) withDefaults() StartOptions {
	o.Host = strings.TrimSpace(o.Host)
	if o.Host == "" {
		o.Host = "127.0.0.1"
	}
	if o.Port == 0 {
		o.Port = 8080
	}
	o.BaseURL = NormalizeBaseURL(o.BaseURL, o.Host, o.Port)
	if o.HealthcheckTimeout <= 0 {
		o.HealthcheckTimeout = 20 * time.Second
	}
	o.WorkingDir = strings.TrimSpace(o.WorkingDir)
	return o
}

// StartWithModel starts a llama.cpp server with a model from the registry.
func (m *Manager) StartWithModel(ctx context.Context, entry *registry.ModelEntry) (*Status, error) {
	if entry == nil {
		return nil, fmt.Errorf("model entry is nil")
	}
	if entry.Path == "" {
		return nil, fmt.Errorf("model entry path is empty")
	}
	if _, err := os.Stat(entry.Path); err != nil {
		return nil, fmt.Errorf("model file not accessible: %w", err)
	}
	// Compute GPU config
	gpuConfig := m.GetGPUConfig(entry.GetFileSizeGB())
	// Build start options
	opts := StartOptions{
		ModelPath: entry.Path,
		// Use default host/port
		GPULayers: gpuConfig.RecommendedLayers,
	}
	// Optionally set context size from metadata
	if entry.Metadata != nil && entry.Metadata.ContextLength > 0 {
		opts.ContextSize = int(entry.Metadata.ContextLength)
	}
	return m.Start(ctx, opts)
}

// GetGPUConfig returns optimal GPU configuration for a model of given size in GB.
func (m *Manager) GetGPUConfig(modelSizeGB float64) GPUConfig {
	sysInfo, err := gpu.DetectSystem()
	if err != nil {
		// If detection fails, return empty config
		return GPUConfig{
			UseGPU: false,
		}
	}
	// Find best GPU
	bestGPU := gpu.GetBestGPU(sysInfo.GPUs)
	if bestGPU == nil {
		return GPUConfig{
			UseGPU: false,
		}
	}
	// Calculate recommended layers
	layers := gpu.GetRecommendedGPULayers(*bestGPU, modelSizeGB)
	return GPUConfig{
		GPUInfo:            *bestGPU,
		RecommendedLayers:  layers,
		UseGPU:             layers != 0,
		AvailableMemoryMB:  bestGPU.MemoryMB,
		EstimatedModelSize: modelSizeGB,
	}
}

// HotSwap attempts to swap the model running on the server without restart.
// This requires the llama.cpp server to support model reloading via HTTP.
func (m *Manager) HotSwap(modelPath string) error {
	state, err := m.LoadState()
	if err != nil {
		return err
	}
	if !processRunning(state.PID) {
		return fmt.Errorf("llama.cpp server not running")
	}
	// Verify model file exists
	if _, err := os.Stat(modelPath); err != nil {
		return fmt.Errorf("model file not accessible: %w", err)
	}
	// Send POST request to reload model
	baseURL := strings.TrimRight(state.BaseURL, "/")
	// Assume endpoint /api/model (common in llama.cpp server)
	url := baseURL + "/api/model"
	body := strings.NewReader(fmt.Sprintf(`{"model":%q}`, modelPath))
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url, body)
	if err != nil {
		return fmt.Errorf("create hot-swap request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("send hot-swap request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("hot-swap failed with status %s", resp.Status)
	}
	// Update state's model path
	state.ModelPath = modelPath
	if err := m.saveState(state); err != nil {
		// Log but don't fail
		fmt.Fprintf(os.Stderr, "Warning: failed to update state after hot-swap: %v\n", err)
	}
	return nil
}

// GetStats returns statistics about the managed llama.cpp server.
func (m *Manager) GetStats() (*Stats, error) {
	state, err := m.LoadState()
	if err != nil {
		return nil, err
	}
	status, err := m.Status(context.Background(), state.BaseURL)
	if err != nil {
		return nil, err
	}
	stats := &Stats{
		Managed:   status.Managed,
		Reachable: status.Reachable,
		ModelPath: state.ModelPath,
	}
	if !status.Reachable {
		return stats, nil
	}
	// Uptime from state start time
	if !state.StartedAt.IsZero() {
		stats.Uptime = time.Since(state.StartedAt)
	}
	// Try to fetch stats from server (if endpoint exists)
	statsURL := strings.TrimRight(state.BaseURL, "/") + "/stats"
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, statsURL, nil)
	if err == nil {
		client := &http.Client{Timeout: 2 * time.Second}
		resp, err := client.Do(req)
		if err == nil {
			defer resp.Body.Close()
			var payload struct {
				Requests     int64   `json:"requests"`
				TokensPerSec float64 `json:"tokens_per_sec"`
				TotalTokens  int64   `json:"total_tokens"`
			}
			if json.NewDecoder(resp.Body).Decode(&payload) == nil {
				stats.Requests = payload.Requests
				stats.TokensPerSec = payload.TokensPerSec
				stats.TotalTokens = payload.TotalTokens
			}
		}
	}
	return stats, nil
}

// HealthCheck returns detailed health information about the managed server.
func (m *Manager) HealthCheck() (*HealthStatus, error) {
	state, err := m.LoadState()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	var status *Status
	if state != nil {
		status, err = m.Status(context.Background(), state.BaseURL)
		if err != nil {
			return nil, err
		}
	} else {
		// No managed server
		status = &Status{
			Managed: false,
		}
	}
	health := &HealthStatus{
		Status: status,
	}
	// System info
	sysInfo, err := gpu.DetectSystem()
	if err == nil {
		health.SystemInfo = sysInfo
	}
	// GPU config for current model if available
	if state != nil && state.ModelPath != "" {
		// We need model size; could parse again but skip for now
		health.GPUConfig = nil
	}
	// Uptime
	if state != nil && !state.StartedAt.IsZero() {
		health.Uptime = time.Since(state.StartedAt)
	}
	return health, nil
}
