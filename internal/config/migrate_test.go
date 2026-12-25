package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMigrateCopiesLegacyArtifacts(t *testing.T) {
	t.Setenv(runtimeIdentityEnv, appAliasName)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(t.TempDir(), "data"))

	projectDir := t.TempDir()
	legacyDir := filepath.Join(projectDir, defaultDataDirectory)
	targetDir := filepath.Join(projectDir, defaultDataDirectoryAlias)
	require.NoError(t, os.MkdirAll(filepath.Join(legacyDir, "logs"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(legacyDir, "commands"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Dir(legacyGlobalConfigPath()), 0o755))
	require.NoError(t, os.WriteFile(legacyGlobalConfigPath(), []byte(`{"options":{"theme":"legacy"}}`), 0o600))
	require.NoError(t, os.MkdirAll(filepath.Dir(legacyGlobalDataConfigPath()), 0o755))
	require.NoError(t, os.WriteFile(legacyGlobalDataConfigPath(), []byte(`{"providers":{"copilot":{"api_key":"legacy"}}}`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(legacyDir, RuntimeFallbackDatabaseFileName()), []byte("db"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(legacyDir, "logs", RuntimeFallbackAppName()+".log"), []byte("log"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(legacyDir, "commands", "legacy.md"), []byte("# legacy"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(legacyDir, InitFlagFilename), []byte(""), 0o644))

	report, err := Migrate(MigrationOptions{WorkingDir: projectDir, TargetDataDir: targetDir})
	require.NoError(t, err)

	require.Equal(t, targetDir, report.TargetDataDir)
	require.FileExists(t, GlobalConfig())
	require.FileExists(t, GlobalConfigData())
	require.FileExists(t, filepath.Join(report.TargetDataDir, RuntimeDatabaseFileName()))
	require.FileExists(t, filepath.Join(report.TargetDataDir, "logs", RuntimeLogFileName()))
	require.FileExists(t, filepath.Join(report.TargetDataDir, "commands", "legacy.md"))
	require.FileExists(t, filepath.Join(report.TargetDataDir, InitFlagFilename))
}

func TestMigrateSkipsExistingTargetsWithoutForce(t *testing.T) {
	t.Setenv(runtimeIdentityEnv, appAliasName)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(t.TempDir(), "data"))

	projectDir := t.TempDir()
	legacyDir := filepath.Join(projectDir, defaultDataDirectory)
	targetDir := filepath.Join(projectDir, defaultDataDirectoryAlias)

	require.NoError(t, os.MkdirAll(legacyDir, 0o755))
	require.NoError(t, os.MkdirAll(targetDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(legacyDir, RuntimeFallbackDatabaseFileName()), []byte("legacy"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(targetDir, RuntimeDatabaseFileName()), []byte("current"), 0o644))

	report, err := Migrate(MigrationOptions{WorkingDir: projectDir})
	require.NoError(t, err)

	var dbStep MigrationStep
	for _, step := range report.Steps {
		if step.Label == "project.db" {
			dbStep = step
			break
		}
	}
	require.Equal(t, "skipped", dbStep.Status)

	content, err := os.ReadFile(filepath.Join(targetDir, RuntimeDatabaseFileName()))
	require.NoError(t, err)
	require.Equal(t, "current", string(content))
}

func TestDetectLegacyStateReturnsPendingSteps(t *testing.T) {
	t.Setenv(runtimeIdentityEnv, appAliasName)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(t.TempDir(), "data"))
	projectDir := t.TempDir()
	legacyDir := filepath.Join(projectDir, defaultDataDirectory)
	targetDir := filepath.Join(projectDir, defaultDataDirectoryAlias)

	require.NoError(t, os.MkdirAll(legacyDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(legacyDir, RuntimeFallbackDatabaseFileName()), []byte("legacy"), 0o644))

	state := DetectLegacyState(projectDir, targetDir)
	require.True(t, state.Detected)
	require.Equal(t, targetDir, state.TargetDataDir)
	require.NotEmpty(t, state.Pending)
}
