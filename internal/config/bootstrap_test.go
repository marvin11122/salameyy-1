package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBootstrapCreatesSalameyConfigFiles(t *testing.T) {
	t.Setenv(runtimeIdentityEnv, appAliasName)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(t.TempDir(), "data"))

	result, err := Bootstrap()
	require.NoError(t, err)
	require.Len(t, result.Created, 2)

	globalConfig, err := os.ReadFile(GlobalConfig())
	require.NoError(t, err)
	require.Equal(t, "{}\n", string(globalConfig))

	globalDataConfig, err := os.ReadFile(GlobalConfigData())
	require.NoError(t, err)
	require.Equal(t, "{}\n", string(globalDataConfig))
}

func TestBootstrapDoesNotOverwriteExistingConfig(t *testing.T) {
	t.Setenv(runtimeIdentityEnv, appAliasName)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(t.TempDir(), "data"))

	require.NoError(t, os.MkdirAll(filepath.Dir(GlobalConfig()), 0o755))
	require.NoError(t, os.WriteFile(GlobalConfig(), []byte(`{"providers":{"openai":{"api_key":"keep"}}}`), 0o600))

	result, err := Bootstrap()
	require.NoError(t, err)
	require.Contains(t, result.Existing, GlobalConfig())

	globalConfig, err := os.ReadFile(GlobalConfig())
	require.NoError(t, err)
	require.Equal(t, `{"providers":{"openai":{"api_key":"keep"}}}`, string(globalConfig))
}
