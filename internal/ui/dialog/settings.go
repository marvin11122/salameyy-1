package dialog

import (
	"fmt"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/salamey/salamey/internal/config"
	"github.com/salamey/salamey/internal/ui/common"
)

const SettingsID = "settings"

const settingsDialogMaxWidth = 84

// SettingTab represents a settings section tab.
type SettingTab int

const (
	TabProvider SettingTab = iota
	TabModel
	TabDisplay
	TabKeys
	TabGGUF
	TabCount // Total number of tabs
)

// String returns the string representation of the setting tab.
func (t SettingTab) String() string {
	switch t {
	case TabProvider:
		return "Provider"
	case TabModel:
		return "Model"
	case TabDisplay:
		return "Display"
	case TabKeys:
		return "Keys"
	case TabGGUF:
		return "GGUF"
	default:
		return "Unknown"
	}
}

// SettingItem represents a single setting item in the list.
type SettingItem struct {
	Key         string
	Title       string
	Description string
	Values      []SettingValue
	Selected    int
	Editable    bool
}

// SettingValue represents a possible value for a setting.
type SettingValue struct {
	Label string
	Value any
}

// Settings implements the Dialog interface for the settings dialog.
type Settings struct {
	com        *common.Common
	input      textinput.Model
	edit       bool
	editIndex  int
	currentTab SettingTab
	selected   int
	items      []SettingItem
	help       help.Model

	keyMap struct {
		Up      key.Binding
		Down    key.Binding
		Left    key.Binding
		Right   key.Binding
		Enter   key.Binding
		Edit    key.Binding
		Close   key.Binding
		TabNext key.Binding
		TabPrev key.Binding
	}
}

// NewSettings creates a new Settings dialog.
func NewSettings(com *common.Common) (*Settings, error) {
	s := &Settings{
		com:        com,
		currentTab: TabProvider,
		selected:   0,
	}

	h := help.New()
	h.Styles = com.Styles.DialogHelpStyles()
	s.help = h

	s.input = textinput.New()
	s.input.SetVirtualCursor(false)
	s.input.SetStyles(com.Styles.TextInput)

	s.keyMap.Up = key.NewBinding(
		key.WithKeys("up", "k"),
		key.WithHelp("↑/k", "up"),
	)
	s.keyMap.Down = key.NewBinding(
		key.WithKeys("down", "j"),
		key.WithHelp("↓/j", "down"),
	)
	s.keyMap.Left = key.NewBinding(
		key.WithKeys("left", "h"),
		key.WithHelp("←/h", "prev value"),
	)
	s.keyMap.Right = key.NewBinding(
		key.WithKeys("right", "l"),
		key.WithHelp("→/l", "next value"),
	)
	s.keyMap.Enter = key.NewBinding(
		key.WithKeys("enter", " "),
		key.WithHelp("enter", "select/toggle"),
	)
	s.keyMap.Edit = key.NewBinding(
		key.WithKeys("e"),
		key.WithHelp("e", "edit value"),
	)
	s.keyMap.Close = key.NewBinding(
		key.WithKeys("esc"),
		key.WithHelp("esc", "close"),
	)
	s.keyMap.TabNext = key.NewBinding(
		key.WithKeys("tab"),
		key.WithHelp("tab", "next tab"),
	)
	s.keyMap.TabPrev = key.NewBinding(
		key.WithKeys("shift+tab"),
		key.WithHelp("shift+tab", "prev tab"),
	)

	s.loadItems()
	return s, nil
}

// ID implements Dialog.
func (s *Settings) ID() string {
	return SettingsID
}

// HandleMsg implements Dialog.
func (s *Settings) HandleMsg(msg tea.Msg) Action {
	if s.edit {
		return s.handleEditMsg(msg)
	}

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, s.keyMap.Close):
			return ActionClose{}
		case key.Matches(msg, s.keyMap.TabNext):
			s.currentTab = (s.currentTab + 1) % TabCount
			s.selected = 0
			s.loadItems()
		case key.Matches(msg, s.keyMap.TabPrev):
			s.currentTab = (s.currentTab - 1 + TabCount) % TabCount
			s.selected = 0
			s.loadItems()
		case key.Matches(msg, s.keyMap.Up):
			if s.selected > 0 {
				s.selected--
			}
		case key.Matches(msg, s.keyMap.Down):
			if s.selected < len(s.items)-1 {
				s.selected++
			}
		case key.Matches(msg, s.keyMap.Left):
			return s.cycleValue(-1)
		case key.Matches(msg, s.keyMap.Right):
			return s.cycleValue(1)
		case key.Matches(msg, s.keyMap.Enter):
			return s.cycleValue(1)
		case key.Matches(msg, s.keyMap.Edit):
			s.startEdit()
		}
	}
	return nil
}

// Draw implements Dialog.
func (s *Settings) Draw(scr uv.Screen, area uv.Rectangle) *tea.Cursor {
	t := s.com.Styles
	width := max(0, min(settingsDialogMaxWidth, area.Dx()-t.Dialog.View.GetHorizontalBorderSize()))
	height := min(20, area.Dy()-t.Dialog.View.GetVerticalBorderSize())
	innerWidth := max(0, width-t.Dialog.View.GetHorizontalFrameSize())

	if s.edit {
		s.input.SetWidth(max(0, innerWidth-t.Dialog.InputPrompt.GetHorizontalFrameSize()-1))
	}

	rc := NewRenderContext(t, width)
	rc.Title = "Settings"
	rc.TitleInfo = s.renderTabBar()
	if s.edit {
		label := "Edit " + strings.ReplaceAll(s.items[s.editIndex].Key, "_", " ")
		rc.AddPart(t.Dialog.InputPrompt.Render(label + ": " + s.input.View()))
	}
	rc.AddPart(s.renderItems(innerWidth, height))
	rc.Help = s.help.View(s)

	view := rc.Render()
	if !s.edit {
		DrawCenter(scr, area, view)
		return nil
	}

	cur := InputCursor(t, s.input.Cursor())
	DrawCenterCursor(scr, area, view, cur)
	return cur
}

// ShortHelp returns the short help view.
func (s *Settings) ShortHelp() []key.Binding {
	if s.edit {
		return []key.Binding{s.keyMap.Enter, s.keyMap.Close}
	}
	return []key.Binding{
		s.keyMap.Up,
		s.keyMap.Down,
		s.keyMap.TabNext,
		s.keyMap.Edit,
		s.keyMap.Close,
	}
}

// FullHelp returns the full help view.
func (s *Settings) FullHelp() [][]key.Binding {
	if s.edit {
		return [][]key.Binding{
			{s.keyMap.Enter, s.keyMap.Close},
		}
	}
	return [][]key.Binding{
		{s.keyMap.Up, s.keyMap.Down, s.keyMap.Left, s.keyMap.Right},
		{s.keyMap.TabNext, s.keyMap.TabPrev, s.keyMap.Enter, s.keyMap.Edit, s.keyMap.Close},
	}
}

// handleEditMsg handles messages when in edit mode.
func (s *Settings) handleEditMsg(msg tea.Msg) Action {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, s.keyMap.Close):
			s.stopEdit()
			return nil
		case key.Matches(msg, s.keyMap.Enter):
			entry := s.items[s.editIndex]
			// model_path uses a file picker instead of text input.
			if entry.Key == "model_path" {
				s.stopEdit()
				return ActionOpenGGUFFIlePicker{}
			}
			value, err := s.parseEditValue(entry, s.input.Value())
			if err != nil {
				// Simple error handling - just ignore invalid input for now
				s.stopEdit()
				return nil
			}
			s.items[s.editIndex].Values = []SettingValue{
				{Label: fmt.Sprint(value), Value: value},
			}
			s.items[s.editIndex].Selected = 0
			s.stopEdit()
			return ActionUpdateTUISetting{Key: entry.Key, Value: value}
		default:
			var cmd tea.Cmd
			s.input, cmd = s.input.Update(msg)
			return ActionCmd{Cmd: cmd}
		}
	}
	return nil
}

// cycleValue cycles through the values of the selected item.
func (s *Settings) cycleValue(dir int) Action {
	if len(s.items) == 0 {
		return nil
	}
	entry := &s.items[s.selected]
	if len(entry.Values) <= 1 {
		return nil
	}
	entry.Selected = (entry.Selected + dir + len(entry.Values)) % len(entry.Values)
	value := entry.Values[entry.Selected].Value
	return ActionUpdateTUISetting{Key: entry.Key, Value: value}
}

// startEdit enters edit mode for the selected item.
func (s *Settings) startEdit() {
	if s.selected >= len(s.items) {
		return
	}
	entry := s.items[s.selected]
	if !entry.Editable {
		return
	}
	s.edit = true
	s.editIndex = s.selected
	s.input.Reset()
	if entry.Selected >= 0 && entry.Selected < len(entry.Values) {
		s.input.SetValue(fmt.Sprint(entry.Values[entry.Selected].Value))
	}
	s.input.CursorEnd()
	s.input.Focus()
}

// stopEdit exits edit mode.
func (s *Settings) stopEdit() {
	s.edit = false
	s.editIndex = -1
	s.input.Blur()
}

// renderTabBar renders the tab bar.
func (s *Settings) renderTabBar() string {
	t := s.com.Styles
	var tabs []string
	for i := 0; i < int(TabCount); i++ {
		tab := SettingTab(i)
		style := t.Dialog.SecondaryText
		if tab == s.currentTab {
			style = t.Dialog.TitleAccent
		}
		tabs = append(tabs, style.Render(tab.String()))
	}
	return strings.Join(tabs, " │ ")
}

// renderItems renders the list of settings items.
func (s *Settings) renderItems(width, height int) string {
	t := s.com.Styles
	var lines []string
	for i, item := range s.items {
		value := ""
		if item.Selected >= 0 && item.Selected < len(item.Values) {
			value = item.Values[item.Selected].Label
		}
		row := s.formatItem(item.Title, value, width)
		style := t.Dialog.NormalItem
		if i == s.selected {
			style = t.Dialog.SelectedItem
		}
		lines = append(lines, style.Width(max(0, width-style.GetHorizontalFrameSize())).Render(row))
		if item.Description != "" {
			descStyle := t.Muted.PaddingLeft(2)
			if i == s.selected {
				descStyle = t.Subtle.PaddingLeft(2)
			}
			lines = append(lines, descStyle.Width(max(0, width-2)).Render(item.Description))
		}
	}
	if len(s.items) == 0 {
		lines = append(lines, t.Muted.Render("No settings available"))
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

// formatItem formats a setting item for display.
func (s *Settings) formatItem(title, value string, width int) string {
	if width <= 30 {
		return lipgloss.JoinVertical(
			lipgloss.Left,
			s.truncateString(title, width),
			"  "+s.truncateString(value, width-2),
		)
	}
	valueWidth := min(18, max(8, width/4))
	titleWidth := max(12, width-valueWidth-4)
	return fmt.Sprintf(
		"%-*s %*s",
		titleWidth,
		s.truncateString(title, titleWidth),
		valueWidth,
		s.truncateString(value, valueWidth),
	)
}

// truncateString truncates a string to fit within maxLen.
func (s *Settings) truncateString(str string, maxLen int) string {
	if maxLen <= 0 || len(str) <= maxLen {
		return str
	}
	if maxLen < 2 {
		return str[:maxLen]
	}
	return str[:maxLen-1] + "…"
}

// loadItems loads the settings items based on the current tab.
func (s *Settings) loadItems() {
	s.items = nil
	cfg := s.com.Config()
	if cfg == nil {
		return
	}

	switch s.currentTab {
	case TabProvider:
		s.loadProviderItems(cfg)
	case TabModel:
		s.loadModelItems(cfg)
	case TabDisplay:
		s.loadDisplayItems(cfg)
	case TabKeys:
		s.loadKeyItems(cfg)
	case TabGGUF:
		s.loadGGUFItems(cfg)
	}
}

// loadProviderItems loads provider settings items.
func (s *Settings) loadProviderItems(cfg *config.Config) {
	// Add a simple provider selection
	s.items = append(s.items, SettingItem{
		Key:         "default_provider",
		Title:       "Default Provider",
		Description: "Select the default LLM provider.",
		Values: []SettingValue{
			{Label: "anthropic", Value: "anthropic"},
			{Label: "openai", Value: "openai"},
			{Label: "gemini", Value: "gemini"},
			{Label: "hyper", Value: "hyper"},
		},
		Selected: 0,
		Editable: false,
	})
}

// loadModelItems loads model settings items.
func (s *Settings) loadModelItems(cfg *config.Config) {
	// Add model type selection
	s.items = append(s.items, SettingItem{
		Key:         "default_model_type",
		Title:       "Default Model Type",
		Description: "Select which model type to use for new sessions.",
		Values: []SettingValue{
			{Label: "Large", Value: "large"},
			{Label: "Small", Value: "small"},
		},
		Selected: 0,
		Editable: false,
	})

	// Temperature
	s.items = append(s.items, SettingItem{
		Key:         "temperature",
		Title:       "Temperature",
		Description: "Sampling temperature for model responses (0.0-2.0).",
		Editable:    true,
		Values: []SettingValue{
			{Label: "0.0", Value: 0.0},
			{Label: "0.5", Value: 0.5},
			{Label: "0.7", Value: 0.7},
			{Label: "1.0", Value: 1.0},
			{Label: "1.5", Value: 1.5},
			{Label: "2.0", Value: 2.0},
		},
		Selected: 2,
	})

	// Context Size
	s.items = append(s.items, SettingItem{
		Key:         "context_size",
		Title:       "Context Size",
		Description: "Maximum context window size for model inputs.",
		Editable:    true,
		Values: []SettingValue{
			{Label: "2048", Value: 2048},
			{Label: "4096", Value: 4096},
			{Label: "8192", Value: 8192},
			{Label: "16384", Value: 16384},
			{Label: "32768", Value: 32768},
		},
		Selected: 1,
	})
}

// loadDisplayItems loads display settings items.
func (s *Settings) loadDisplayItems(cfg *config.Config) {
	// Layout Mode
	s.items = append(s.items, SettingItem{
		Key:         "layout_mode",
		Title:       "Layout",
		Description: "Switch between the SALAMEY forge shell and the atlas shell.",
		Values: []SettingValue{
			// Keep the legacy value for existing configuration files.
			{Label: "forge", Value: "crush"},
			{Label: "atlas", Value: "atlas"},
		},
		Selected: 0,
		Editable: false,
	})

	// UI Density
	s.items = append(s.items, SettingItem{
		Key:         "ui_density",
		Title:       "Density",
		Description: "Adjust sidebar width and dock height pressure.",
		Values: []SettingValue{
			{Label: "compact", Value: "compact"},
			{Label: "comfortable", Value: "comfortable"},
			{Label: "spacious", Value: "spacious"},
		},
		Selected: 1,
		Editable: false,
	})

	// Compact Mode
	s.items = append(s.items, SettingItem{
		Key:         "compact_mode",
		Title:       "Compact Mode",
		Description: "Force the condensed layout regardless of terminal width.",
		Values: []SettingValue{
			{Label: "off", Value: false},
			{Label: "on", Value: true},
		},
		Selected: 0,
		Editable: false,
	})

	// Show Sidebar
	s.items = append(s.items, SettingItem{
		Key:         "show_sidebar",
		Title:       "Sidebar",
		Description: "Show or hide the session rail in non-compact shells.",
		Values: []SettingValue{
			{Label: "off", Value: false},
			{Label: "on", Value: true},
		},
		Selected: 1,
		Editable: false,
	})

	// Animation Speed
	s.items = append(s.items, SettingItem{
		Key:         "animation_speed",
		Title:       "Animation",
		Description: "Drive face/background motion intensity and tick rate.",
		Values: []SettingValue{
			{Label: "off", Value: "off"},
			{Label: "slow", Value: "slow"},
			{Label: "medium", Value: "medium"},
			{Label: "fast", Value: "fast"},
		},
		Selected: 2,
		Editable: false,
	})

	// Theme
	s.items = append(s.items, SettingItem{
		Key:         "theme",
		Title:       "Theme",
		Description: "Visual theme for the TUI interface.",
		Editable:    true,
		Values: []SettingValue{
			{Label: "default", Value: "default"},
		},
		Selected: 0,
	})
}

// loadKeyItems loads keybinding settings items.
func (s *Settings) loadKeyItems(cfg *config.Config) {
	// Cursor Style
	s.items = append(s.items, SettingItem{
		Key:         "cursor_style",
		Title:       "Cursor Style",
		Description: "Persist the preferred cursor style for future editor passes.",
		Values: []SettingValue{
			{Label: "block", Value: "block"},
			{Label: "underline", Value: "underline"},
			{Label: "beam", Value: "beam"},
		},
		Selected: 0,
		Editable: false,
	})

	// Scrollback Lines
	s.items = append(s.items, SettingItem{
		Key:         "scrollback_lines",
		Title:       "Scrollback",
		Description: "Persist the preferred editor/chat scrollback capacity.",
		Editable:    true,
		Values: []SettingValue{
			{Label: "2000", Value: 2000},
			{Label: "5000", Value: 5000},
			{Label: "10000", Value: 10000},
			{Label: "20000", Value: 20000},
		},
		Selected: 2,
	})

	// Show Key Hints
	s.items = append(s.items, SettingItem{
		Key:         "show_keyhints",
		Title:       "Key Hints",
		Description: "Show or hide the bottom keyboard help strip.",
		Values: []SettingValue{
			{Label: "off", Value: false},
			{Label: "on", Value: true},
		},
		Selected: 1,
		Editable: false,
	})

	// Diff Mode
	s.items = append(s.items, SettingItem{
		Key:         "diff_mode",
		Title:       "Diff View",
		Description: "Default diff presentation in permission and review flows.",
		Values: []SettingValue{
			{Label: "unified", Value: "unified"},
			{Label: "split", Value: "split"},
		},
		Selected: 0,
		Editable: false,
	})
}

// loadGGUFItems loads GGUF settings items.
func (s *Settings) loadGGUFItems(cfg *config.Config) {
	var ll *config.LlamaCPPOptions
	if cfg != nil && cfg.Options != nil {
		ll = cfg.Options.LlamaCPP
	}
	curModel := ""
	curGPU := 0
	curThreads := 0
	curCtx := 4096
	curAutoStart := false
	curFlash := false
	if ll != nil {
		curModel = strings.TrimSpace(ll.Model)
		curGPU = ll.GPULayers
		curThreads = ll.Threads
		if ll.ContextSize > 0 {
			curCtx = ll.ContextSize
		}
		curAutoStart = ll.AutoStart
		if ll.FlashAttention != nil {
			curFlash = *ll.FlashAttention
		}
	}

	// Model Path
	s.items = append(s.items, SettingItem{
		Key:         "model_path",
		Title:       "Model Path",
		Description: "Path to the GGUF model file.",
		Editable:    true,
		Values: []SettingValue{
			{Label: curModel, Value: curModel},
		},
		Selected: 0,
	})

	// GPU Layers
	s.items = append(s.items, SettingItem{
		Key:         "gpu_layers",
		Title:       "GPU Layers",
		Description: "Number of layers to offload to GPU.",
		Editable:    true,
		Values: []SettingValue{
			{Label: "0", Value: 0},
			{Label: "10", Value: 10},
			{Label: "20", Value: 20},
			{Label: "30", Value: 30},
			{Label: "40", Value: 40},
			{Label: "50", Value: 50},
			{Label: "99", Value: 99},
		},
		Selected: indexOfInt([]int{0, 10, 20, 30, 40, 50, 99}, curGPU),
	})

	// CPU Threads
	s.items = append(s.items, SettingItem{
		Key:         "threads",
		Title:       "CPU Threads",
		Description: "Number of CPU threads for inference.",
		Editable:    true,
		Values: []SettingValue{
			{Label: "0", Value: 0},
			{Label: "2", Value: 2},
			{Label: "4", Value: 4},
			{Label: "8", Value: 8},
			{Label: "16", Value: 16},
		},
		Selected: indexOfInt([]int{0, 2, 4, 8, 16}, curThreads),
	})

	// Context Size (GGUF)
	s.items = append(s.items, SettingItem{
		Key:         "context_size_gguf",
		Title:       "GGUF Context Size",
		Description: "Context size for local llama.cpp server.",
		Editable:    true,
		Values: []SettingValue{
			{Label: "2048", Value: 2048},
			{Label: "4096", Value: 4096},
			{Label: "8192", Value: 8192},
			{Label: "16384", Value: 16384},
			{Label: "32768", Value: 32768},
		},
		Selected: indexOfInt([]int{2048, 4096, 8192, 16384, 32768}, curCtx),
	})

	// Auto Start
	autoIdx := 0
	if curAutoStart {
		autoIdx = 1
	}
	s.items = append(s.items, SettingItem{
		Key:         "auto_start",
		Title:       "Auto Start",
		Description: "Automatically launch llama.cpp when local endpoint is unavailable.",
		Values: []SettingValue{
			{Label: "off", Value: false},
			{Label: "on", Value: true},
		},
		Selected: autoIdx,
		Editable: false,
	})

	// Flash Attention
	flashIdx := 0
	if curFlash {
		flashIdx = 1
	}
	s.items = append(s.items, SettingItem{
		Key:         "flash_attention",
		Title:       "Flash Attention",
		Description: "Enable flash attention for faster inference.",
		Values: []SettingValue{
			{Label: "off", Value: false},
			{Label: "on", Value: true},
		},
		Selected: flashIdx,
		Editable: false,
	})
}

func indexOfInt(haystack []int, needle int) int {
	for i, v := range haystack {
		if v == needle {
			return i
		}
	}
	return 0
}

// parseEditValue parses an edited value string.
func (s *Settings) parseEditValue(entry SettingItem, raw string) (any, error) {
	raw = strings.TrimSpace(raw)
	switch entry.Key {
	case "scrollback_lines":
		if raw == "" {
			return 10000, nil
		}
		value, err := strconv.Atoi(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid scrollback value %q", raw)
		}
		if value < 100 {
			return nil, fmt.Errorf("scrollback must be at least 100")
		}
		return value, nil
	case "temperature":
		if raw == "" {
			return 0.7, nil
		}
		value, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid temperature value %q", raw)
		}
		if value < 0 || value > 2 {
			return nil, fmt.Errorf("temperature must be between 0 and 2")
		}
		return value, nil
	case "context_size", "context_size_gguf":
		if raw == "" {
			return 4096, nil
		}
		value, err := strconv.Atoi(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid context size value %q", raw)
		}
		if value < 512 {
			return nil, fmt.Errorf("context size must be at least 512")
		}
		return value, nil
	case "gpu_layers":
		if raw == "" {
			return 0, nil
		}
		value, err := strconv.Atoi(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid GPU layers value %q", raw)
		}
		if value < 0 {
			return nil, fmt.Errorf("GPU layers must be non-negative")
		}
		return value, nil
	case "threads":
		if raw == "" {
			return 0, nil
		}
		value, err := strconv.Atoi(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid threads value %q", raw)
		}
		if value < 0 {
			return nil, fmt.Errorf("threads must be non-negative")
		}
		return value, nil
	default:
		// For other fields (like theme, model_path), just return the string
		return raw, nil
	}
}
