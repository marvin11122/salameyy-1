package dialog

import (
	"testing"

	"charm.land/bubbles/v2/textinput"
	"github.com/stretchr/testify/require"
)

func TestSettingsTabString(t *testing.T) {
	require.Equal(t, "Provider", TabProvider.String())
	require.Equal(t, "Model", TabModel.String())
	require.Equal(t, "Display", TabDisplay.String())
	require.Equal(t, "Keys", TabKeys.String())
	require.Equal(t, "GGUF", TabGGUF.String())
	require.Equal(t, "Unknown", SettingTab(99).String())
}

func TestSettingsCycleValue(t *testing.T) {
	// Create a settings instance with some test items
	settings := &Settings{
		items: []SettingItem{
			{
				Key:      "test_setting",
				Values:   []SettingValue{{Label: "A", Value: "a"}, {Label: "B", Value: "b"}, {Label: "C", Value: "c"}},
				Selected: 0,
			},
		},
		selected: 0,
	}

	// Cycle forward
	action := settings.cycleValue(1)
	require.NotNil(t, action)
	require.Equal(t, 1, settings.items[0].Selected)

	// Cycle forward again
	action = settings.cycleValue(1)
	require.NotNil(t, action)
	require.Equal(t, 2, settings.items[0].Selected)

	// Cycle forward (should wrap around)
	action = settings.cycleValue(1)
	require.NotNil(t, action)
	require.Equal(t, 0, settings.items[0].Selected)

	// Cycle backward
	action = settings.cycleValue(-1)
	require.NotNil(t, action)
	require.Equal(t, 2, settings.items[0].Selected)
}

func TestSettingsStartEdit(t *testing.T) {
	settings := &Settings{
		input: textinput.New(),
		items: []SettingItem{
			{
				Key:      "editable_setting",
				Editable: true,
				Values:   []SettingValue{{Label: "5000", Value: 5000}},
				Selected: 0,
			},
			{
				Key:      "non_editable_setting",
				Editable: false,
				Values:   []SettingValue{{Label: "value", Value: "value"}},
				Selected: 0,
			},
		},
		selected: 0,
	}

	// Test starting edit on editable item
	settings.startEdit()
	require.True(t, settings.edit)
	require.Equal(t, 0, settings.editIndex)

	// Reset
	settings.stopEdit()
	require.False(t, settings.edit)

	// Test starting edit on non-editable item (should not edit)
	settings.selected = 1
	settings.startEdit()
	require.False(t, settings.edit)
}

func TestSettingsStopEdit(t *testing.T) {
	settings := &Settings{
		items: []SettingItem{
			{
				Key:      "editable_setting",
				Editable: true,
				Values:   []SettingValue{{Label: "5000", Value: 5000}},
				Selected: 0,
			},
		},
		selected:  0,
		edit:      true,
		editIndex: 0,
	}

	settings.stopEdit()
	require.False(t, settings.edit)
	require.Equal(t, -1, settings.editIndex)
}

func TestSettingsParseEditValue(t *testing.T) {
	settings := &Settings{}

	tests := []struct {
		name      string
		key       string
		input     string
		wantValue any
		wantError bool
	}{
		{
			name:      "scrollback valid",
			key:       "scrollback_lines",
			input:     "5000",
			wantValue: 5000,
			wantError: false,
		},
		{
			name:      "scrollback too small",
			key:       "scrollback_lines",
			input:     "50",
			wantValue: nil,
			wantError: true,
		},
		{
			name:      "temperature valid",
			key:       "temperature",
			input:     "1.5",
			wantValue: 1.5,
			wantError: false,
		},
		{
			name:      "temperature out of range",
			key:       "temperature",
			input:     "3.0",
			wantValue: nil,
			wantError: true,
		},
		{
			name:      "context size valid",
			key:       "context_size",
			input:     "8192",
			wantValue: 8192,
			wantError: false,
		},
		{
			name:      "context size too small",
			key:       "context_size",
			input:     "100",
			wantValue: nil,
			wantError: true,
		},
		{
			name:      "gpu layers valid",
			key:       "gpu_layers",
			input:     "20",
			wantValue: 20,
			wantError: false,
		},
		{
			name:      "threads valid",
			key:       "threads",
			input:     "8",
			wantValue: 8,
			wantError: false,
		},
		{
			name:      "string field",
			key:       "theme",
			input:     "dark",
			wantValue: "dark",
			wantError: false,
		},
		{
			name:      "context_size_gguf valid",
			key:       "context_size_gguf",
			input:     "4096",
			wantValue: 4096,
			wantError: false,
		},
		{
			name:      "empty scrollback defaults to 10000",
			key:       "scrollback_lines",
			input:     "",
			wantValue: 10000,
			wantError: false,
		},
		{
			name:      "empty temperature defaults to 0.7",
			key:       "temperature",
			input:     "",
			wantValue: 0.7,
			wantError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			item := SettingItem{
				Key: tt.key,
			}
			got, err := settings.parseEditValue(item, tt.input)
			if tt.wantError {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.Equal(t, tt.wantValue, got)
			}
		})
	}
}

func TestSettingsTruncateString(t *testing.T) {
	settings := &Settings{}

	tests := []struct {
		name   string
		str    string
		maxLen int
		want   string
	}{
		{
			name:   "short string",
			str:    "hello",
			maxLen: 10,
			want:   "hello",
		},
		{
			name:   "exact length",
			str:    "hello",
			maxLen: 5,
			want:   "hello",
		},
		{
			name:   "truncated",
			str:    "hello world",
			maxLen: 8,
			want:   "hello w…",
		},
		{
			name:   "maxLen 1",
			str:    "hello",
			maxLen: 1,
			want:   "h",
		},
		{
			name:   "maxLen 0",
			str:    "hello",
			maxLen: 0,
			want:   "hello",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := settings.truncateString(tt.str, tt.maxLen)
			require.Equal(t, tt.want, got)
		})
	}
}
