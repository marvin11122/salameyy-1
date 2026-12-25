package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSetConfigFieldFallsBackToProjectDataConfigWhenGlobalDataConfigIsUnreadable(t *testing.T) {
	t.Parallel()

	projectDir := t.TempDir()
	globalDir := filepath.Join(t.TempDir(), "global")
	globalConfig := filepath.Join(globalDir, "salamey.json")

	require.NoError(t, os.MkdirAll(globalDir, 0o755))
	require.NoError(t, os.WriteFile(globalConfig, []byte(`{"models":{}}`), 0o000))

	cfg := &Config{}
	cfg.setDefaults(projectDir, "")
	cfg.dataConfigDir = globalConfig

	t.Cleanup(func() {
		_ = os.Chmod(globalConfig, 0o600)
	})

	err := cfg.SetConfigField("models.large.model", "qwen-local")
	require.NoError(t, err)

	fallback := filepath.Join(cfg.Options.DataDirectory, configFileName(RuntimeAppName()))
	require.Equal(t, fallback, cfg.dataConfigDir)
	data, err := os.ReadFile(fallback)
	require.NoError(t, err)
	require.Contains(t, string(data), `"qwen-local"`)
}
