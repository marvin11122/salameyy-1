// Package gguf provides GGUF model file parsing and metadata extraction.
package gguf

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// GGUF magic number
var ggufMagic = []byte("GGUF")

// GGUF versions supported
const (
	VersionV1 = 1
	VersionV2 = 2
	VersionV3 = 3
)

// ValueType represents the type of a metadata value.
type ValueType uint32

const (
	ValueTypeUint8   ValueType = 0
	ValueTypeInt8    ValueType = 1
	ValueTypeUint16  ValueType = 2
	ValueTypeInt16   ValueType = 3
	ValueTypeUint32  ValueType = 4
	ValueTypeInt32   ValueType = 5
	ValueTypeFloat32 ValueType = 6
	ValueTypeBool    ValueType = 7
	ValueTypeString  ValueType = 8
	ValueTypeArray   ValueType = 9
	ValueTypeUint64  ValueType = 10
	ValueTypeInt64   ValueType = 11
	ValueTypeFloat64 ValueType = 12
)

// MetadataValue represents a metadata value.
type MetadataValue struct {
	Type    ValueType
	Uint8   uint8
	Int8    int8
	Uint16  uint16
	Int16   int16
	Uint32  uint32
	Int32   int32
	Float32 float32
	Bool    bool
	String  string
	Array   []MetadataValue
	Uint64  uint64
	Int64   int64
	Float64 float64
}

// TensorInfo contains information about a tensor.
type TensorInfo struct {
	Name   string
	Shape  []uint64
	Type   uint32
	Offset uint64
}

// Header represents the GGUF file header.
type Header struct {
	Version       uint32
	TensorCount   uint64
	MetadataCount uint64
}

// ModelMetadata contains parsed model metadata.
type ModelMetadata struct {
	// File info
	FilePath string
	FileSize int64

	// GGUF header
	Version     uint32
	TensorCount uint64

	// General metadata
	Name         string
	Architecture string
	Description  string
	Author       string
	URL          string
	License      string
	TrimLayers   uint32

	// Model parameters
	ContextLength        uint64
	EmbeddingLength      uint64
	AttentionHeadCount   uint64
	AttentionHeadCountKV uint64
	LayerCount           uint64
	FeedForwardLength    uint64
	RopeDimensionalCount uint64

	// Quantization
	QuantizationVersion uint32
	FileType            string

	// Tokens
	BOS uint32
	EOS uint32
	UNK uint32
	Sep uint32
	PAD uint32

	// Special tokens
	AddBOS bool
	AddEOS bool

	// System prompt template
	SystemPromptTemplate string

	// All metadata
	RawMetadata map[string]MetadataValue
}

// Tensor describes a tensor's properties.
type Tensor struct {
	Name   string
	Shape  []uint64
	Type   uint32
	Offset uint64
	Size   uint64
}

// Parse reads and parses a GGUF file.
func Parse(path string) (*ModelMetadata, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open GGUF file: %w", err)
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat GGUF file: %w", err)
	}

	meta := &ModelMetadata{
		FilePath:    path,
		FileSize:    info.Size(),
		RawMetadata: make(map[string]MetadataValue),
	}

	// Read header
	header, err := readHeader(f)
	if err != nil {
		return nil, fmt.Errorf("read GGUF header: %w", err)
	}

	meta.Version = header.Version
	meta.TensorCount = header.TensorCount

	// Read metadata
	if err := readMetadata(f, header.MetadataCount, meta); err != nil {
		return nil, fmt.Errorf("read GGUF metadata: %w", err)
	}

	// Parse common metadata keys
	parseCommonMetadata(meta)

	return meta, nil
}

// readHeader reads the GGUF file header.
func readHeader(r io.Reader) (*Header, error) {
	// Read magic
	magic := make([]byte, 4)
	if _, err := io.ReadFull(r, magic); err != nil {
		return nil, fmt.Errorf("read magic: %w", err)
	}
	if string(magic) != "GGUF" {
		return nil, fmt.Errorf("invalid GGUF magic: %q", magic)
	}

	// Read version
	var version uint32
	if err := binary.Read(r, binary.LittleEndian, &version); err != nil {
		return nil, fmt.Errorf("read version: %w", err)
	}

	// Read tensor count
	var tensorCount uint64
	if err := binary.Read(r, binary.LittleEndian, &tensorCount); err != nil {
		return nil, fmt.Errorf("read tensor count: %w", err)
	}

	// Read metadata count
	var metadataCount uint64
	if err := binary.Read(r, binary.LittleEndian, &metadataCount); err != nil {
		return nil, fmt.Errorf("read metadata count: %w", err)
	}

	return &Header{
		Version:       version,
		TensorCount:   tensorCount,
		MetadataCount: metadataCount,
	}, nil
}

// readMetadata reads all metadata entries.
func readMetadata(r io.Reader, count uint64, meta *ModelMetadata) error {
	for i := uint64(0); i < count; i++ {
		// Read key
		key, err := readString(r)
		if err != nil {
			return fmt.Errorf("read metadata key: %w", err)
		}

		// Read value type
		var valueType uint32
		if err := binary.Read(r, binary.LittleEndian, &valueType); err != nil {
			return fmt.Errorf("read value type for %q: %w", key, err)
		}

		// Read value
		value, err := readValue(r, ValueType(valueType))
		if err != nil {
			return fmt.Errorf("read value for %q: %w", key, err)
		}

		meta.RawMetadata[key] = value
	}

	return nil
}

// readString reads a length-prefixed string.
func readString(r io.Reader) (string, error) {
	var length uint64
	if err := binary.Read(r, binary.LittleEndian, &length); err != nil {
		return "", fmt.Errorf("read string length: %w", err)
	}

	// Sanity check
	if length > 1<<20 {
		return "", fmt.Errorf("string too long: %d", length)
	}

	buf := make([]byte, length)
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", fmt.Errorf("read string data: %w", err)
	}

	return string(buf), nil
}

// readValue reads a metadata value based on its type.
func readValue(r io.Reader, valueType ValueType) (MetadataValue, error) {
	var val MetadataValue
	val.Type = valueType

	switch valueType {
	case ValueTypeUint8:
		var v uint8
		if err := binary.Read(r, binary.LittleEndian, &v); err != nil {
			return val, err
		}
		val.Uint8 = v

	case ValueTypeInt8:
		var v int8
		if err := binary.Read(r, binary.LittleEndian, &v); err != nil {
			return val, err
		}
		val.Int8 = v

	case ValueTypeUint16:
		var v uint16
		if err := binary.Read(r, binary.LittleEndian, &v); err != nil {
			return val, err
		}
		val.Uint16 = v

	case ValueTypeInt16:
		var v int16
		if err := binary.Read(r, binary.LittleEndian, &v); err != nil {
			return val, err
		}
		val.Int16 = v

	case ValueTypeUint32:
		var v uint32
		if err := binary.Read(r, binary.LittleEndian, &v); err != nil {
			return val, err
		}
		val.Uint32 = v

	case ValueTypeInt32:
		var v int32
		if err := binary.Read(r, binary.LittleEndian, &v); err != nil {
			return val, err
		}
		val.Int32 = v

	case ValueTypeFloat32:
		var v float32
		if err := binary.Read(r, binary.LittleEndian, &v); err != nil {
			return val, err
		}
		val.Float32 = v

	case ValueTypeUint64:
		var v uint64
		if err := binary.Read(r, binary.LittleEndian, &v); err != nil {
			return val, err
		}
		val.Uint64 = v

	case ValueTypeInt64:
		var v int64
		if err := binary.Read(r, binary.LittleEndian, &v); err != nil {
			return val, err
		}
		val.Int64 = v

	case ValueTypeFloat64:
		var v float64
		if err := binary.Read(r, binary.LittleEndian, &v); err != nil {
			return val, err
		}
		val.Float64 = v

	case ValueTypeBool:
		var v uint8
		if err := binary.Read(r, binary.LittleEndian, &v); err != nil {
			return val, err
		}
		val.Bool = v != 0

	case ValueTypeString:
		s, err := readString(r)
		if err != nil {
			return val, err
		}
		val.String = s

	case ValueTypeArray:
		var arrayType uint32
		if err := binary.Read(r, binary.LittleEndian, &arrayType); err != nil {
			return val, err
		}

		var arrayLen uint64
		if err := binary.Read(r, binary.LittleEndian, &arrayLen); err != nil {
			return val, err
		}

		// Sanity check
		if arrayLen > 1<<20 {
			return val, fmt.Errorf("array too long: %d", arrayLen)
		}

		val.Array = make([]MetadataValue, arrayLen)
		for i := uint64(0); i < arrayLen; i++ {
			v, err := readValue(r, ValueType(arrayType))
			if err != nil {
				return val, err
			}
			val.Array[i] = v
		}

	default:
		return val, fmt.Errorf("unknown value type: %d", valueType)
	}

	return val, nil
}

// parseCommonMetadata extracts common metadata fields.
func parseCommonMetadata(meta *ModelMetadata) {
	// General
	if v, ok := meta.RawMetadata["general.name"]; ok {
		meta.Name = v.String
	}
	if v, ok := meta.RawMetadata["general.architecture"]; ok {
		meta.Architecture = v.String
	}
	if v, ok := meta.RawMetadata["general.description"]; ok {
		meta.Description = v.String
	}
	if v, ok := meta.RawMetadata["general.author"]; ok {
		meta.Author = v.String
	}
	if v, ok := meta.RawMetadata["general.url"]; ok {
		meta.URL = v.String
	}
	if v, ok := meta.RawMetadata["general.license"]; ok {
		meta.License = v.String
	}
	if v, ok := meta.RawMetadata["general.trim_layers"]; ok {
		meta.TrimLayers = v.Uint32
	}

	// Architecture-specific (using default architecture if not specified)
	arch := meta.Architecture
	if arch == "" {
		arch = "llama" // default
	}

	// Context length
	if v, ok := meta.RawMetadata[arch+".context_length"]; ok {
		meta.ContextLength = v.Uint64
	}

	// Embedding length
	if v, ok := meta.RawMetadata[arch+".embedding_length"]; ok {
		meta.EmbeddingLength = v.Uint64
	}

	// Attention heads
	if v, ok := meta.RawMetadata[arch+".attention.head_count"]; ok {
		meta.AttentionHeadCount = v.Uint64
	}
	if v, ok := meta.RawMetadata[arch+".attention.head_count_kv"]; ok {
		meta.AttentionHeadCountKV = v.Uint64
	}

	// Layer count
	if v, ok := meta.RawMetadata[arch+".block_count"]; ok {
		meta.LayerCount = v.Uint64
	}

	// Feed forward
	if v, ok := meta.RawMetadata[arch+".feed_forward_length"]; ok {
		meta.FeedForwardLength = v.Uint64
	}

	// Rope
	if v, ok := meta.RawMetadata[arch+".rope.dimension_count"]; ok {
		meta.RopeDimensionalCount = v.Uint64
	}

	// Quantization
	if v, ok := meta.RawMetadata["general.quantization_version"]; ok {
		meta.QuantizationVersion = v.Uint32
	}
	if v, ok := meta.RawMetadata["general.file_type"]; ok {
		meta.FileType = v.String
	}

	// Special tokens
	if v, ok := meta.RawMetadata["tokenizer.ggml.bos_token_id"]; ok {
		meta.BOS = v.Uint32
		meta.AddBOS = true
	}
	if v, ok := meta.RawMetadata["tokenizer.ggml.eos_token_id"]; ok {
		meta.EOS = v.Uint32
		meta.AddEOS = true
	}
	if v, ok := meta.RawMetadata["tokenizer.ggml.unknown_token_id"]; ok {
		meta.UNK = v.Uint32
	}
	if v, ok := meta.RawMetadata["tokenizer.ggml.separator_token_id"]; ok {
		meta.Sep = v.Uint32
	}
	if v, ok := meta.RawMetadata["tokenizer.ggml.padding_token_id"]; ok {
		meta.PAD = v.Uint32
	}

	// Chat template
	if v, ok := meta.RawMetadata["tokenizer.chat_template"]; ok {
		meta.SystemPromptTemplate = v.String
	}
}

// IsValid checks if the model metadata indicates a valid model.
func (m *ModelMetadata) IsValid() bool {
	return m.Version >= 1 && m.Version <= 3 && m.TensorCount > 0
}

// ParameterCount estimates the total parameter count.
func (m *ModelMetadata) ParameterCount() uint64 {
	// Estimate based on architecture and layers
	if m.EmbeddingLength > 0 && m.LayerCount > 0 {
		// Rough estimate: 2 * embedding * layers for simple models
		return 2 * m.EmbeddingLength * m.LayerCount
	}
	return 0
}

// ParameterCountString returns a human-readable parameter count.
func (m *ModelMetadata) ParameterCountString() string {
	params := m.ParameterCount()
	if params == 0 {
		return "unknown"
	}

	if params >= 1_000_000_000 {
		return fmt.Sprintf("%.1fB", float64(params)/1_000_000_000)
	}
	if params >= 1_000_000 {
		return fmt.Sprintf("%.1fM", float64(params)/1_000_000)
	}
	return fmt.Sprintf("%d", params)
}

// EstimatedMemoryGB estimates the memory needed to load this model.
func (m *ModelMetadata) EstimatedMemoryGB() float64 {
	if m.FileSize == 0 {
		return 0
	}
	// Model file size is a good approximation, add ~10% overhead
	return float64(m.FileSize) / (1024 * 1024 * 1024) * 1.1
}

// SupportsContext checks if the model supports the given context length.
func (m *ModelMetadata) SupportsContext(length uint64) bool {
	if m.ContextLength == 0 {
		return true // Unknown, assume yes
	}
	return m.ContextLength >= length
}

// QuantType returns the quantization type from the filename.
func (m *ModelMetadata) QuantType() string {
	name := strings.ToLower(filepath.Base(m.FilePath))

	// Common quantization types
	types := []string{
		"q2_k", "q3_k_s", "q3_k_m", "q3_k_l", "q4_0", "q4_1", "q4_k_s", "q4_k_m",
		"q5_0", "q5_1", "q5_k_s", "q5_k_m", "q6_k", "q8_0", "f16", "f32", "bf16",
		"iq1_s", "iq1_m", "iq2_xxs", "iq2_xs", "iq2_s", "iq3_xxs", "iq3_s", "iq4_nl", "iq4_xs",
	}

	for _, t := range types {
		if strings.Contains(name, t) {
			return strings.ToUpper(t)
		}
	}

	// Try to extract from metadata
	if v, ok := m.RawMetadata["general.file_type"]; ok {
		return v.String
	}

	return "unknown"
}

// String returns a human-readable representation.
func (m *ModelMetadata) String() string {
	var b strings.Builder

	name := m.Name
	if name == "" {
		name = filepath.Base(m.FilePath)
	}

	fmt.Fprintf(&b, "Model: %s\n", name)
	fmt.Fprintf(&b, "  Architecture: %s\n", m.Architecture)
	fmt.Fprintf(&b, "  Parameters: %s\n", m.ParameterCountString())
	fmt.Fprintf(&b, "  Context: %d\n", m.ContextLength)
	fmt.Fprintf(&b, "  Layers: %d\n", m.LayerCount)
	fmt.Fprintf(&b, "  Embedding: %d\n", m.EmbeddingLength)
	fmt.Fprintf(&b, "  Heads: %d (KV: %d)\n", m.AttentionHeadCount, m.AttentionHeadCountKV)
	fmt.Fprintf(&b, "  Quantization: %s\n", m.QuantType())
	fmt.Fprintf(&b, "  File size: %.2f GB\n", float64(m.FileSize)/(1024*1024*1024))
	fmt.Fprintf(&b, "  Est. memory: %.2f GB\n", m.EstimatedMemoryGB())

	return b.String()
}

// ReadTensorInfos reads tensor information from the file (after metadata).
func ReadTensorInfos(path string) ([]TensorInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	// Skip header (4 + 4 + 8 + 8 = 24 bytes)
	if _, err := f.Seek(24, io.SeekStart); err != nil {
		return nil, err
	}

	// Read header to get counts
	header, err := readHeaderAt(f, 0)
	if err != nil {
		return nil, err
	}

	// Skip metadata
	for i := uint64(0); i < header.MetadataCount; i++ {
		// Skip key
		if err := skipString(f); err != nil {
			return nil, err
		}
		// Skip value
		vtype, err := readUint32(f)
		if err != nil {
			return nil, err
		}
		if err := skipValue(f, ValueType(vtype)); err != nil {
			return nil, err
		}
	}

	// Read tensor infos
	tensors := make([]TensorInfo, header.TensorCount)
	for i := uint64(0); i < header.TensorCount; i++ {
		name, err := readString(f)
		if err != nil {
			return nil, fmt.Errorf("read tensor %d name: %w", i, err)
		}

		// Read shape dimensions
		var ndim uint32
		if err := binary.Read(f, binary.LittleEndian, &ndim); err != nil {
			return nil, err
		}

		shape := make([]uint64, ndim)
		for j := uint32(0); j < ndim; j++ {
			if err := binary.Read(f, binary.LittleEndian, &shape[j]); err != nil {
				return nil, err
			}
		}

		var dtype uint32
		if err := binary.Read(f, binary.LittleEndian, &dtype); err != nil {
			return nil, err
		}

		var offset uint64
		if err := binary.Read(f, binary.LittleEndian, &offset); err != nil {
			return nil, err
		}

		tensors[i] = TensorInfo{
			Name:   name,
			Shape:  shape,
			Type:   dtype,
			Offset: offset,
		}
	}

	return tensors, nil
}

func readHeaderAt(r io.ReaderAt, offset int64) (*Header, error) {
	r2 := io.NewSectionReader(r, offset, 24)
	return readHeader(r2)
}

func skipString(r io.Reader) error {
	var length uint64
	if err := binary.Read(r, binary.LittleEndian, &length); err != nil {
		return err
	}
	if length > 1<<20 {
		return fmt.Errorf("string too long: %d", length)
	}
	_, err := io.CopyN(io.Discard, r, int64(length))
	return err
}

func skipValue(r io.Reader, vt ValueType) error {
	switch vt {
	case ValueTypeUint8, ValueTypeInt8, ValueTypeBool:
		_, err := io.CopyN(io.Discard, r, 1)
		return err
	case ValueTypeUint16, ValueTypeInt16:
		_, err := io.CopyN(io.Discard, r, 2)
		return err
	case ValueTypeUint32, ValueTypeInt32, ValueTypeFloat32:
		_, err := io.CopyN(io.Discard, r, 4)
		return err
	case ValueTypeUint64, ValueTypeInt64, ValueTypeFloat64:
		_, err := io.CopyN(io.Discard, r, 8)
		return err
	case ValueTypeString:
		return skipString(r)
	case ValueTypeArray:
		var arrayType uint32
		if err := binary.Read(r, binary.LittleEndian, &arrayType); err != nil {
			return err
		}
		var arrayLen uint64
		if err := binary.Read(r, binary.LittleEndian, &arrayLen); err != nil {
			return err
		}
		for i := uint64(0); i < arrayLen; i++ {
			if err := skipValue(r, ValueType(arrayType)); err != nil {
				return err
			}
		}
		return nil
	default:
		return fmt.Errorf("unknown value type: %d", vt)
	}
}

func readUint32(r io.Reader) (uint32, error) {
	var v uint32
	err := binary.Read(r, binary.LittleEndian, &v)
	return v, err
}

// DiscoverGGUF finds all GGUF files in the given directories.
func DiscoverGGUF(dirs ...string) ([]string, error) {
	var found []string

	for _, dir := range dirs {
		if dir == "" {
			continue
		}

		// Check if it's a file
		if info, err := os.Stat(dir); err == nil && !info.IsDir() {
			if strings.HasSuffix(strings.ToLower(dir), ".gguf") {
				found = append(found, dir)
			}
			continue
		}

		// Walk directory
		err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return nil // Skip errors
			}
			if !info.IsDir() && strings.HasSuffix(strings.ToLower(info.Name()), ".gguf") {
				found = append(found, path)
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("walk directory %s: %w", dir, err)
		}
	}

	return found, nil
}

// GetModelName extracts a display name from GGUF metadata or filename.
func GetModelName(meta *ModelMetadata) string {
	if meta.Name != "" {
		return meta.Name
	}

	// Extract from filename
	base := filepath.Base(meta.FilePath)
	base = strings.TrimSuffix(base, filepath.Ext(base))

	// Clean up common suffixes
	base = strings.ReplaceAll(base, "_", " ")
	base = strings.ReplaceAll(base, "-", " ")

	return base
}
