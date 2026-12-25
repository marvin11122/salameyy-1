// Package registry provides a model registry for managing GGUF models.
package registry

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/salamey/salamey/internal/gguf"
)

// ModelStatus represents the status of a model.
type ModelStatus string

const (
	StatusUnknown    ModelStatus = "unknown"
	StatusDiscovered ModelStatus = "discovered"
	StatusValidated  ModelStatus = "validated"
	StatusLoading    ModelStatus = "loading"
	StatusLoaded     ModelStatus = "loaded"
	StatusError      ModelStatus = "error"
	StatusMissing    ModelStatus = "missing"
)

// ModelEntry represents a model in the registry.
type ModelEntry struct {
	ID         string              `json:"id"`
	Name       string              `json:"name"`
	Path       string              `json:"path"`
	Status     ModelStatus         `json:"status"`
	Metadata   *gguf.ModelMetadata `json:"-"`
	AddedAt    time.Time           `json:"added_at"`
	LastUsed   time.Time           `json:"last_used_at,omitempty"`
	UseCount   int64               `json:"use_count"`
	Tags       []string            `json:"tags,omitempty"`
	Notes      string              `json:"notes,omitempty"`
	Error      string              `json:"error,omitempty"`
	CustomName string              `json:"custom_name,omitempty"`
}

// GetDisplayName returns the display name for the model.
func (m *ModelEntry) GetDisplayName() string {
	if m.CustomName != "" {
		return m.CustomName
	}
	if m.Metadata != nil && m.Metadata.Name != "" {
		return m.Metadata.Name
	}
	return m.Name
}

// GetParameterCount returns the parameter count string.
func (m *ModelEntry) GetParameterCount() string {
	if m.Metadata != nil {
		return m.Metadata.ParameterCountString()
	}
	return "unknown"
}

// GetArchitecture returns the model architecture.
func (m *ModelEntry) GetArchitecture() string {
	if m.Metadata != nil {
		return m.Metadata.Architecture
	}
	return "unknown"
}

// GetContextLength returns the context length.
func (m *ModelEntry) GetContextLength() uint64 {
	if m.Metadata != nil {
		return m.Metadata.ContextLength
	}
	return 0
}

// GetFileSizeGB returns the file size in GB.
func (m *ModelEntry) GetFileSizeGB() float64 {
	if m.Metadata != nil {
		return float64(m.Metadata.FileSize) / (1024 * 1024 * 1024)
	}
	return 0
}

// GetEstimatedMemoryGB returns the estimated memory needed.
func (m *ModelEntry) GetEstimatedMemoryGB() float64 {
	if m.Metadata != nil {
		return m.Metadata.EstimatedMemoryGB()
	}
	return 0
}

// GetQuantType returns the quantization type.
func (m *ModelEntry) GetQuantType() string {
	if m.Metadata != nil {
		return m.Metadata.QuantType()
	}
	return "unknown"
}

// Registry manages a collection of GGUF models.
type Registry struct {
	mu      sync.RWMutex
	models  map[string]*ModelEntry
	dataDir string
	path    string
}

// NewRegistry creates a new model registry.
func NewRegistry(dataDir string) *Registry {
	return &Registry{
		models:  make(map[string]*ModelEntry),
		dataDir: dataDir,
		path:    filepath.Join(dataDir, "model_registry.json"),
	}
}

// Load loads the registry from disk.
func (r *Registry) Load() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	data, err := os.ReadFile(r.path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil // Not an error, just empty
		}
		return fmt.Errorf("read registry: %w", err)
	}

	var entries []ModelEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return fmt.Errorf("decode registry: %w", err)
	}

	for i := range entries {
		entry := &entries[i]
		if _, statErr := os.Stat(entry.Path); statErr != nil {
			entry.Status = StatusMissing
			entry.Error = "file not found"
		} else if metadata, parseErr := gguf.Parse(entry.Path); parseErr != nil {
			entry.Status = StatusError
			entry.Error = parseErr.Error()
		} else {
			entry.Metadata = metadata
			if entry.Status == "" || entry.Status == StatusMissing || entry.Status == StatusError {
				entry.Status = StatusValidated
			}
			entry.Error = ""
		}
		r.models[entry.ID] = entry
	}

	return nil
}

// Save saves the registry to disk.
func (r *Registry) Save() error {
	r.mu.RLock()
	defer r.mu.RUnlock()

	entries := make([]ModelEntry, 0, len(r.models))
	for _, m := range r.models {
		entry := *m
		entry.Metadata = nil // Don't serialize full metadata
		entries = append(entries, entry)
	}

	// Sort by name
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].GetDisplayName() < entries[j].GetDisplayName()
	})

	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return fmt.Errorf("encode registry: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(r.path), 0o755); err != nil {
		return fmt.Errorf("create registry dir: %w", err)
	}

	if err := os.WriteFile(r.path, data, 0o644); err != nil {
		return fmt.Errorf("write registry: %w", err)
	}

	return nil
}

// Discover scans directories for GGUF models and adds them to the registry.
func (r *Registry) Discover(dirs ...string) ([]*ModelEntry, error) {
	files, err := gguf.DiscoverGGUF(dirs...)
	if err != nil {
		return nil, err
	}

	var discovered []*ModelEntry
	for _, file := range files {
		entry, err := r.AddModel(file)
		if err != nil {
			continue // Skip files that can't be added
		}
		discovered = append(discovered, entry)
	}

	return discovered, nil
}

// AddModel adds a model to the registry.
func (r *Registry) AddModel(path string) (*ModelEntry, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Get absolute path
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve path: %w", err)
	}

	// Check if already registered
	for _, m := range r.models {
		if m.Path == absPath {
			return m, nil
		}
	}

	// Parse GGUF file
	meta, err := gguf.Parse(absPath)
	if err != nil {
		return nil, fmt.Errorf("parse GGUF: %w", err)
	}

	// Generate ID from path
	id := generateID(absPath)

	entry := &ModelEntry{
		ID:       id,
		Name:     filepath.Base(absPath),
		Path:     absPath,
		Status:   StatusValidated,
		Metadata: meta,
		AddedAt:  time.Now(),
		Tags:     []string{},
	}

	r.models[id] = entry

	return entry, nil
}

// RemoveModel removes a model from the registry.
func (r *Registry) RemoveModel(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, ok := r.models[id]; !ok {
		return fmt.Errorf("model %q not found", id)
	}

	delete(r.models, id)
	return nil
}

// GetModel returns a model by ID.
func (r *Registry) GetModel(id string) (*ModelEntry, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	m, ok := r.models[id]
	return m, ok
}

// GetModelByPath returns a model by path.
func (r *Registry) GetModelByPath(path string) (*ModelEntry, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, false
	}

	for _, m := range r.models {
		if m.Path == absPath {
			return m, true
		}
	}

	return nil, false
}

// ListModels returns all models, optionally filtered.
func (r *Registry) ListModels(filter ...string) []*ModelEntry {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var result []*ModelEntry
	for _, m := range r.models {
		if len(filter) > 0 {
			match := false
			for _, f := range filter {
				if strings.Contains(strings.ToLower(m.GetDisplayName()), strings.ToLower(f)) {
					match = true
					break
				}
				for _, tag := range m.Tags {
					if strings.EqualFold(tag, f) {
						match = true
						break
					}
				}
			}
			if !match {
				continue
			}
		}
		result = append(result, m)
	}

	// Sort by last used, then by name
	sort.Slice(result, func(i, j int) bool {
		if !result[i].LastUsed.IsZero() && !result[j].LastUsed.IsZero() {
			return result[i].LastUsed.After(result[j].LastUsed)
		}
		return result[i].GetDisplayName() < result[j].GetDisplayName()
	})

	return result
}

// GetBestModel returns the best model for a given purpose.
func (r *Registry) GetBestModel(purpose string) (*ModelEntry, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	models := r.ListModels()
	if len(models) == 0 {
		return nil, fmt.Errorf("no models in registry")
	}

	// For coding, prefer larger models with coding keywords
	if purpose == "coding" || purpose == "code" {
		for _, m := range models {
			name := strings.ToLower(m.GetDisplayName())
			if strings.Contains(name, "code") || strings.Contains(name, "coder") {
				return m, nil
			}
		}
	}

	// Default to first model
	return models[0], nil
}

// UpdateModel updates model metadata.
func (r *Registry) UpdateModel(id string, opts UpdateOptions) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	m, ok := r.models[id]
	if !ok {
		return fmt.Errorf("model %q not found", id)
	}

	if opts.CustomName != "" {
		m.CustomName = opts.CustomName
	}
	if opts.Notes != "" {
		m.Notes = opts.Notes
	}
	if opts.Tags != nil {
		m.Tags = opts.Tags
	}

	return nil
}

// MarkUsed marks a model as used.
func (r *Registry) MarkUsed(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	m, ok := r.models[id]
	if !ok {
		return fmt.Errorf("model %q not found", id)
	}

	m.LastUsed = time.Now()
	m.UseCount++
	return nil
}

// Validate checks if all models in the registry still exist.
func (r *Registry) Validate() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	var missing []string
	for id, m := range r.models {
		if _, err := os.Stat(m.Path); err != nil {
			m.Status = StatusMissing
			m.Error = "file not found"
			missing = append(missing, id)
		} else {
			m.Status = StatusValidated
			m.Error = ""
		}
	}

	return missing
}

// GetStats returns registry statistics.
func (r *Registry) GetStats() Stats {
	r.mu.RLock()
	defer r.mu.RUnlock()

	stats := Stats{
		TotalModels: len(r.models),
	}

	var totalSize int64
	for _, m := range r.models {
		if m.Metadata != nil {
			totalSize += m.Metadata.FileSize
		}
		if m.Status == StatusValidated || m.Status == StatusLoaded {
			stats.ValidModels++
		}
		if m.Status == StatusMissing {
			stats.MissingModels++
		}
	}

	stats.TotalSizeGB = float64(totalSize) / (1024 * 1024 * 1024)

	return stats
}

// Stats contains registry statistics.
type Stats struct {
	TotalModels   int     `json:"total_models"`
	ValidModels   int     `json:"valid_models"`
	MissingModels int     `json:"missing_models"`
	TotalSizeGB   float64 `json:"total_size_gb"`
}

// UpdateOptions contains options for updating a model.
type UpdateOptions struct {
	CustomName string
	Notes      string
	Tags       []string
}

// generateID generates a unique ID for a model path.
func generateID(path string) string {
	// Use base name + hash of full path
	base := strings.TrimSuffix(filepath.Base(path), ".gguf")
	base = strings.ToLower(base)
	base = strings.ReplaceAll(base, " ", "_")
	base = strings.ReplaceAll(base, "-", "_")

	// Add a short hash to avoid collisions
	hash := fmt.Sprintf("%x", path)[:8]

	return fmt.Sprintf("%s_%s", base, hash)
}
