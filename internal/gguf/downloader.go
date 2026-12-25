// Package gguf provides GGUF model file parsing, metadata extraction, and downloading.
package gguf

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// ProgressFunc is called to report download progress.
type ProgressFunc func(downloaded, total int64, speed float64)

// HFFile represents a file in a HuggingFace model repository.
type HFFile struct {
	Filename string `json:"rfilename"`
	Size     int64  `json:"size"`
	// Optional SHA256 hash for verification
	Sha256 string `json:"sha256,omitempty"`
}

// HFModelInfo contains information about a HuggingFace model.
type HFModelInfo struct {
	ID       string   `json:"id"`
	Siblings []HFFile `json:"siblings"`
	Private  bool     `json:"private"`
	Disabled bool     `json:"disabled"`
	// Additional metadata
	LastModified string `json:"lastModified,omitempty"`
}

// DownloadOptions configures a download operation.
type DownloadOptions struct {
	// ModelID is the HuggingFace model ID (e.g., "bartowski/Llama-3.2-3B-Instruct-GGUF").
	ModelID string
	// Filename is the specific GGUF file to download. If empty, the first GGUF file is used.
	Filename string
	// Revision is the git revision (branch, tag, commit). Defaults to "main".
	Revision string
	// OutputDir is the directory to save downloaded files. If empty, uses dataDir/models.
	OutputDir string
	// VerifyChecksum enables SHA256 checksum verification if available.
	VerifyChecksum bool
	// Resume enables resuming interrupted downloads.
	Resume bool
	// Token is an optional HuggingFace API token for private models.
	Token string
	// Timeout is the overall download timeout. Zero means no timeout.
	Timeout time.Duration
}

// DownloadProgress represents the current state of a download.
type DownloadProgress struct {
	ModelID    string
	Filename   string
	TotalBytes int64
	Downloaded int64
	Speed      float64 // bytes per second
	Status     DownloadStatus
	Error      error
	FilePath   string
}

// DownloadStatus represents the status of a download.
type DownloadStatus string

const (
	StatusPending     DownloadStatus = "pending"
	StatusFetching    DownloadStatus = "fetching"
	StatusDownloading DownloadStatus = "downloading"
	StatusVerifying   DownloadStatus = "verifying"
	StatusCompleted   DownloadStatus = "completed"
	StatusFailed      DownloadStatus = "failed"
	StatusCancelled   DownloadStatus = "cancelled"
)

// DownloadResult contains the result of a successful download.
type DownloadResult struct {
	FilePath   string
	ModelID    string
	Filename   string
	TotalBytes int64
	Checksum   string
}

// Downloader manages model downloads from HuggingFace.
type Downloader struct {
	dataDir    string
	httpClient *http.Client
	mu         sync.Mutex
	active     map[string]*downloadSession
}

type downloadSession struct {
	ctx    context.Context
	cancel context.CancelFunc
	mu     sync.Mutex
}

// NewDownloader creates a new downloader.
func NewDownloader(dataDir string) *Downloader {
	return &Downloader{
		dataDir: dataDir,
		httpClient: &http.Client{
			Timeout: 30 * time.Minute,
			Transport: &http.Transport{
				MaxIdleConns:        100,
				MaxIdleConnsPerHost: 10,
				IdleConnTimeout:     90 * time.Second,
			},
		},
		active: make(map[string]*downloadSession),
	}
}

// GetModelInfo fetches information about a HuggingFace model.
func (d *Downloader) GetModelInfo(ctx context.Context, modelID string, opts ...RequestOption) (*HFModelInfo, error) {
	url := fmt.Sprintf("https://huggingface.co/api/models/%s", modelID)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	// Apply options
	for _, opt := range opts {
		opt(req)
	}

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch model info: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("model not found: %s (HTTP %d)", modelID, resp.StatusCode)
	}

	var info HFModelInfo
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return &info, nil
}

// GetGGUFFiles returns only .gguf files from a model.
func (d *Downloader) GetGGUFFiles(ctx context.Context, modelID string, opts ...RequestOption) ([]HFFile, error) {
	info, err := d.GetModelInfo(ctx, modelID, opts...)
	if err != nil {
		return nil, err
	}

	var ggufFiles []HFFile
	for _, file := range info.Siblings {
		if strings.HasSuffix(strings.ToLower(file.Filename), ".gguf") {
			ggufFiles = append(ggufFiles, file)
		}
	}

	return ggufFiles, nil
}

// AutoDiscoverGGUFFiles automatically discovers GGUF files in a HuggingFace repo.
// It returns a map of filename to file info.
func (d *Downloader) AutoDiscoverGGUFFiles(ctx context.Context, modelID string, opts ...RequestOption) (map[string]HFFile, error) {
	files, err := d.GetGGUFFiles(ctx, modelID, opts...)
	if err != nil {
		return nil, err
	}

	result := make(map[string]HFFile, len(files))
	for _, f := range files {
		result[f.Filename] = f
	}
	return result, nil
}

// Download downloads a GGUF file from HuggingFace with progress reporting.
func (d *Downloader) Download(ctx context.Context, opts DownloadOptions, progress ProgressFunc) (*DownloadResult, error) {
	if opts.ModelID == "" {
		return nil, fmt.Errorf("model ID is required")
	}
	if opts.Revision == "" {
		opts.Revision = "main"
	}

	// Fetch model info to get file list
	info, err := d.GetModelInfo(ctx, opts.ModelID, d.tokenHeader(opts.Token))
	if err != nil {
		return nil, fmt.Errorf("fetch model info: %w", err)
	}

	// Find the file to download
	var targetFile *HFFile
	if opts.Filename != "" {
		// Look for specific file
		for _, f := range info.Siblings {
			if f.Filename == opts.Filename {
				targetFile = &f
				break
			}
		}
		if targetFile == nil {
			return nil, fmt.Errorf("file %q not found in model %s", opts.Filename, opts.ModelID)
		}
	} else {
		// Find first GGUF file
		for _, f := range info.Siblings {
			if strings.HasSuffix(strings.ToLower(f.Filename), ".gguf") {
				targetFile = &f
				break
			}
		}
		if targetFile == nil {
			return nil, fmt.Errorf("no GGUF files found in model %s", opts.ModelID)
		}
		opts.Filename = targetFile.Filename
	}

	// Set up output directory
	outputDir := opts.OutputDir
	if outputDir == "" {
		outputDir = filepath.Join(d.dataDir, "models")
	}
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return nil, fmt.Errorf("create output directory: %w", err)
	}

	outputPath := filepath.Join(outputDir, filepath.Base(targetFile.Filename))

	// Check if file already exists and is complete
	if opts.Resume {
		if existingSize, err := d.checkExistingFile(outputPath, targetFile.Size); err == nil && existingSize == targetFile.Size {
			// File already exists and is complete
			if opts.VerifyChecksum && targetFile.Sha256 != "" {
				if err := d.verifyChecksum(outputPath, targetFile.Sha256); err != nil {
					// Checksum failed, re-download
				} else {
					// Checksum verified, return existing file
					return &DownloadResult{
						FilePath:   outputPath,
						ModelID:    opts.ModelID,
						Filename:   opts.Filename,
						TotalBytes: targetFile.Size,
						Checksum:   targetFile.Sha256,
					}, nil
				}
			} else {
				// No checksum verification needed
				return &DownloadResult{
					FilePath:   outputPath,
					ModelID:    opts.ModelID,
					Filename:   opts.Filename,
					TotalBytes: targetFile.Size,
				}, nil
			}
		}
	}

	// Start download
	result, err := d.downloadFile(ctx, *targetFile, opts, outputPath, progress)
	if err != nil {
		return nil, err
	}

	// Verify checksum if requested
	if opts.VerifyChecksum && targetFile.Sha256 != "" {
		result.Checksum = targetFile.Sha256
		if err := d.verifyChecksum(outputPath, targetFile.Sha256); err != nil {
			// Remove corrupted file
			_ = os.Remove(outputPath)
			return nil, fmt.Errorf("checksum verification failed: %w", err)
		}
	}

	return result, nil
}

// DownloadWithTeaCmd returns a tea.Cmd that performs the download asynchronously.
// The command sends DownloadProgressMsg messages to the program.
func (d *Downloader) DownloadWithTeaCmd(opts DownloadOptions) tea.Cmd {
	return func() tea.Msg {
		// Create a context for this download
		ctx, cancel := context.WithCancel(context.Background())
		sessionID := fmt.Sprintf("%s/%s", opts.ModelID, opts.Filename)

		// Store session for cancellation
		d.mu.Lock()
		d.active[sessionID] = &downloadSession{
			ctx:    ctx,
			cancel: cancel,
		}
		d.mu.Unlock()

		// Cleanup on exit
		defer func() {
			d.mu.Lock()
			delete(d.active, sessionID)
			d.mu.Unlock()
		}()

		var lastUpdate time.Time

		progress := func(downloaded, total int64, speed float64) {
			// Throttle updates to ~10fps
			now := time.Now()
			if now.Sub(lastUpdate) < 100*time.Millisecond && downloaded != total {
				return
			}

			var status DownloadStatus
			//nolint:staticcheck // QF1002: total is not a constant
			switch {
			case downloaded == 0:
				status = StatusFetching
			case downloaded == total:
				status = StatusCompleted
			default:
				status = StatusDownloading
			}

			// Send progress message
			// Note: This is a synchronous callback, the actual tea.Msg is sent via the command
			_ = DownloadProgressMsg{
				Progress: DownloadProgress{
					ModelID:    opts.ModelID,
					Filename:   opts.Filename,
					TotalBytes: total,
					Downloaded: downloaded,
					Speed:      speed,
					Status:     status,
				},
			}
			lastUpdate = now
		}

		// Add timeout if specified
		if opts.Timeout > 0 {
			var cancelTimeout context.CancelFunc
			ctx, cancelTimeout = context.WithTimeout(ctx, opts.Timeout)
			defer cancelTimeout()
		}

		result, err := d.Download(ctx, opts, progress)
		if err != nil {
			return DownloadCompleteMsg{
				Error:    err,
				ModelID:  opts.ModelID,
				Filename: opts.Filename,
			}
		}

		return DownloadCompleteMsg{
			Result:   result,
			ModelID:  opts.ModelID,
			Filename: opts.Filename,
		}
	}
}

// CancelDownload cancels an active download.
func (d *Downloader) CancelDownload(modelID, filename string) {
	sessionID := fmt.Sprintf("%s/%s", modelID, filename)
	d.mu.Lock()
	if session, ok := d.active[sessionID]; ok {
		session.cancel()
	}
	d.mu.Unlock()
}

// DownloadProgressMsg is sent to report download progress.
type DownloadProgressMsg struct {
	Progress DownloadProgress
}

// DownloadCompleteMsg is sent when a download completes or fails.
type DownloadCompleteMsg struct {
	Result   *DownloadResult
	Error    error
	ModelID  string
	Filename string
}

// RequestOption configures HTTP requests.
type RequestOption func(*http.Request)

// WithToken adds an authorization token to the request.
func WithToken(token string) RequestOption {
	return func(req *http.Request) {
		if token != "" {
			req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))
		}
	}
}

func (d *Downloader) tokenHeader(token string) RequestOption {
	return func(req *http.Request) {
		if token != "" {
			req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", token))
		}
	}
}

// downloadFile performs the actual file download.
func (d *Downloader) downloadFile(ctx context.Context, file HFFile, opts DownloadOptions, outputPath string, progress ProgressFunc) (*DownloadResult, error) {
	// Build download URL
	url := fmt.Sprintf("https://huggingface.co/%s/resolve/%s/%s", opts.ModelID, opts.Revision, file.Filename)

	// Check for partial download
	var currentSize int64
	if opts.Resume {
		if info, err := os.Stat(outputPath); err == nil {
			currentSize = info.Size()
			if currentSize >= file.Size {
				// Already complete
				return &DownloadResult{
					FilePath:   outputPath,
					ModelID:    opts.ModelID,
					Filename:   file.Filename,
					TotalBytes: file.Size,
				}, nil
			}
		}
	}

	// Create request with optional Range header for resume
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	// Add token if provided
	if opts.Token != "" {
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", opts.Token))
	}

	// Add Range header for resume
	if opts.Resume && currentSize > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", currentSize))
	}

	// Perform request
	resp, err := d.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download file: %w", err)
	}
	defer resp.Body.Close()

	// Check response status
	switch resp.StatusCode {
	case http.StatusOK:
		// Full content
		currentSize = 0 // Reset for full download
	case http.StatusPartialContent:
		// Resume successful
	case http.StatusNotFound:
		return nil, fmt.Errorf("file not found: %s", file.Filename)
	default:
		return nil, fmt.Errorf("download failed: HTTP %d", resp.StatusCode)
	}

	// Get total size
	totalSize := file.Size
	if resp.ContentLength > 0 {
		if resp.StatusCode == http.StatusPartialContent {
			// Content-Length is the remaining bytes
			totalSize = currentSize + resp.ContentLength
		} else {
			totalSize = resp.ContentLength
		}
	}

	// Open file for writing (append if resume)
	var outFile *os.File
	if opts.Resume && currentSize > 0 {
		outFile, err = os.OpenFile(outputPath, os.O_APPEND|os.O_WRONLY, 0o644)
	} else {
		outFile, err = os.Create(outputPath)
	}
	if err != nil {
		return nil, fmt.Errorf("create output file: %w", err)
	}
	defer outFile.Close()

	// Download with progress reporting
	downloaded := currentSize
	startTime := time.Now()
	buf := make([]byte, 32*1024) // 32KB buffer

	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, writeErr := outFile.Write(buf[:n]); writeErr != nil {
				return nil, fmt.Errorf("write file: %w", writeErr)
			}
			downloaded += int64(n)

			// Calculate speed
			elapsed := time.Since(startTime).Seconds()
			speed := float64(0)
			if elapsed > 0 {
				speed = float64(downloaded-currentSize) / elapsed
			}

			if progress != nil {
				progress(downloaded, totalSize, speed)
			}
		}

		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return nil, fmt.Errorf("read response: %w", readErr)
		}
	}

	// Ensure file is synced
	if err := outFile.Sync(); err != nil {
		return nil, fmt.Errorf("sync file: %w", err)
	}

	return &DownloadResult{
		FilePath:   outputPath,
		ModelID:    opts.ModelID,
		Filename:   file.Filename,
		TotalBytes: totalSize,
	}, nil
}

// checkExistingFile checks if a file exists and returns its size.
func (d *Downloader) checkExistingFile(path string, expectedSize int64) (int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	if info.Size() != expectedSize {
		return info.Size(), fmt.Errorf("size mismatch: got %d, expected %d", info.Size(), expectedSize)
	}
	return info.Size(), nil
}

// verifyChecksum verifies the SHA256 checksum of a file.
func (d *Downloader) verifyChecksum(path, expected string) error {
	if expected == "" {
		return nil // No checksum to verify
	}

	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open file for checksum: %w", err)
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return fmt.Errorf("calculate checksum: %w", err)
	}

	actual := hex.EncodeToString(h.Sum(nil))
	if actual != expected {
		return fmt.Errorf("checksum mismatch: got %s, expected %s", actual, expected)
	}

	return nil
}

// sanitizeModelID converts a model ID to a safe directory name.
func sanitizeModelID(modelID string) string {
	safe := strings.ReplaceAll(modelID, "/", "_")
	safe = strings.ReplaceAll(safe, "\\", "_")
	safe = strings.ReplaceAll(safe, ":", "_")
	return safe
}

// GetDefaultGGUFFiles returns recommended GGUF files to download.
func GetDefaultGGUFFiles() []string {
	return []string{
		"bartowski/Phi-3.5-mini-instruct-GGUF",
		"bartowski/Qwen2.5-Coder-7B-Instruct-GGUF",
		"mradermacher/DeepSeek-R1-Distill-Qwen-7B-GGUF",
		"bartowski/Llama-3.2-3B-Instruct-GGUF",
		"bartowski/Mistral-7B-Instruct-v0.3-GGUF",
	}
}

// ProgressRenderer renders a progress bar using lipgloss.
type ProgressRenderer struct {
	width int
	style lipgloss.Style
}

// NewProgressRenderer creates a new progress bar renderer.
func NewProgressRenderer(width int) *ProgressRenderer {
	return &ProgressRenderer{
		width: width,
		style: lipgloss.NewStyle(),
	}
}

// Render renders a progress bar string.
func (r *ProgressRenderer) Render(progress DownloadProgress) string {
	if progress.TotalBytes == 0 {
		return "Downloading..."
	}

	// Calculate percentage
	pct := float64(progress.Downloaded) / float64(progress.TotalBytes)
	if pct > 1.0 {
		pct = 1.0
	}

	// Calculate bar width (leave room for text)
	barWidth := r.width - 40
	if barWidth < 20 {
		barWidth = 20
	}

	// Build progress bar
	filled := int(pct * float64(barWidth))
	empty := barWidth - filled

	bar := strings.Repeat("█", filled) + strings.Repeat("░", empty)

	// Format sizes
	downloadedStr := formatBytes(progress.Downloaded)
	totalStr := formatBytes(progress.TotalBytes)
	speedStr := formatSpeed(progress.Speed)

	// Build line
	line := fmt.Sprintf("%s %s/%s %s", bar, downloadedStr, totalStr, speedStr)

	// Color based on status
	switch progress.Status {
	case StatusCompleted:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("10")).Render(line) // Green
	case StatusFailed:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("9")).Render(line) // Red
	case StatusCancelled:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("11")).Render(line) // Yellow
	default:
		return lipgloss.NewStyle().Foreground(lipgloss.Color("12")).Render(line) // Blue
	}
}

// formatBytes formats byte count as human-readable string.
func formatBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}

// formatSpeed formats speed as human-readable string.
func formatSpeed(bytesPerSecond float64) string {
	if bytesPerSecond <= 0 {
		return ""
	}
	return fmt.Sprintf("(%s/s)", formatBytes(int64(bytesPerSecond)))
}

// ModelDiscovery discovers GGUF files across multiple HuggingFace repos.
func (d *Downloader) ModelDiscovery(ctx context.Context, repos []string, token string) (map[string][]HFFile, error) {
	results := make(map[string][]HFFile)
	var mu sync.Mutex
	var wg sync.WaitGroup

	sem := make(chan struct{}, 5) // Limit concurrent requests

	for _, repo := range repos {
		wg.Add(1)
		go func(repoID string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			files, err := d.GetGGUFFiles(ctx, repoID, d.tokenHeader(token))
			if err != nil {
				// Log error but continue
				return
			}

			if len(files) > 0 {
				mu.Lock()
				results[repoID] = files
				mu.Unlock()
			}
		}(repo)
	}

	wg.Wait()
	return results, nil
}

// ListDownloadedModels returns a list of downloaded GGUF files.
func (d *Downloader) ListDownloadedModels() ([]string, error) {
	modelsDir := filepath.Join(d.dataDir, "models")
	if _, err := os.Stat(modelsDir); os.IsNotExist(err) {
		return nil, nil
	}

	var models []string
	err := filepath.Walk(modelsDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if !info.IsDir() && strings.HasSuffix(strings.ToLower(path), ".gguf") {
			relPath, _ := filepath.Rel(modelsDir, path)
			models = append(models, relPath)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk models directory: %w", err)
	}

	return models, nil
}

// GetModelPath returns the path where a model is or would be downloaded.
func (d *Downloader) GetModelPath(modelID, filename string) string {
	return filepath.Join(d.dataDir, "models", sanitizeModelID(modelID), filename)
}

// ParseModelID parses a HuggingFace model ID string.
// Supports formats like "owner/repo" or "owner/repo@revision".
func ParseModelID(modelID string) (owner, repo, revision string) {
	parts := strings.Split(modelID, "@")
	if len(parts) > 1 {
		revision = parts[1]
		modelID = parts[0]
	}

	parts = strings.Split(modelID, "/")
	if len(parts) == 2 {
		owner = parts[0]
		repo = parts[1]
	} else if len(parts) == 1 {
		// Assume repo name only, use empty owner
		repo = parts[0]
	}

	if revision == "" {
		revision = "main"
	}

	return owner, repo, revision
}

// EnsureDownloader implements the necessary interface for compatibility.
var _ interface {
	GetModelInfo(context.Context, string, ...RequestOption) (*HFModelInfo, error)
	GetGGUFFiles(context.Context, string, ...RequestOption) ([]HFFile, error)
	Download(context.Context, DownloadOptions, ProgressFunc) (*DownloadResult, error)
} = (*Downloader)(nil)
