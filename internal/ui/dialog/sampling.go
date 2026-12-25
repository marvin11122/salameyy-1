package dialog

import (
	"cmp"
	"fmt"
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

const (
	SamplingID              = "sampling"
	samplingDialogMaxWidth  = 90
	samplingDialogMaxHeight = 26
	samplingListMinHeight   = 10
)

type samplingEntrySpec struct {
	Section     string
	Key         string
	Title       string
	Description string
	Editable    bool
}

type samplingEntryView struct {
	samplingEntrySpec
	Value string
}

type Sampling struct {
	com    *common.Common
	help   help.Model
	input  textinput.Model
	edit   bool
	editID string

	selected int
	entries  []samplingEntryView

	keyMap struct {
		Up, Down, Left, Right, Select, Edit, Close key.Binding
	}
}

func NewSampling(com *common.Common) (*Sampling, error) {
	s := &Sampling{com: com}

	h := help.New()
	h.Styles = com.Styles.DialogHelpStyles()
	s.help = h

	s.input = textinput.New()
	s.input.SetVirtualCursor(false)
	s.input.SetStyles(com.Styles.TextInput)

	s.keyMap.Up = key.NewBinding(
		key.WithKeys("up", "k"),
		key.WithHelp("↑/k", "previous"),
	)
	s.keyMap.Down = key.NewBinding(
		key.WithKeys("down", "j"),
		key.WithHelp("↓/j", "next"),
	)
	s.keyMap.Left = key.NewBinding(
		key.WithKeys("left", "h"),
		key.WithHelp("←/h", "step"),
	)
	s.keyMap.Right = key.NewBinding(
		key.WithKeys("right", "l"),
		key.WithHelp("→/l", "step"),
	)
	s.keyMap.Select = key.NewBinding(
		key.WithKeys("enter", " "),
		key.WithHelp("enter", "edit/apply"),
	)
	s.keyMap.Edit = key.NewBinding(
		key.WithKeys("e"),
		key.WithHelp("e", "type value"),
	)
	closeKey := CloseKey
	closeKey.SetHelp("esc", "close")
	s.keyMap.Close = closeKey

	s.syncFromConfig()
	return s, nil
}

func (s *Sampling) ID() string { return SamplingID }

func (s *Sampling) HandleMsg(msg tea.Msg) Action {
	if s.edit {
		return s.handleEditMsg(msg)
	}
	s.syncFromConfig()

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, s.keyMap.Close):
			return ActionClose{}
		case key.Matches(msg, s.keyMap.Up):
			s.selected = max(0, s.selected-1)
		case key.Matches(msg, s.keyMap.Down):
			s.selected = min(len(s.entries)-1, s.selected+1)
		case key.Matches(msg, s.keyMap.Left):
			return s.stepSelected(-1)
		case key.Matches(msg, s.keyMap.Right):
			return s.stepSelected(1)
		case key.Matches(msg, s.keyMap.Edit):
			s.startEdit()
		case key.Matches(msg, s.keyMap.Select):
			if s.selectedEntry().Editable {
				s.startEdit()
				return nil
			}
			return s.stepSelected(1)
		}
	}
	return nil
}

func (s *Sampling) handleEditMsg(msg tea.Msg) Action {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, s.keyMap.Close):
			s.stopEdit()
			return nil
		case key.Matches(msg, s.keyMap.Select):
			value := strings.TrimSpace(s.input.Value())
			controlID := s.editID
			s.stopEdit()
			return ActionSetSamplingControlValue{
				ControlID: controlID,
				Value:     value,
			}
		default:
			var cmd tea.Cmd
			s.input, cmd = s.input.Update(msg)
			return ActionCmd{Cmd: cmd}
		}
	}
	return nil
}

func (s *Sampling) Draw(scr uv.Screen, area uv.Rectangle) *tea.Cursor {
	s.syncFromConfig()

	t := s.com.Styles
	width := max(0, min(samplingDialogMaxWidth, area.Dx()-t.Dialog.View.GetHorizontalBorderSize()))
	height := max(0, min(samplingDialogMaxHeight, area.Dy()-t.Dialog.View.GetVerticalBorderSize()))
	innerWidth := max(0, width-t.Dialog.View.GetHorizontalFrameSize())

	if s.edit {
		s.input.SetWidth(max(0, innerWidth-t.Dialog.InputPrompt.GetHorizontalFrameSize()-1))
	}

	rc := NewRenderContext(t, width)
	rc.Title = "Sampling Studio"
	rc.TitleInfo = t.Dialog.TitleAccent.Render(" direct")

	modelInfo := s.currentModelInfo(innerWidth)
	if modelInfo != "" {
		rc.AddPart(t.Subtle.Width(innerWidth).Render(modelInfo))
	}

	if s.edit {
		label := "set " + strings.ReplaceAll(s.editID, "_", " ")
		rc.AddPart(t.Dialog.InputPrompt.Render(label + ": " + s.input.View()))
	}

	contentHeight := height - t.Dialog.View.GetVerticalFrameSize() - t.Dialog.Title.GetVerticalFrameSize() - titleContentHeight - t.Dialog.HelpView.GetVerticalFrameSize()
	if s.edit {
		contentHeight -= t.Dialog.InputPrompt.GetVerticalFrameSize() + inputContentHeight
	}
	contentHeight = max(samplingListMinHeight, contentHeight)
	rc.AddPart(s.renderEntries(innerWidth, contentHeight))

	desc := s.selectedEntry().Description
	if desc != "" {
		rc.AddPart(t.Muted.Width(innerWidth).Render(desc))
	}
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

func (s *Sampling) ShortHelp() []key.Binding {
	if s.edit {
		return []key.Binding{s.keyMap.Select, s.keyMap.Close}
	}
	return []key.Binding{s.keyMap.Up, s.keyMap.Down, s.keyMap.Right, s.keyMap.Edit, s.keyMap.Close}
}

func (s *Sampling) FullHelp() [][]key.Binding {
	if s.edit {
		return [][]key.Binding{
			{s.keyMap.Select, s.keyMap.Close},
		}
	}
	return [][]key.Binding{
		{s.keyMap.Up, s.keyMap.Down, s.keyMap.Left, s.keyMap.Right},
		{s.keyMap.Select, s.keyMap.Edit, s.keyMap.Close},
	}
}

func (s *Sampling) stepSelected(dir int) Action {
	entry := s.selectedEntry()
	if entry.Key == "preset" {
		return s.stepPreset(dir)
	}
	return ActionCycleSamplingControl{ControlID: entry.Key}
}

func (s *Sampling) stepPreset(dir int) Action {
	presets := config.SamplingPresetIDs()
	current := config.CurrentSamplingPreset(s.currentModel())
	idx := 0
	for i, presetID := range presets {
		if presetID == current {
			idx = i
			break
		}
	}
	idx = (idx + dir + len(presets)) % len(presets)
	return ActionApplySamplingPreset{PresetID: presets[idx]}
}

func (s *Sampling) startEdit() {
	entry := s.selectedEntry()
	if !entry.Editable {
		return
	}
	s.edit = true
	s.editID = entry.Key
	s.input.Reset()
	s.input.SetValue(s.editValue(entry))
	s.input.CursorEnd()
	s.input.Focus()
}

func (s *Sampling) stopEdit() {
	s.edit = false
	s.editID = ""
	s.input.Blur()
}

func (s *Sampling) editValue(entry samplingEntryView) string {
	switch entry.Value {
	case "off", "auto":
		return ""
	default:
		return entry.Value
	}
}

func (s *Sampling) renderEntries(width, maxHeight int) string {
	if len(s.entries) == 0 {
		return s.com.Styles.Muted.Render("No sampling controls available")
	}

	start, end := s.visibleRange(max(1, maxHeight-1))
	lines := make([]string, 0, end-start+4)
	currentSection := ""
	for i := start; i < end; i++ {
		entry := s.entries[i]
		if entry.Section != currentSection {
			if len(lines) > 0 {
				lines = append(lines, "")
			}
			lines = append(lines, s.com.Styles.Section.Title.Render(strings.ToUpper(entry.Section)))
			currentSection = entry.Section
		}

		value := entry.Value
		valueWidth := min(18, max(10, width/4))
		titleWidth := max(12, width-valueWidth-4)
		line := fmt.Sprintf("%-*s %*s", titleWidth, entry.Title, valueWidth, value)

		style := s.com.Styles.Dialog.NormalItem
		if i == s.selected {
			style = s.com.Styles.Dialog.SelectedItem
		}
		lines = append(lines, style.Width(width).Render(line))
	}

	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func (s *Sampling) visibleRange(maxHeight int) (int, int) {
	if maxHeight <= 0 || len(s.entries) <= maxHeight {
		return 0, len(s.entries)
	}
	start := max(0, s.selected-maxHeight/2)
	end := min(len(s.entries), start+maxHeight)
	if end-start < maxHeight {
		start = max(0, end-maxHeight)
	}
	return start, end
}

func (s *Sampling) syncFromConfig() {
	labels := config.SamplingControlLabels(s.currentModel())
	currentPreset := config.CurrentSamplingPreset(s.currentModel())

	entries := make([]samplingEntryView, 0, len(samplingEntrySpecs))
	for _, spec := range samplingEntrySpecs {
		value := labels[spec.Key]
		if spec.Key == "preset" {
			value = currentPreset
		}
		entries = append(entries, samplingEntryView{
			samplingEntrySpec: spec,
			Value:             cmp.Or(value, "off"),
		})
	}
	s.entries = entries
	if s.selected >= len(s.entries) {
		s.selected = max(0, len(s.entries)-1)
	}
}

func (s *Sampling) currentModel() config.SelectedModel {
	cfg := s.com.Config()
	if cfg == nil {
		return config.SelectedModel{}
	}
	if agentCfg, ok := cfg.Agents[config.AgentCoder]; ok {
		if model, ok := cfg.Models[agentCfg.Model]; ok {
			return model
		}
	}
	return cfg.Models[config.SelectedModelTypeLarge]
}

func (s *Sampling) currentModelInfo(width int) string {
	model := s.currentModel()
	if model.Model == "" {
		return ""
	}
	summary := config.SamplingSummary(model)
	return lipgloss.NewStyle().Width(width).Render(model.Model + "  •  " + summary)
}

func (s *Sampling) selectedEntry() samplingEntryView {
	if len(s.entries) == 0 {
		return samplingEntryView{}
	}
	return s.entries[s.selected]
}

var samplingEntrySpecs = []samplingEntrySpec{
	{Section: "preset", Key: "preset", Title: "Preset", Description: "Load a named SALAMEY sampling profile.", Editable: false},
	{Section: "voice", Key: "verbosity", Title: "Verbosity", Description: "Controls how compact or maximal the response voice is.", Editable: false},
	{Section: "voice", Key: "response_style", Title: "Response Style", Description: "Bias output toward precise, exploratory, cinematic, or architectural responses.", Editable: false},
	{Section: "token field", Key: "temperature", Title: "Temperature", Description: "Direct entropy control. Type an exact value or nudge with arrows.", Editable: true},
	{Section: "token field", Key: "top_p", Title: "Top P", Description: "Nucleus sampling cut-off between 0 and 1.", Editable: true},
	{Section: "token field", Key: "top_k", Title: "Top K", Description: "Top-k token filter. 0 means provider default/off on most backends.", Editable: true},
	{Section: "token field", Key: "max_tokens", Title: "Max Tokens", Description: "Maximum output token cap for the active coding model.", Editable: true},
	{Section: "token field", Key: "repeat_penalty", Title: "Repeat Penalty", Description: "Optional repetition penalty. Use 'off' to clear.", Editable: true},
	{Section: "token field", Key: "min_p", Title: "Min P", Description: "Optional min-p threshold. Use 'off' to clear.", Editable: true},
	{Section: "token field", Key: "top_a", Title: "Top A", Description: "Optional top-a threshold. Use 'off' to clear.", Editable: true},
	{Section: "token field", Key: "seed", Title: "Seed", Description: "Optional deterministic seed. Use 'off' to clear.", Editable: true},
	{Section: "orchestration", Key: "parallel_tools", Title: "Parallel Tools", Description: "Set tool parallelism to on, off, or auto.", Editable: true},
	{Section: "orchestration", Key: "budget_tokens", Title: "Budget Tokens", Description: "Internal SALAMEY budget target for longer loops.", Editable: true},
	{Section: "orchestration", Key: "swarm_budget", Title: "Swarm Budget", Description: "Preferred number of parallel scout lanes.", Editable: true},
	{Section: "orchestration", Key: "self_reflect", Title: "Self Reflect", Description: "Run a self-critique pass before finalizing.", Editable: false},
	{Section: "orchestration", Key: "tool_loop", Title: "Tool Loop", Description: "Keep pushing for another tool pass before final response.", Editable: false},
	{Section: "orchestration", Key: "memory_lanes", Title: "Memory Lanes", Description: "Bias prompting toward retained context lanes.", Editable: false},
	{Section: "orchestration", Key: "live_diff", Title: "Live Diff", Description: "Prefer patch and diff-shaped execution.", Editable: false},
	{Section: "orchestration", Key: "provider_fallback", Title: "Provider Fallback", Description: "Allow fallback provider plans when a route fails.", Editable: false},
	{Section: "orchestration", Key: "speculative_patch", Title: "Speculative Patch", Description: "Bias toward speculative patch planning.", Editable: false},
	{Section: "orchestration", Key: "vector_hints", Title: "Vector Hints", Description: "Bias prompting toward retrieval and indexing hints.", Editable: false},
	{Section: "persona", Key: "physics_face", Title: "Physics Face", Description: "Enable the living spring face in the background.", Editable: false},
	{Section: "persona", Key: "think", Title: "Think", Description: "Toggle provider thinking mode when the active model supports it.", Editable: false},
}
