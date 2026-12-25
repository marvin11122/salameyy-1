package config

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSamplingPresetByID(t *testing.T) {
	t.Parallel()

	preset, ok := SamplingPresetByID("focused-82")
	require.True(t, ok)
	require.Equal(t, "Focused 82", preset.Title)
	require.Equal(t, "high", preset.Reasoning)

	localPreset, ok := SamplingPresetByID("math-borg")
	require.True(t, ok)
	require.Equal(t, "Math Borg", localPreset.Title)
}

func TestApplySamplingPreset(t *testing.T) {
	t.Parallel()

	model := SelectedModel{
		Provider: "openai",
		Model:    "gpt-5",
	}

	got, msg, err := ApplySamplingPreset(model, "escalate-88")
	require.NoError(t, err)
	require.Equal(t, "Escalate 88 preset loaded", msg)
	require.Equal(t, "escalate-88", got.SamplingPreset)
	require.EqualValues(t, 24576, got.MaxTokens)
	require.NotNil(t, got.Temperature)
	require.InDelta(t, 0.68, *got.Temperature, 0.001)
	require.NotNil(t, got.TopP)
	require.InDelta(t, 0.96, *got.TopP, 0.001)
	require.NotNil(t, got.TopK)
	require.EqualValues(t, 72, *got.TopK)
	require.Equal(t, "high", got.ReasoningEffort)
	require.True(t, got.Think)
	require.NotNil(t, got.Sampling)
	require.Equal(t, "escalate-88", got.Sampling.Preset)
}

func TestApplySamplingControlClearsPresetAndMutatesState(t *testing.T) {
	t.Parallel()

	model := SelectedModel{
		SamplingPreset: "focused-82",
		Sampling: &SamplingOptions{
			Preset:    "focused-82",
			Verbosity: SamplingVerbosityBalance,
		},
	}

	got, msg, err := ApplySamplingControl(model, "verbosity")
	require.NoError(t, err)
	require.Equal(t, "Verbosity maximal", msg)
	require.NotNil(t, got.Sampling)
	require.Equal(t, SamplingVerbosityMaximal, got.Sampling.Verbosity)
	require.Equal(t, "manual", got.SamplingPreset)
	require.Equal(t, "manual", got.Sampling.Preset)
}

func TestApplySamplingPresetRejectsUnknownPreset(t *testing.T) {
	t.Parallel()

	_, _, err := ApplySamplingPreset(SelectedModel{}, "does-not-exist")
	require.Error(t, err)
}

func TestSetSamplingControlValueParsesExactFloat(t *testing.T) {
	t.Parallel()

	got, msg, err := SetSamplingControlValue(SelectedModel{}, "temperature", "0.37")
	require.NoError(t, err)
	require.Equal(t, "Temperature 0.37", msg)
	require.NotNil(t, got.Temperature)
	require.InDelta(t, 0.37, *got.Temperature, 0.0001)
	require.Equal(t, "manual", got.SamplingPreset)
}

func TestSetSamplingControlValueSupportsOffAndAuto(t *testing.T) {
	t.Parallel()

	model := SelectedModel{
		Sampling: &SamplingOptions{
			RepeatPenalty:     ptrFloat64(1.1),
			ParallelToolCalls: ptrBool(true),
		},
	}

	got, _, err := SetSamplingControlValue(model, "repeat_penalty", "off")
	require.NoError(t, err)
	require.NotNil(t, got.Sampling)
	require.Nil(t, got.Sampling.RepeatPenalty)

	got, _, err = SetSamplingControlValue(model, "parallel_tools", "auto")
	require.NoError(t, err)
	require.NotNil(t, got.Sampling)
	require.Nil(t, got.Sampling.ParallelToolCalls)
}

func TestSetSamplingControlValueTogglesPhysicsFace(t *testing.T) {
	t.Parallel()

	got, msg, err := SetSamplingControlValue(SelectedModel{}, "physics_face", "on")
	require.NoError(t, err)
	require.Equal(t, "Physics face on", msg)
	require.NotNil(t, got.Sampling)
	require.True(t, got.Sampling.PhysicsFace)
	require.True(t, SamplingPhysicsFaceEnabled(got))
}
