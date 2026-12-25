package registry

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLoadHydratesRegisteredGGUFMetadata(t *testing.T) {
	t.Parallel()

	dataDir := t.TempDir()
	modelPath := filepath.Join(dataDir, "model.gguf")
	modelData := make([]byte, 24)
	copy(modelData[:4], []byte("GGUF"))
	binary.LittleEndian.PutUint32(modelData[4:8], 3)
	binary.LittleEndian.PutUint64(modelData[8:16], 0)
	binary.LittleEndian.PutUint64(modelData[16:24], 0)
	require.NoError(t, os.WriteFile(modelPath, modelData, 0o600))

	registry := NewRegistry(dataDir)
	registry.models["model"] = &ModelEntry{
		ID:     "model",
		Name:   "model.gguf",
		Path:   modelPath,
		Status: StatusValidated,
	}
	require.NoError(t, registry.Save())

	loaded := NewRegistry(dataDir)
	require.NoError(t, loaded.Load())

	entry, ok := loaded.GetModel("model")
	require.True(t, ok)
	require.NotNil(t, entry.Metadata)
	require.Equal(t, uint32(3), entry.Metadata.Version)
	require.Equal(t, int64(len(modelData)), entry.Metadata.FileSize)
	require.Equal(t, StatusValidated, entry.Status)
}
