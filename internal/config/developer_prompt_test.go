package config

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestApplyDeveloperPromptPreset(t *testing.T) {
	t.Parallel()

	opts, msg, err := ApplyDeveloperPromptPreset(DeveloperPromptOptions{}, "godzilla")
	require.NoError(t, err)
	require.Equal(t, "Godzilla preset loaded", msg)
	require.Equal(t, "godzilla", opts.Preset)
	require.NotEmpty(t, opts.PresetPrompt)
	require.Equal(t, 5, opts.Points.Tools)
	require.Equal(t, 5, opts.Points.Speed)

	borg, msg, err := ApplyDeveloperPromptPreset(DeveloperPromptOptions{}, "borg-core")
	require.NoError(t, err)
	require.Equal(t, "Borg Core preset loaded", msg)
	require.Equal(t, "borg-core", borg.Preset)
	require.NotEmpty(t, borg.PresetPrompt)
	require.Equal(t, 5, borg.Points.Planning)
}

func TestSetDeveloperPromptField(t *testing.T) {
	t.Parallel()

	opts, msg, err := SetDeveloperPromptField(DefaultDeveloperPromptOptions(), "planning_points", "5")
	require.NoError(t, err)
	require.Equal(t, "Planning 5", msg)
	require.Equal(t, 5, opts.Points.Planning)

	opts, msg, err = SetDeveloperPromptField(opts, "custom", "be brutal and verify")
	require.NoError(t, err)
	require.Equal(t, "Custom developer prompt updated", msg)
	require.Equal(t, "be brutal and verify", opts.Custom)
}

func TestApplyDeveloperPromptPresetPreservesCustom(t *testing.T) {
	t.Parallel()

	opts := DefaultDeveloperPromptOptions()
	opts.Custom = "keep this exact custom instruction"

	updated, _, err := ApplyDeveloperPromptPreset(opts, "local-llama")
	require.NoError(t, err)
	require.Equal(t, "local-llama", updated.Preset)
	require.Equal(t, "keep this exact custom instruction", updated.Custom)
	require.NotEmpty(t, updated.PresetPrompt)
}

func TestBuildDeveloperPromptOverlay(t *testing.T) {
	t.Parallel()

	opts := DefaultDeveloperPromptOptions()
	opts.Custom = "verify everything"

	cfg := Config{
		Options: &Options{
			DeveloperPrompt: &opts,
		},
	}

	overlay := BuildDeveloperPromptOverlay(cfg)
	require.Contains(t, overlay, "<salamey-developer-profile>")
	require.Contains(t, overlay, "preset: "+opts.Preset)
	require.Contains(t, overlay, "preset_prompt:")
	require.Contains(t, overlay, "verify everything")
	require.True(t, strings.Contains(overlay, "points_used:"))
}
