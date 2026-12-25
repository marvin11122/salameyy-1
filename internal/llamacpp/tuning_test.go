package llamacpp

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRecommendOptionsFillsLocalDefaults(t *testing.T) {
	t.Parallel()

	rec := RecommendOptions(StartOptions{})
	require.GreaterOrEqual(t, rec.Threads, 1)
	require.GreaterOrEqual(t, rec.Parallel, 1)
	require.Greater(t, rec.ContextSize, 0)
	require.True(t, rec.AutoStart)
	require.NotEmpty(t, rec.Notes)
}

func TestRecommendedContextSizeUsesModelSize(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "small.gguf")
	f, err := os.Create(path)
	require.NoError(t, err)
	require.NoError(t, f.Truncate(2*1024*1024*1024))
	require.NoError(t, f.Close())

	require.Equal(t, 16384, recommendedContextSize(path))
}
