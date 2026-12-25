package llamacpp

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestBuildArgs(t *testing.T) {
	t.Parallel()

	flash := true
	noMMap := true
	args := buildArgs(StartOptions{
		ModelPath:      "/models/oss.gguf",
		Host:           "127.0.0.1",
		Port:           8081,
		ContextSize:    32768,
		GPULayers:      99,
		Threads:        8,
		Parallel:       2,
		FlashAttention: &flash,
		NoMMap:         &noMMap,
		Args:           []string{"--jinja"},
	})

	require.Equal(t, []string{
		"-m", "/models/oss.gguf",
		"--host", "127.0.0.1",
		"--port", "8081",
		"-c", "32768",
		"-ngl", "99",
		"-t", "8",
		"-np", "2",
		"-fa", "on",
		"--no-mmap",
		"--jinja",
	}, args)
}

func TestManagerStateRoundTrip(t *testing.T) {
	t.Parallel()

	manager := NewManager(t.TempDir())
	state := &State{
		PID:       4242,
		Command:   "llama-server",
		BaseURL:   DefaultBaseURL,
		ModelPath: "/models/local.gguf",
		LogPath:   filepath.Join(manager.dataDir, "logs", "llama.cpp.log"),
		StartedAt: time.Now().UTC().Round(time.Second),
	}

	require.NoError(t, manager.saveState(state))

	loaded, err := manager.LoadState()
	require.NoError(t, err)
	require.Equal(t, state.PID, loaded.PID)
	require.Equal(t, state.Command, loaded.Command)
	require.Equal(t, state.BaseURL, loaded.BaseURL)
}

func TestResolveCommandUsesExplicitPath(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "llama-server")
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\nexit 0\n"), 0o755))

	resolved, err := resolveCommand(path)
	require.NoError(t, err)
	require.Equal(t, path, resolved)
}
