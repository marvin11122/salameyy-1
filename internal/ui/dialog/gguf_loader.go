// Package dialog provides GGUF model loader dialog functionality.
package dialog

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/salamey/salamey/internal/gguf"
	"github.com/salamey/salamey/internal/gguf/gpu"
	"github.com/salamey/salamey/internal/gguf/registry"
	"github.com/salamey/salamey/internal/llamacpp"
	"github.com/salamey/salamey/internal/ui/common"
)

const GGUFLoaderID = "gguf_loader"

// ActionGGUFModelSelected is sent when a model is selected.
type ActionGGUFModelSelected struct {
	Model *registry.ModelEntry
}

// ActionGGUFDownloadRequest is sent when a download is requested.
type ActionGGUFDownloadRequest struct {
	ModelID string
}

// DownloadProgressData holds download progress information for the UI.
type DownloadProgressData struct {
	ModelID    string
	Filename   string
	TotalBytes int64
	Downloaded int64
	Speed      float64
	Status     string
}

// ActionGGUFServerStarted is sent when the server starts.
type ActionGGUFServerStarted struct {
	BaseURL   string
	ModelPath string
}

// ActionGGUFServerStopped is sent when the server stops.
type ActionGGUFServerStopped struct{}

// GGUFLoaderState represents the current state of the loader.
type GGUFLoaderState int

const (
	StateModelList GGUFLoaderState = iota
	StateDownloadPrompt
	StateDownloadSelect
	StateDownloading
	StateServerControl
)

// GGUFLoaderDialog is a dialog for browsing and loading GGUF models.
type GGUFLoaderDialog struct {
	com         *common.Common
	id          string
	width       int
	height      int
	modelsDir   string
	registry    *registry.Registry
	downloader  *gguf.Downloader
	llamaMgr    *llamacpp.Manager
	systemInfo  *gpu.SystemInfo
	models      []*registry.ModelEntry
	selectedIdx int
	filter      string
	showSystem  bool
	isLoading   bool
	loadingMsg  string

	downloadMsgCh chan tea.Msg

	// State
	state GGUFLoaderState

	// HuggingFace download
	downloadInput    string
	downloadFiles    []gguf.HFFile
	downloadFileIdx  int
	downloadProgress float64
	downloadStatus   string
	downloadCancel   context.CancelFunc
	downloadModelID  string
	downloadRevision string

	// Server controls
	serverStatus  *llamacpp.Status
	serverRunning bool
	serverLogs    []string
	maxServerLogs int
	gpuLayers     int
	maxGPULayers  int
	memoryUsage   float64
	memoryTotal   float64
}

// NewGGUFLoader creates a new GGUF model loader dialog.
func NewGGUFLoader(com *common.Common) *GGUFLoaderDialog {
	baseDataDir := com.Config().Options.DataDirectory
	modelsDir := filepath.Join(baseDataDir, "models")
	d := &GGUFLoaderDialog{
		com:           com,
		id:            GGUFLoaderID,
		width:         70,
		height:        35,
		modelsDir:     modelsDir,
		registry:      registry.NewRegistry(modelsDir),
		downloader:    gguf.NewDownloader(baseDataDir),
		llamaMgr:      llamacpp.NewManager(baseDataDir),
		maxServerLogs: 10,
		gpuLayers:     0,
		maxGPULayers:  999,
	}

	// Load existing registry (fast: reads JSON).
	_ = d.registry.Load()

	// Detect system info.
	if info, err := gpu.DetectSystem(); err == nil {
		d.systemInfo = info
		d.memoryTotal = float64(info.TotalRAMMB) / 1024.0
		d.memoryUsage = 1.0 - (float64(info.FreeRAMMB) / float64(info.TotalRAMMB))
		if len(info.GPUs) > 0 {
			bestGPU := gpu.GetBestGPU(info.GPUs)
			if bestGPU != nil {
				d.maxGPULayers = 999
			}
		}
	}

	// Seed the list from whatever the registry already knows.
	d.loadModels()

	// Check server status.
	d.checkServerStatus()

	return d
}

// ID returns the dialog ID.
func (d *GGUFLoaderDialog) ID() string {
	return d.id
}

// Init returns the command to run when the dialog opens (async discovery).
func (d *GGUFLoaderDialog) Init() tea.Cmd {
	d.isLoading = true
	d.loadingMsg = "Discovering models..."
	return d.discoverModelsCmd()
}

// SetWidth sets the dialog width.
func (d *GGUFLoaderDialog) SetWidth(width int) {
	d.width = min(width, 90)
}

// SetHeight sets the dialog height.
func (d *GGUFLoaderDialog) SetHeight(height int) {
	d.height = min(height, 45)
}

// loadModels loads models from the registry.
func (d *GGUFLoaderDialog) loadModels() {
	d.models = d.registry.ListModels()
}

// checkServerStatus checks if the llama.cpp server is running.
func (d *GGUFLoaderDialog) checkServerStatus() {
	ctx := context.Background()
	status, err := d.llamaMgr.Status(ctx, "")
	if err == nil {
		d.serverStatus = status
		d.serverRunning = status.Reachable
	}
}

// handleServerStartMsg handles the server start result.
type handleServerStartMsg struct {
	status *llamacpp.Status
	err    error
}

// handleServerStopMsg handles the server stop result.
type handleServerStopMsg struct {
	status *llamacpp.Status
	err    error
}

// handleDownloadProgressMsg handles download progress updates.
type handleDownloadProgressMsg struct {
	downloaded int64
	total      int64
}

// handleDownloadCompleteMsg handles download completion.
type handleDownloadCompleteMsg struct {
	result *gguf.DownloadResult
	err    error
}

type handleDownloadFilesMsg struct {
	modelID   string
	revision  string
	files     []gguf.HFFile
	err       error
	hasToken  bool
	tokenHint string
}

type handleDiscoverCompleteMsg struct {
	err error
}

// Update handles bubbletea messages.
func (d *GGUFLoaderDialog) Update(msg tea.Msg) tea.Msg {
	switch msg := msg.(type) {
	case handleServerStartMsg:
		d.isLoading = false
		if msg.err != nil {
			d.addServerLog(fmt.Sprintf("Error: %v", msg.err))
		} else {
			d.serverStatus = msg.status
			d.serverRunning = msg.status != nil && msg.status.Reachable
			if d.serverRunning {
				d.addServerLog("Server started successfully")
				// Notify main UI to refresh providers so it picks up this server.
				return ActionGGUFServerStarted{BaseURL: msg.status.BaseURL, ModelPath: msg.status.State.ModelPath}
			}
		}
		return nil

	case handleServerStopMsg:
		d.isLoading = false
		if msg.err != nil {
			d.addServerLog(fmt.Sprintf("Error stopping: %v", msg.err))
		} else {
			d.serverRunning = false
			d.addServerLog("Server stopped")
		}
		return nil

	case handleDownloadProgressMsg:
		if msg.total > 0 {
			d.downloadProgress = float64(msg.downloaded) / float64(msg.total) * 100
		}
		d.downloadStatus = fmt.Sprintf("%.1f%% (%s/%s)",
			d.downloadProgress,
			gpu.FormatMemory(msg.downloaded/(1024*1024)),
			gpu.FormatMemory(msg.total/(1024*1024)))
		return ActionCmd{Cmd: d.listenDownloadMsgCmd()}

	case handleDownloadFilesMsg:
		d.isLoading = false
		if msg.err != nil {
			d.state = StateDownloadPrompt
			d.downloadStatus = fmt.Sprintf("Fetch failed: %v", msg.err)
			if !msg.hasToken && msg.tokenHint != "" {
				d.downloadStatus += " (" + msg.tokenHint + ")"
			}
			return nil
		}
		d.downloadModelID = msg.modelID
		d.downloadRevision = msg.revision
		d.downloadFiles = msg.files
		sort.Slice(d.downloadFiles, func(i, j int) bool {
			return d.downloadFiles[i].Filename < d.downloadFiles[j].Filename
		})
		d.downloadFileIdx = 0
		if len(d.downloadFiles) == 1 {
			d.state = StateDownloading
			return ActionCmd{Cmd: d.startSelectedDownloadCmd()}
		}
		d.state = StateDownloadSelect
		d.downloadStatus = fmt.Sprintf("Found %d GGUF files", len(d.downloadFiles))
		return nil

	case handleDownloadCompleteMsg:
		d.isLoading = false
		d.state = StateModelList
		d.downloadMsgCh = nil
		if d.downloadCancel != nil {
			d.downloadCancel()
			d.downloadCancel = nil
		}
		if msg.err != nil {
			if errors.Is(msg.err, context.Canceled) {
				d.downloadStatus = "Download cancelled"
			} else {
				d.downloadStatus = fmt.Sprintf("Download failed: %v", msg.err)
			}
		} else if msg.result != nil {
			d.downloadStatus = "Download complete!"
			d.loadModels()
		}
		return nil

	case handleDiscoverCompleteMsg:
		d.isLoading = false
		if msg.err != nil {
			d.loadingMsg = fmt.Sprintf("Discovery failed: %v", msg.err)
			return nil
		}
		d.loadingMsg = "Discovery complete"
		d.loadModels()
		return nil

	case tea.KeyPressMsg:
		return d.handleKeyPress(msg)
	}

	return nil
}

func (d *GGUFLoaderDialog) handleKeyPress(msg tea.KeyPressMsg) tea.Msg {
	if d.isLoading {
		return nil
	}

	switch d.state {
	case StateModelList:
		return d.handleModelListKey(msg)
	case StateDownloadPrompt:
		return d.handleDownloadPromptKey(msg)
	case StateDownloadSelect:
		return d.handleDownloadSelectKey(msg)
	case StateDownloading:
		return d.handleDownloadingKey(msg)
	case StateServerControl:
		return d.handleServerControlKey(msg)
	}

	return nil
}

func (d *GGUFLoaderDialog) handleModelListKey(msg tea.KeyPressMsg) tea.Msg {
	switch msg.String() {
	case "esc":
		return ActionClose{}
	case "enter":
		if len(d.models) > 0 && d.selectedIdx < len(d.models) {
			model := d.models[d.selectedIdx]
			d.state = StateServerControl
			d.checkServerStatus()
			if !d.serverRunning {
				return ActionCmd{Cmd: d.startServerCmd(model)}
			}
			d.addServerLog(fmt.Sprintf("Server already running; selected %s", model.GetDisplayName()))
			return nil
		}
	case "up", "ctrl+k":
		if d.selectedIdx > 0 {
			d.selectedIdx--
		}
	case "down", "ctrl+j":
		if d.selectedIdx < len(d.models)-1 {
			d.selectedIdx++
		}
	case "s":
		d.showSystem = !d.showSystem
	case "d":
		d.isLoading = true
		d.loadingMsg = "Discovering models..."
		return ActionCmd{Cmd: d.discoverModelsCmd()}
	case "h":
		// Download from HuggingFace
		d.state = StateDownloadPrompt
		d.downloadInput = ""
	case "t":
		// Toggle to server control view
		d.state = StateServerControl
		d.checkServerStatus()
	case "+":
		// Increase GPU layers
		if d.gpuLayers < d.maxGPULayers {
			d.gpuLayers++
		}
	case "-":
		// Decrease GPU layers
		if d.gpuLayers > 0 {
			d.gpuLayers--
		}
	}
	return nil
}

func (d *GGUFLoaderDialog) handleDownloadPromptKey(msg tea.KeyPressMsg) tea.Msg {
	switch msg.String() {
	case "esc":
		d.state = StateModelList
		return nil
	case "enter":
		if d.downloadInput != "" {
			d.isLoading = true
			d.downloadProgress = 0
			d.downloadStatus = "Fetching file list..."
			d.downloadFiles = nil
			d.downloadFileIdx = 0
			return ActionCmd{Cmd: d.fetchDownloadFilesCmd()}
		}
	case "backspace":
		if len(d.downloadInput) > 0 {
			d.downloadInput = d.downloadInput[:len(d.downloadInput)-1]
		}
	default:
		if len(msg.String()) == 1 {
			d.downloadInput += msg.String()
		}
	}
	return nil
}

func (d *GGUFLoaderDialog) handleDownloadSelectKey(msg tea.KeyPressMsg) tea.Msg {
	switch msg.String() {
	case "esc", "b":
		d.state = StateDownloadPrompt
		return nil
	case "enter":
		d.state = StateDownloading
		return ActionCmd{Cmd: d.startSelectedDownloadCmd()}
	case "up", "ctrl+k":
		if d.downloadFileIdx > 0 {
			d.downloadFileIdx--
		}
	case "down", "ctrl+j":
		if d.downloadFileIdx < len(d.downloadFiles)-1 {
			d.downloadFileIdx++
		}
	}
	return nil
}

func (d *GGUFLoaderDialog) handleDownloadingKey(msg tea.KeyPressMsg) tea.Msg {
	switch msg.String() {
	case "esc":
		if d.downloadCancel != nil {
			d.downloadStatus = "Canceling..."
			d.downloadCancel()
		}
	}
	return nil
}

func (d *GGUFLoaderDialog) handleServerControlKey(msg tea.KeyPressMsg) tea.Msg {
	switch msg.String() {
	case "esc", "b":
		d.state = StateModelList
		return nil
	case "enter", " ":
		if d.serverRunning {
			return ActionCmd{Cmd: d.stopServerCmd()}
		}
		if len(d.models) > 0 && d.selectedIdx < len(d.models) {
			return ActionCmd{Cmd: d.startServerCmd(d.models[d.selectedIdx])}
		}
	case "up", "ctrl+k":
		if d.selectedIdx > 0 {
			d.selectedIdx--
		}
	case "down", "ctrl+j":
		if d.selectedIdx < len(d.models)-1 {
			d.selectedIdx++
		}
	case "+":
		d.gpuLayers = min(d.gpuLayers+10, d.maxGPULayers)
	case "-":
		d.gpuLayers = max(d.gpuLayers-10, 0)
	case "r":
		d.refreshServerLogs()
	}
	return nil
}

func (d *GGUFLoaderDialog) fetchDownloadFilesCmd() tea.Cmd {
	modelID, revision := parseHFModelInput(d.downloadInput)
	if modelID == "" {
		return nil
	}

	token := strings.TrimSpace(os.Getenv("HF_TOKEN"))
	hasToken := token != ""

	return func() tea.Msg {
		ctx := context.Background()
		opts := []gguf.RequestOption{}
		if token != "" {
			opts = append(opts, gguf.WithToken(token))
		}
		files, err := d.downloader.GetGGUFFiles(ctx, modelID, opts...)
		if err != nil {
			hint := ""
			if !hasToken {
				hint = "set HF_TOKEN for private models"
			}
			return handleDownloadFilesMsg{modelID: modelID, revision: revision, err: err, hasToken: hasToken, tokenHint: hint}
		}
		if len(files) == 0 {
			return handleDownloadFilesMsg{modelID: modelID, revision: revision, err: fmt.Errorf("no GGUF files found in %s", modelID), hasToken: hasToken}
		}
		return handleDownloadFilesMsg{modelID: modelID, revision: revision, files: files, hasToken: hasToken}
	}
}

func (d *GGUFLoaderDialog) startSelectedDownloadCmd() tea.Cmd {
	if len(d.downloadFiles) == 0 {
		return nil
	}
	if d.downloadFileIdx < 0 || d.downloadFileIdx >= len(d.downloadFiles) {
		d.downloadFileIdx = 0
	}
	modelID := strings.TrimSpace(d.downloadModelID)
	file := d.downloadFiles[d.downloadFileIdx]
	if modelID == "" || strings.TrimSpace(file.Filename) == "" {
		return nil
	}

	if d.downloadCancel != nil {
		d.downloadCancel()
		d.downloadCancel = nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.downloadCancel = cancel

	token := strings.TrimSpace(os.Getenv("HF_TOKEN"))

	d.downloadMsgCh = make(chan tea.Msg, 32)
	ch := d.downloadMsgCh
	go func() {
		defer close(ch)
		var lastUpdate time.Time
		progress := func(downloaded, total int64, speed float64) {
			now := time.Now()
			if now.Sub(lastUpdate) < 150*time.Millisecond && downloaded != total {
				return
			}
			lastUpdate = now
			select {
			case ch <- handleDownloadProgressMsg{downloaded: downloaded, total: total}:
			default:
			}
		}

		opts := gguf.DownloadOptions{
			ModelID:   modelID,
			Filename:  file.Filename,
			Revision:  strings.TrimSpace(d.downloadRevision),
			Resume:    true,
			Token:     token,
			OutputDir: "",
		}
		result, err := d.downloader.Download(ctx, opts, progress)
		if err == nil && result != nil {
			if _, addErr := d.registry.AddModel(result.FilePath); addErr != nil {
				err = addErr
				result = nil
			} else {
				_ = d.registry.Save()
			}
		}
		ch <- handleDownloadCompleteMsg{result: result, err: err}
	}()

	d.isLoading = true
	d.downloadProgress = 0
	d.downloadStatus = "Downloading... (esc to cancel)"
	return d.listenDownloadMsgCmd()
}

func (d *GGUFLoaderDialog) listenDownloadMsgCmd() tea.Cmd {
	ch := d.downloadMsgCh
	if ch == nil {
		return nil
	}
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return nil
		}
		return msg
	}
}

func (d *GGUFLoaderDialog) startServerCmd(model *registry.ModelEntry) tea.Cmd {
	if model == nil || model.Path == "" {
		return nil
	}

	d.isLoading = true
	d.addServerLog(fmt.Sprintf("Starting server with %s...", model.GetDisplayName()))

	return func() tea.Msg {
		ctx := context.Background()
		opts := d.llamaStartOptions(model)
		status, err := d.llamaMgr.Start(ctx, opts)
		return handleServerStartMsg{status: status, err: err}
	}
}

func (d *GGUFLoaderDialog) stopServerCmd() tea.Cmd {
	d.isLoading = true
	d.addServerLog("Stopping server...")

	return func() tea.Msg {
		ctx := context.Background()
		status, err := d.llamaMgr.Stop(ctx, false)
		return handleServerStopMsg{status: status, err: err}
	}
}

func (d *GGUFLoaderDialog) llamaStartOptions(model *registry.ModelEntry) llamacpp.StartOptions {
	opts := llamacpp.StartOptions{ModelPath: model.Path, GPULayers: d.gpuLayers}

	cfg := d.com.Config()
	if cfg == nil || cfg.Options == nil || cfg.Options.LlamaCPP == nil {
		return opts
	}

	ll := cfg.Options.LlamaCPP
	opts.Command = ll.Command
	opts.Args = append([]string{}, ll.Args...)
	opts.Env = ll.Env
	opts.BaseURL = ll.BaseURL
	opts.Host = ll.Host
	opts.Port = ll.Port
	opts.WorkingDir = ll.WorkingDir
	opts.ContextSize = ll.ContextSize
	if ll.FlashAttention != nil {
		v := *ll.FlashAttention
		opts.FlashAttention = &v
	}
	if ll.NoMMap != nil {
		v := *ll.NoMMap
		opts.NoMMap = &v
	}
	if opts.GPULayers == 0 {
		opts.GPULayers = ll.GPULayers
	}
	if ll.Threads > 0 {
		opts.Threads = ll.Threads
	}
	if ll.Parallel > 0 {
		opts.Parallel = ll.Parallel
	}
	return opts
}

func (d *GGUFLoaderDialog) discoverModelsCmd() tea.Cmd {
	// Hardcoded scan path + configurable override.
	scanDirs := []string{"/mnt/ssd/gguf"}
	if extra := strings.TrimSpace(os.Getenv("SALAMEY_GGUF_DIR")); extra != "" {
		scanDirs = append(scanDirs, extra)
	}

	modelsDir := d.modelsDir
	home, _ := os.UserHomeDir()
	candidates := append(scanDirs, modelsDir)
	if home != "" {
		candidates = append(candidates, filepath.Join(home, "models"), filepath.Join(home, "Downloads"))
	}

	paths := make([]string, 0, len(candidates))
	seen := map[string]bool{}
	for _, p := range candidates {
		p = strings.TrimSpace(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		if _, err := os.Stat(p); err == nil {
			paths = append(paths, p)
		}
	}

	return func() tea.Msg {
		_, err := d.registry.Discover(paths...)
		if err == nil {
			_ = d.registry.Save()
		}
		return handleDiscoverCompleteMsg{err: err}
	}
}

func (d *GGUFLoaderDialog) addServerLog(msg string) {
	timestamp := time.Now().Format("15:04:05")
	logLine := fmt.Sprintf("[%s] %s", timestamp, msg)
	d.serverLogs = append(d.serverLogs, logLine)
	if len(d.serverLogs) > d.maxServerLogs {
		d.serverLogs = d.serverLogs[len(d.serverLogs)-d.maxServerLogs:]
	}
}

func (d *GGUFLoaderDialog) refreshServerLogs() {
	// In a real implementation, this would read from the log file
	d.addServerLog("Logs refreshed")
}

// View renders the dialog.
func (d *GGUFLoaderDialog) View() string {
	t := d.com.Styles

	var b strings.Builder

	// Title
	title := t.Dialog.Title.Render("GGUF Model Loader")
	b.WriteString(title)
	b.WriteString("\n\n")

	switch d.state {
	case StateModelList:
		b.WriteString(d.renderModelListView())
	case StateDownloadPrompt:
		b.WriteString(d.renderDownloadPromptView())
	case StateDownloadSelect:
		b.WriteString(d.renderDownloadSelectView())
	case StateDownloading:
		b.WriteString(d.renderDownloadingView())
	case StateServerControl:
		b.WriteString(d.renderServerControlView())
	}

	// Help
	b.WriteString("\n\n")
	b.WriteString(d.renderHelp())

	content := t.Dialog.View.Render(b.String())
	return content
}

func (d *GGUFLoaderDialog) renderModelListView() string {
	t := d.com.Styles
	var b strings.Builder

	// System info toggle
	if d.showSystem && d.systemInfo != nil {
		b.WriteString(d.renderSystemInfo())
		b.WriteString("\n\n")
	}

	// Memory usage gauge
	b.WriteString(d.renderMemoryGauge())
	b.WriteString("\n\n")

	// Model list header with server status
	header := fmt.Sprintf("Models (%d)", len(d.models))
	if d.serverRunning {
		header += "  " + t.Dialog.PrimaryText.Render("[Server Running]")
	}
	b.WriteString(header)
	b.WriteString("\n")

	if len(d.models) == 0 {
		b.WriteString(t.Dialog.SecondaryText.Render("No models found."))
		b.WriteString("\n")
		b.WriteString(t.Dialog.SecondaryText.Render("Press 'h' to download from HuggingFace."))
	} else {
		b.WriteString(d.renderModelList())
	}

	return b.String()
}

func (d *GGUFLoaderDialog) renderDownloadPromptView() string {
	t := d.com.Styles
	var b strings.Builder

	b.WriteString(t.Dialog.PrimaryText.Render("Download from HuggingFace"))
	b.WriteString("\n\n")
	b.WriteString("Enter model ID (e.g., bartowski/Phi-3.5-mini-instruct-GGUF)\n")
	b.WriteString("Optional revision: append @main/@<tag>/@<commit>\n\n")
	b.WriteString("> " + d.downloadInput + "█")
	b.WriteString("\n\n")
	if strings.TrimSpace(d.downloadStatus) != "" {
		b.WriteString(t.Dialog.SecondaryText.Render(d.downloadStatus))
		b.WriteString("\n")
	}
	b.WriteString(t.Dialog.SecondaryText.Render("Press Enter to continue, Esc to cancel"))

	return b.String()
}

func (d *GGUFLoaderDialog) renderDownloadSelectView() string {
	t := d.com.Styles
	var b strings.Builder

	b.WriteString(t.Dialog.PrimaryText.Render("Select GGUF File"))
	b.WriteString("\n\n")
	b.WriteString(fmt.Sprintf("Model: %s", d.downloadModelID))
	if strings.TrimSpace(d.downloadRevision) != "" {
		b.WriteString(fmt.Sprintf(" @ %s", d.downloadRevision))
	}
	b.WriteString("\n\n")

	if len(d.downloadFiles) == 0 {
		b.WriteString(t.Dialog.SecondaryText.Render("No files found"))
		return b.String()
	}

	maxVisible := max(3, d.height-16)
	startIdx := 0
	if d.downloadFileIdx >= maxVisible {
		startIdx = d.downloadFileIdx - maxVisible + 1
	}
	endIdx := min(startIdx+maxVisible, len(d.downloadFiles))

	for i := startIdx; i < endIdx; i++ {
		f := d.downloadFiles[i]
		prefix := "  "
		style := t.Dialog.NormalItem
		if i == d.downloadFileIdx {
			prefix = "> "
			style = t.Dialog.SelectedItem
		}
		line := prefix + f.Filename
		if f.Size > 0 {
			line += "  " + formatBytes(f.Size)
		}
		b.WriteString(style.Width(d.width - 4).Render(line))
		if i < endIdx-1 {
			b.WriteString("\n")
		}
	}

	return b.String()
}

func (d *GGUFLoaderDialog) renderDownloadingView() string {
	t := d.com.Styles
	var b strings.Builder

	b.WriteString(t.Dialog.PrimaryText.Render("Downloading..."))
	b.WriteString("\n\n")
	modelLine := d.downloadModelID
	if strings.TrimSpace(d.downloadRevision) != "" {
		modelLine += " @ " + strings.TrimSpace(d.downloadRevision)
	}
	b.WriteString(fmt.Sprintf("Model: %s\n", modelLine))
	if len(d.downloadFiles) > 0 && d.downloadFileIdx >= 0 && d.downloadFileIdx < len(d.downloadFiles) {
		b.WriteString(fmt.Sprintf("File: %s\n", d.downloadFiles[d.downloadFileIdx].Filename))
	}
	b.WriteString(fmt.Sprintf("Status: %s\n", d.downloadStatus))
	b.WriteString("\n")

	// Progress bar
	progressWidth := 40
	filled := int(d.downloadProgress / 100 * float64(progressWidth))
	if filled > progressWidth {
		filled = progressWidth
	}

	bar := strings.Repeat("█", filled) + strings.Repeat("░", progressWidth-filled)
	b.WriteString(fmt.Sprintf("[%s] %.1f%%\n", bar, d.downloadProgress))

	return b.String()
}

func (d *GGUFLoaderDialog) renderServerControlView() string {
	t := d.com.Styles
	var b strings.Builder

	// Server status
	b.WriteString(t.Dialog.PrimaryText.Render("llama.cpp Server Control"))
	b.WriteString("\n\n")

	statusStr := t.Dialog.TitleError.Render("Stopped")
	if d.serverRunning {
		statusStr = t.Dialog.PrimaryText.Render("Running")
	}
	b.WriteString(fmt.Sprintf("Status: %s\n", statusStr))

	if d.serverStatus != nil && d.serverStatus.BaseURL != "" {
		b.WriteString(fmt.Sprintf("URL: %s\n", d.serverStatus.BaseURL))
	}

	b.WriteString("\n")

	// GPU layers slider
	b.WriteString(d.renderGPULayerSlider())
	b.WriteString("\n")

	// Memory usage
	b.WriteString(d.renderMemoryGauge())
	b.WriteString("\n\n")

	// Server logs
	b.WriteString("Server Logs:\n")
	b.WriteString(d.renderServerLogs())
	b.WriteString("\n")

	// Model selection for starting server
	if !d.serverRunning {
		b.WriteString("\nSelect model to start server:\n")
		maxVisible := 3
		startIdx := max(0, d.selectedIdx-1)
		endIdx := min(startIdx+maxVisible, len(d.models))
		for i := startIdx; i < endIdx; i++ {
			model := d.models[i]
			isSelected := i == d.selectedIdx
			prefix := "  "
			if isSelected {
				prefix = "> "
			}
			name := model.GetDisplayName()
			if len(name) > 40 {
				name = name[:37] + "..."
			}
			b.WriteString(fmt.Sprintf("%s%s\n", prefix, name))
		}
	}

	return b.String()
}

func (d *GGUFLoaderDialog) renderGPULayerSlider() string {
	t := d.com.Styles

	label := "GPU Layers:"
	_sliderWidth := 30

	filled := 0
	if d.maxGPULayers > 0 {
		filled = int(float64(d.gpuLayers) / float64(d.maxGPULayers) * float64(_sliderWidth))
	}

	slider := strings.Repeat("━", filled) + strings.Repeat("─", _sliderWidth-filled)
	slider = t.Dialog.PrimaryText.Render(slider[:filled]) +
		t.Dialog.SecondaryText.Render(slider[filled:])

	return fmt.Sprintf("%s [%s] %d/%d", label, slider, d.gpuLayers, d.maxGPULayers)
}

func (d *GGUFLoaderDialog) renderMemoryGauge() string {
	t := d.com.Styles

	label := "Memory:"
	gaugeWidth := 30

	filled := int(d.memoryUsage * float64(gaugeWidth))
	if filled > gaugeWidth {
		filled = gaugeWidth
	}

	// Color based on usage
	var gauge string
	if d.memoryUsage > 0.9 {
		gauge = t.Dialog.TitleError.Render(strings.Repeat("█", filled)) +
			t.Dialog.SecondaryText.Render(strings.Repeat("░", gaugeWidth-filled))
	} else if d.memoryUsage > 0.7 {
		gauge = t.Dialog.TitleAccent.Render(strings.Repeat("█", filled)) +
			t.Dialog.SecondaryText.Render(strings.Repeat("░", gaugeWidth-filled))
	} else {
		gauge = t.Dialog.PrimaryText.Render(strings.Repeat("█", filled)) +
			t.Dialog.SecondaryText.Render(strings.Repeat("░", gaugeWidth-filled))
	}

	usedMem := d.memoryUsage * d.memoryTotal
	return fmt.Sprintf("%s [%s] %.1f/%.1f GB (%.0f%%)",
		label, gauge, usedMem, d.memoryTotal, d.memoryUsage*100)
}

func (d *GGUFLoaderDialog) renderServerLogs() string {
	t := d.com.Styles

	if len(d.serverLogs) == 0 {
		return t.Dialog.SecondaryText.Render("  No logs yet")
	}

	var b strings.Builder
	for _, log := range d.serverLogs {
		b.WriteString("  " + t.Dialog.SecondaryText.Render(log))
		b.WriteString("\n")
	}
	return b.String()
}

func (d *GGUFLoaderDialog) renderHelp() string {
	t := d.com.Styles

	var helpStr string
	switch d.state {
	case StateModelList:
		helpStr = t.Dialog.Help.ShortKey.Render("↑↓") + " " + t.Dialog.Help.ShortDesc.Render("navigate") + "  " +
			t.Dialog.Help.ShortKey.Render("enter") + " " + t.Dialog.Help.ShortDesc.Render("select") + "  " +
			t.Dialog.Help.ShortKey.Render("h") + " " + t.Dialog.Help.ShortDesc.Render("download") + "  " +
			t.Dialog.Help.ShortKey.Render("t") + " " + t.Dialog.Help.ShortDesc.Render("server") + "  " +
			t.Dialog.Help.ShortKey.Render("s") + " " + t.Dialog.Help.ShortDesc.Render("system") + "  " +
			t.Dialog.Help.ShortKey.Render("+/-") + " " + t.Dialog.Help.ShortDesc.Render("gpu") + "  " +
			t.Dialog.Help.ShortKey.Render("esc") + " " + t.Dialog.Help.ShortDesc.Render("close")
	case StateDownloadPrompt:
		helpStr = t.Dialog.Help.ShortKey.Render("enter") + " " + t.Dialog.Help.ShortDesc.Render("continue") + "  " +
			t.Dialog.Help.ShortKey.Render("esc") + " " + t.Dialog.Help.ShortDesc.Render("cancel")
	case StateDownloadSelect:
		helpStr = t.Dialog.Help.ShortKey.Render("↑↓") + " " + t.Dialog.Help.ShortDesc.Render("choose") + "  " +
			t.Dialog.Help.ShortKey.Render("enter") + " " + t.Dialog.Help.ShortDesc.Render("download") + "  " +
			t.Dialog.Help.ShortKey.Render("b") + " " + t.Dialog.Help.ShortDesc.Render("back")
	case StateDownloading:
		helpStr = t.Dialog.Help.ShortKey.Render("esc") + " " + t.Dialog.Help.ShortDesc.Render("cancel")
	case StateServerControl:
		helpStr = t.Dialog.Help.ShortKey.Render("↑↓") + " " + t.Dialog.Help.ShortDesc.Render("navigate") + "  " +
			t.Dialog.Help.ShortKey.Render("enter") + " " + t.Dialog.Help.ShortDesc.Render("start/stop") + "  " +
			t.Dialog.Help.ShortKey.Render("+/-") + " " + t.Dialog.Help.ShortDesc.Render("gpu layers") + "  " +
			t.Dialog.Help.ShortKey.Render("r") + " " + t.Dialog.Help.ShortDesc.Render("refresh") + "  " +
			t.Dialog.Help.ShortKey.Render("b") + " " + t.Dialog.Help.ShortDesc.Render("back") + "  " +
			t.Dialog.Help.ShortKey.Render("esc") + " " + t.Dialog.Help.ShortDesc.Render("close")
	default:
		helpStr = t.Dialog.Help.ShortKey.Render("esc") + " " + t.Dialog.Help.ShortDesc.Render("close")
	}

	return t.Dialog.HelpView.Render(helpStr)
}

// renderSystemInfo renders the system information section.
func (d *GGUFLoaderDialog) renderSystemInfo() string {
	t := d.com.Styles
	var b strings.Builder

	b.WriteString(t.Dialog.SecondaryText.Render("System Information"))
	b.WriteString("\n")

	info := d.systemInfo
	b.WriteString(fmt.Sprintf("  CPU: %d cores (%s)\n", info.CPUCount, info.CPUModel))
	b.WriteString(fmt.Sprintf("  RAM: %s total, %s free\n",
		gpu.FormatMemory(info.TotalRAMMB),
		gpu.FormatMemory(info.FreeRAMMB)))

	if len(info.GPUs) > 0 {
		b.WriteString("  GPUs:\n")
		for _, g := range info.GPUs {
			b.WriteString(fmt.Sprintf("    [%d] %s - %s\n", g.ID, g.Name, gpu.FormatMemory(g.MemoryMB)))
		}
	}

	return b.String()
}

// renderModelList renders the list of models.
func (d *GGUFLoaderDialog) renderModelList() string {
	var b strings.Builder

	maxVisible := d.height - 12
	startIdx := 0
	if d.selectedIdx >= maxVisible {
		startIdx = d.selectedIdx - maxVisible + 1
	}
	endIdx := min(startIdx+maxVisible, len(d.models))

	for i := startIdx; i < endIdx; i++ {
		model := d.models[i]
		isSelected := i == d.selectedIdx
		view := d.renderModelEntry(model, isSelected)
		b.WriteString(view)
		if i < endIdx-1 {
			b.WriteString("\n")
		}
	}

	return b.String()
}

// renderModelEntry renders a single model entry.
func (d *GGUFLoaderDialog) renderModelEntry(model *registry.ModelEntry, selected bool) string {
	t := d.com.Styles
	width := d.width - 4

	style := t.Dialog.NormalItem
	if selected {
		style = t.Dialog.SelectedItem
	}

	var parts []string

	// Name
	name := model.GetDisplayName()
	if len(name) > 40 {
		name = name[:37] + "..."
	}
	parts = append(parts, name)

	// Parameters
	if params := model.GetParameterCount(); params != "unknown" {
		parts = append(parts, t.Dialog.SecondaryText.Render(params))
	}

	// Context
	if ctx := model.GetContextLength(); ctx > 0 {
		parts = append(parts, t.Dialog.SecondaryText.Render(fmt.Sprintf("ctx:%d", ctx)))
	}

	// Quantization
	if quant := model.GetQuantType(); quant != "unknown" {
		parts = append(parts, t.Dialog.SecondaryText.Render(quant))
	}

	// Size
	sizeGB := model.GetFileSizeGB()
	if sizeGB > 0 {
		parts = append(parts, t.Dialog.SecondaryText.Render(fmt.Sprintf("%.1fGB", sizeGB)))
	}

	// Memory check
	if d.systemInfo != nil && model.Metadata != nil {
		neededGB := model.GetEstimatedMemoryGB()
		canRun, _ := d.systemInfo.CanRunModel(neededGB)
		if canRun {
			parts = append(parts, t.Dialog.PrimaryText.Render("OK"))
		} else {
			parts = append(parts, t.Dialog.TitleError.Render("MEM"))
		}
	}

	view := strings.Join(parts, "  ")
	return style.Width(width).Render(view)
}

// HandleMsg implements the Dialog interface.
func (d *GGUFLoaderDialog) HandleMsg(msg tea.Msg) Action {
	if msg == nil {
		return nil
	}
	return d.Update(msg)
}

// Draw implements the Dialog interface.
func (d *GGUFLoaderDialog) Draw(scr uv.Screen, area uv.Rectangle) *tea.Cursor {
	view := d.View()
	DrawCenter(scr, area, view)
	return nil
}

func parseHFModelInput(input string) (modelID string, revision string) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", ""
	}
	if parts := strings.SplitN(input, "@", 2); len(parts) == 2 {
		return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
	}
	return input, ""
}

func formatBytes(n int64) string {
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)
	switch {
	case n >= gb:
		return fmt.Sprintf("%.1fGB", float64(n)/float64(gb))
	case n >= mb:
		return fmt.Sprintf("%.1fMB", float64(n)/float64(mb))
	case n >= kb:
		return fmt.Sprintf("%.1fKB", float64(n)/float64(kb))
	default:
		return fmt.Sprintf("%dB", n)
	}
}
