package cmd

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMigrateDryRun(t *testing.T) {
	t.Setenv(configRuntimeIdentityEnv(), "salamey")
	projectDir := t.TempDir()

	var out bytes.Buffer
	migrateCmd.SetOut(&out)
	migrateCmd.SetErr(&out)
	require.NoError(t, migrateCmd.Flags().Set("dry-run", "true"))
	require.NoError(t, migrateCmd.Flags().Set("from", filepath.Join(projectDir, ".crush")))
	defer func() {
		_ = migrateCmd.Flags().Set("dry-run", "false")
		_ = migrateCmd.Flags().Set("from", "")
	}()

	err := migrateCmd.RunE(migrateCmd, nil)
	require.NoError(t, err)
	require.Contains(t, out.String(), "Dry run only.")
	require.Contains(t, out.String(), "project.db")
}

func configRuntimeIdentityEnv() string {
	return "SALAMEY_APP_IDENTITY"
}
