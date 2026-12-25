package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDiscoverLocalManusMCPForDirsPrefersRunScript(t *testing.T) {
	homeDir := t.TempDir()
	workingDir := t.TempDir()
	root := filepath.Join(homeDir, "manus-open")
	require.NoError(t, os.MkdirAll(root, 0o755))
	runScript := filepath.Join(root, "mcp-run.sh")
	require.NoError(t, os.WriteFile(runScript, []byte("#!/bin/sh\n"), 0o755))

	cfg, ok := discoverLocalManusMCPForDirs(homeDir, workingDir)
	require.True(t, ok)
	require.Equal(t, MCPStdio, cfg.Type)
	require.Equal(t, runScript, cfg.Command)
	require.Equal(t, 30, cfg.Timeout)
	require.Equal(t, "1", cfg.Env["PYTHONUNBUFFERED"])
}

func TestDiscoverLocalManusMCPForDirsFallsBackToPythonEntry(t *testing.T) {
	homeDir := t.TempDir()
	workingDir := t.TempDir()
	root := filepath.Join(workingDir, "manus-open")
	require.NoError(t, os.MkdirAll(root, 0o755))
	pythonEntry := filepath.Join(root, "mcp-manus.py")
	require.NoError(t, os.WriteFile(pythonEntry, []byte("#!/usr/bin/env python3\n"), 0o644))

	cfg, ok := discoverLocalManusMCPForDirs(homeDir, workingDir)
	require.True(t, ok)
	require.Equal(t, MCPStdio, cfg.Type)
	require.Equal(t, "python3", cfg.Command)
	require.Equal(t, []string{pythonEntry}, cfg.Args)
}

func TestApplyDiscoveredMCPDefaultsDoesNotOverrideExistingManusConfig(t *testing.T) {
	cfg := &Config{
		MCP: map[string]MCPConfig{
			manusMCPName: {
				Type:    MCPHttp,
				URL:     "http://localhost:3000/mcp",
				Timeout: 15,
			},
		},
	}

	cfg.applyDiscoveredMCPDefaults()

	require.Equal(t, MCPHttp, cfg.MCP[manusMCPName].Type)
	require.Equal(t, "http://localhost:3000/mcp", cfg.MCP[manusMCPName].URL)
}
