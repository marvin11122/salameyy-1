package dialog

import (
	"fmt"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/salamey/salamey/internal/ui/styles"
)

const DisplayID = "display"

const (
	displayDialogMaxWidth = 60
	defaultFontSize       = 14
	minFontSize           = 8
	maxFontSize           = 32
)

// Theme represents the display theme.
type Theme string

const (
	ThemeDark  Theme = "dark"
	ThemeLight Theme = "light"
)

// DisplaySettings holds all display-related settings.
type DisplaySettings struct {
	Theme       Theme
	Animation   bool
	CompactMode bool
	FontSize    int
}

// displaySettingEntry represents a single setting in the display dialog.
type displaySettingEntry struct {
	Key         string
	Title       string
	Description string
	Editable    bool
	Values      []displayValue
	Selected    int
}

// displayValue represents a selectable value for a setting.
type displayValue struct {
	Label string
	Value interface{}
}

// Display implements the display settings dialog.
type Display struct {
	styles   *styles.Styles
	help     help.Model
	edit     bool
	editID   string
	input    string
	settings DisplaySettings
	entries  []displaySettingEntry
	selected int
	keyMap   struct {
		Up, Down, Left, Right, Select, Edit, Close key.Binding
	}
}

var _ Dialog = (*Display)(nil)

// NewDisplay creates a new display settings dialog.
func NewDisplay(st *styles.Styles) *Display {
	d := &Display{
		styles: st,
		settings: DisplaySettings{
			Theme:       ThemeDark,
			Animation:   true,
			CompactMode: false,
			FontSize:    defaultFontSize,
		},
	}

	h := help.New()
	h.Styles = st.DialogHelpStyles()
	d.help = h

	d.keyMap.Up = key.NewBinding(
		key.WithKeys("up", "k"),
		key.WithHelp("↑/k", "up"),
	)
	d.keyMap.Down = key.NewBinding(
		key.WithKeys("down", "j"),
		key.WithHelp("↓/j", "down"),
	)
	d.keyMap.Left = key.NewBinding(
		key.WithKeys("left", "h"),
		key.WithHelp("←/h", "prev"),
	)
	d.keyMap.Right = key.NewBinding(
		key.WithKeys("right", "l"),
		key.WithHelp("→/l", "next"),
	)
	d.keyMap.Select = key.NewBinding(
		key.WithKeys("enter", " "),
		key.WithHelp("enter", "apply"),
	)
	d.keyMap.Edit = key.NewBinding(
		key.WithKeys("e"),
		key.WithHelp("e", "edit"),
	)
	closeKey := CloseKey
	closeKey.SetHelp("esc", "close")
	d.keyMap.Close = closeKey

	d.buildEntries()
	return d
}

// ID returns the dialog identifier.
func (d *Display) ID() string { return DisplayID }

// HandleMsg processes incoming messages.
func (d *Display) HandleMsg(msg tea.Msg) Action {
	if d.edit {
		return d.handleEditMsg(msg)
	}

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, d.keyMap.Close):
			return ActionClose{}
		case key.Matches(msg, d.keyMap.Up):
			d.selected = max(0, d.selected-1)
		case key.Matches(msg, d.keyMap.Down):
			d.selected = min(len(d.entries)-1, d.selected+1)
		case key.Matches(msg, d.keyMap.Left):
			return d.cycle(-1)
		case key.Matches(msg, d.keyMap.Right):
			return d.cycle(1)
		case key.Matches(msg, d.keyMap.Edit):
			d.startEdit()
		case key.Matches(msg, d.keyMap.Select):
			return d.cycle(1)
		}
	}
	return nil
}

// handleEditMsg handles messages when in edit mode.
func (d *Display) handleEditMsg(msg tea.Msg) Action {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, d.keyMap.Close):
			d.stopEdit()
			return nil
		case key.Matches(msg, d.keyMap.Select):
			d.applyEdit()
			d.stopEdit()
			return nil
		case msg.String() == "backspace":
			if len(d.input) > 0 {
				d.input = d.input[:len(d.input)-1]
			}
		case msg.String() == "delete":
			d.input = ""
		case msg.String() == "enter":
			d.applyEdit()
			d.stopEdit()
			return nil
		default:
			if len(msg.String()) == 1 {
				d.input += msg.String()
			}
		}
	}
	return nil
}

// Draw renders the dialog.
func (d *Display) Draw(scr uv.Screen, area uv.Rectangle) *tea.Cursor {
	t := d.styles
	width := max(0, min(displayDialogMaxWidth, area.Dx()-t.Dialog.View.GetHorizontalBorderSize()))
	innerWidth := max(0, width-t.Dialog.View.GetHorizontalFrameSize())

	rc := NewRenderContext(t, width)
	rc.Title = "Display"

	if d.edit {
		label := "set " + strings.ReplaceAll(d.editID, "_", " ")
		rc.AddPart(t.Dialog.InputPrompt.Render(label + ": " + d.input + "█"))
	}

	rc.AddPart(d.renderEntries(innerWidth))
	rc.Help = d.help.View(d)

	view := rc.Render()
	DrawCenter(scr, area, view)
	return nil
}

// ShortHelp returns the short help bindings.
func (d *Display) ShortHelp() []key.Binding {
	if d.edit {
		return []key.Binding{d.keyMap.Select, d.keyMap.Close}
	}
	return []key.Binding{d.keyMap.Up, d.keyMap.Down, d.keyMap.Right, d.keyMap.Edit, d.keyMap.Close}
}

// FullHelp returns the full help bindings.
func (d *Display) FullHelp() [][]key.Binding {
	if d.edit {
		return [][]key.Binding{
			{d.keyMap.Select, d.keyMap.Close},
		}
	}
	return [][]key.Binding{
		{d.keyMap.Up, d.keyMap.Down, d.keyMap.Left, d.keyMap.Right},
		{d.keyMap.Select, d.keyMap.Edit, d.keyMap.Close},
	}
}

// cycle cycles through values for the selected setting.
func (d *Display) cycle(dir int) Action {
	if len(d.entries) == 0 {
		return nil
	}
	entry := &d.entries[d.selected]
	if len(entry.Values) == 0 {
		return nil
	}
	entry.Selected = (entry.Selected + dir + len(entry.Values)) % len(entry.Values)
	return d.applySetting(entry)
}

// startEdit enters edit mode for the selected setting.
func (d *Display) startEdit() {
	entry := d.selectedEntry()
	if !entry.Editable {
		return
	}
	d.edit = true
	d.editID = entry.Key
	d.input = d.editValue(entry)
}

// stopEdit exits edit mode.
func (d *Display) stopEdit() {
	d.edit = false
	d.editID = ""
	d.input = ""
}

// applyEdit applies the edited value.
func (d *Display) applyEdit() {
	entry := d.selectedEntry()
	if !entry.Editable {
		return
	}

	value, err := d.parseEditValue(entry, d.input)
	if err != nil {
		return
	}

	d.applySettingValue(entry.Key, value)
}

// selectedEntry returns the currently selected setting entry.
func (d *Display) selectedEntry() displaySettingEntry {
	if len(d.entries) == 0 {
		return displaySettingEntry{}
	}
	return d.entries[d.selected]
}

// editValue returns the current edit value for an entry.
func (d *Display) editValue(entry displaySettingEntry) string {
	if len(entry.Values) == 0 || entry.Selected < 0 || entry.Selected >= len(entry.Values) {
		return ""
	}
	return fmt.Sprint(entry.Values[entry.Selected].Value)
}

// parseEditValue parses the edited value string.
func (d *Display) parseEditValue(entry displaySettingEntry, raw string) (interface{}, error) {
	raw = strings.TrimSpace(raw)
	switch entry.Key {
	case "font_size":
		if raw == "" {
			return defaultFontSize, nil
		}
		value, err := strconv.Atoi(raw)
		if err != nil {
			return nil, fmt.Errorf("invalid font size: %q", raw)
		}
		if value < minFontSize || value > maxFontSize {
			return nil, fmt.Errorf("font size must be between %d and %d", minFontSize, maxFontSize)
		}
		return value, nil
	default:
		return raw, nil
	}
}

// applySetting applies a setting change from entry.
func (d *Display) applySetting(entry *displaySettingEntry) Action {
	if len(entry.Values) == 0 || entry.Selected < 0 || entry.Selected >= len(entry.Values) {
		return nil
	}
	value := entry.Values[entry.Selected].Value
	d.applySettingValue(entry.Key, value)
	return ActionUpdateTUISetting{Key: entry.Key, Value: value}
}

// applySettingValue updates the internal settings state.
func (d *Display) applySettingValue(key string, value interface{}) {
	switch key {
	case "theme":
		if v, ok := value.(Theme); ok {
			d.settings.Theme = v
		}
	case "animation":
		if v, ok := value.(bool); ok {
			d.settings.Animation = v
		}
	case "compact_mode":
		if v, ok := value.(bool); ok {
			d.settings.CompactMode = v
		}
	case "font_size":
		if v, ok := value.(int); ok {
			d.settings.FontSize = v
		}
	}
	d.syncSelections()
}

// syncSelections updates the selected indices to match current settings.
func (d *Display) syncSelections() {
	for i := range d.entries {
		entry := &d.entries[i]
		switch entry.Key {
		case "theme":
			entry.Selected = d.findValueIndex(entry.Values, string(d.settings.Theme))
		case "animation":
			entry.Selected = d.findBoolIndex(d.settings.Animation)
		case "compact_mode":
			entry.Selected = d.findBoolIndex(d.settings.CompactMode)
		case "font_size":
			entry.Selected = d.findValueIndex(entry.Values, d.settings.FontSize)
		}
	}
}

// findValueIndex finds the index of a value in entry values.
func (d *Display) findValueIndex(values []displayValue, value interface{}) int {
	for i, v := range values {
		if fmt.Sprint(v.Value) == fmt.Sprint(value) {
			return i
		}
	}
	return 0
}

// findBoolIndex returns 1 for true, 0 for false.
func (d *Display) findBoolIndex(v bool) int {
	if v {
		return 1
	}
	return 0
}

// buildEntries constructs the setting entries.
func (d *Display) buildEntries() {
	d.entries = []displaySettingEntry{
		{
			Key:         "theme",
			Title:       "Theme",
			Description: "Choose between dark and light theme.",
			Values: []displayValue{
				{Label: "dark", Value: ThemeDark},
				{Label: "light", Value: ThemeLight},
			},
			Selected: 0,
		},
		{
			Key:         "animation",
			Title:       "Animation",
			Description: "Enable or disable animations.",
			Values: []displayValue{
				{Label: "off", Value: false},
				{Label: "on", Value: true},
			},
			Selected: 1,
		},
		{
			Key:         "compact_mode",
			Title:       "Compact Mode",
			Description: "Reduce spacing and padding for a denser interface.",
			Values: []displayValue{
				{Label: "off", Value: false},
				{Label: "on", Value: true},
			},
			Selected: 0,
		},
		{
			Key:         "font_size",
			Title:       "Font Size",
			Description: fmt.Sprintf("Adjust the base font size (%d-%d).", minFontSize, maxFontSize),
			Editable:    true,
			Values: []displayValue{
				{Label: "12", Value: 12},
				{Label: "14", Value: 14},
				{Label: "16", Value: 16},
				{Label: "18", Value: 18},
				{Label: "20", Value: 20},
				{Label: "24", Value: 24},
				{Label: "28", Value: 28},
				{Label: "32", Value: 32},
			},
			Selected: 1,
		},
	}
}

// renderEntries renders all setting entries.
func (d *Display) renderEntries(width int) string {
	t := d.styles
	var lines []string

	for i, entry := range d.entries {
		value := ""
		if len(entry.Values) > 0 && entry.Selected >= 0 && entry.Selected < len(entry.Values) {
			value = entry.Values[entry.Selected].Label
		}

		row := displayEntryLine(entry.Title, value, width)
		style := t.Dialog.NormalItem
		descStyle := t.Muted.PaddingLeft(2)

		if i == d.selected {
			style = t.Dialog.SelectedItem
			descStyle = t.Subtle.PaddingLeft(2)
		}

		lines = append(lines, style.Width(max(0, width-style.GetHorizontalFrameSize())).Render(row))
		lines = append(lines, descStyle.Width(max(0, width-2)).Render(entry.Description))
	}

	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

// displayEntryLine formats a setting entry line with title and value.
func displayEntryLine(title, value string, width int) string {
	if width <= 28 {
		return lipgloss.JoinVertical(
			lipgloss.Left,
			compactDisplayString(title, max(6, width)),
			"  "+compactDisplayString(value, max(6, width-2)),
		)
	}
	valueWidth := min(18, max(8, width/4))
	titleWidth := max(12, width-valueWidth-4)
	return fmt.Sprintf(
		"%-*s %*s",
		titleWidth,
		compactDisplayString(title, titleWidth),
		valueWidth,
		compactDisplayString(value, valueWidth),
	)
}

// compactDisplayString truncates a string to fit within maxLen.
func compactDisplayString(s string, maxLen int) string {
	s = strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	if maxLen <= 0 || len(s) <= maxLen {
		return s
	}
	if maxLen < 2 {
		return s[:maxLen]
	}
	return s[:maxLen-1] + "…"
}

// GetSettings returns the current display settings.
func (d *Display) GetSettings() DisplaySettings {
	return d.settings
}

// SetSettings updates the display settings.
func (d *Display) SetSettings(settings DisplaySettings) {
	d.settings = settings
	d.syncSelections()
}
