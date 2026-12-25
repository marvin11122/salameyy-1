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
	PromptForgeID              = "prompt_forge"
	promptForgeDialogMaxWidth  = 96
	promptForgeDialogMaxHeight = 28
)

type promptForgeEntrySpec struct {
	Section     string
	Key         string
	Title       string
	Description string
	Editable    bool
}

type promptForgeEntryView struct {
	promptForgeEntrySpec
	Value string
}

type PromptForge struct {
	com    *common.Common
	help   help.Model
	input  textinput.Model
	edit   bool
	editID string

	selected int
	entries  []promptForgeEntryView
}

func NewPromptForge(com *common.Common) (*PromptForge, error) {
	p := &PromptForge{com: com}
	h := help.New()
	h.Styles = com.Styles.DialogHelpStyles()
	p.help = h

	p.input = textinput.New()
	p.input.SetVirtualCursor(false)
	p.input.SetStyles(com.Styles.TextInput)
	p.syncFromConfig()
	return p, nil
}

func (p *PromptForge) ID() string { return PromptForgeID }

func (p *PromptForge) HandleMsg(msg tea.Msg) Action {
	if p.edit {
		return p.handleEditMsg(msg)
	}
	p.syncFromConfig()

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, CloseKey):
			return ActionClose{}
		case key.Matches(msg, key.NewBinding(key.WithKeys("up", "k"))):
			p.selected = max(0, p.selected-1)
		case key.Matches(msg, key.NewBinding(key.WithKeys("down", "j"))):
			p.selected = min(len(p.entries)-1, p.selected+1)
		case key.Matches(msg, key.NewBinding(key.WithKeys("left", "h"))):
			return p.stepSelected(-1)
		case key.Matches(msg, key.NewBinding(key.WithKeys("right", "l"))):
			return p.stepSelected(1)
		case key.Matches(msg, key.NewBinding(key.WithKeys("e"))):
			p.startEdit()
		case key.Matches(msg, key.NewBinding(key.WithKeys("enter", " "))):
			if p.selectedEntry().Editable {
				p.startEdit()
				return nil
			}
			return p.stepSelected(1)
		}
	}
	return nil
}

func (p *PromptForge) handleEditMsg(msg tea.Msg) Action {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, CloseKey):
			p.stopEdit()
			return nil
		case key.Matches(msg, key.NewBinding(key.WithKeys("enter"))):
			value := strings.TrimSpace(p.input.Value())
			key := p.editID
			p.stopEdit()
			return ActionSetDeveloperPromptField{Key: key, Value: value}
		default:
			var cmd tea.Cmd
			p.input, cmd = p.input.Update(msg)
			return ActionCmd{Cmd: cmd}
		}
	}
	return nil
}

func (p *PromptForge) Draw(scr uv.Screen, area uv.Rectangle) *tea.Cursor {
	p.syncFromConfig()

	t := p.com.Styles
	width := max(0, min(promptForgeDialogMaxWidth, area.Dx()-t.Dialog.View.GetHorizontalBorderSize()))
	height := max(0, min(promptForgeDialogMaxHeight, area.Dy()-t.Dialog.View.GetVerticalBorderSize()))
	innerWidth := max(0, width-t.Dialog.View.GetHorizontalFrameSize())

	if p.edit {
		p.input.SetWidth(max(0, innerWidth-t.Dialog.InputPrompt.GetHorizontalFrameSize()-1))
	}

	rc := NewRenderContext(t, width)
	rc.Title = "Prompt Forge"
	rc.TitleInfo = t.Dialog.TitleAccent.Render(" developer")
	rc.AddPart(t.Subtle.Width(innerWidth).Render(p.summaryLine()))
	panelWidth := max(0, innerWidth-t.Dialog.ContentPanel.GetHorizontalFrameSize())
	rc.AddPart(t.Dialog.ContentPanel.Width(panelWidth).Render(p.profileSnapshot(panelWidth)))

	if p.edit {
		label := "set " + strings.ReplaceAll(p.editID, "_", " ")
		rc.AddPart(t.Dialog.InputPrompt.Render(label + ": " + p.input.View()))
	}

	contentHeight := height - t.Dialog.View.GetVerticalFrameSize() - t.Dialog.Title.GetVerticalFrameSize() - titleContentHeight - t.Dialog.HelpView.GetVerticalFrameSize()
	if p.edit {
		contentHeight -= t.Dialog.InputPrompt.GetVerticalFrameSize() + inputContentHeight
	}
	contentHeight = max(10, contentHeight)
	rc.AddPart(p.renderEntries(innerWidth, contentHeight))
	rc.AddPart(t.Muted.Width(innerWidth).Render(p.selectedEntry().Description))
	rc.Help = p.help.View(p)

	view := rc.Render()
	if !p.edit {
		DrawCenter(scr, area, view)
		return nil
	}
	cur := InputCursor(t, p.input.Cursor())
	DrawCenterCursor(scr, area, view, cur)
	return cur
}

func (p *PromptForge) ShortHelp() []key.Binding {
	if p.edit {
		return []key.Binding{
			key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "save")),
			key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel")),
		}
	}
	return []key.Binding{
		key.NewBinding(key.WithKeys("up", "down"), key.WithHelp("↑/↓", "choose")),
		key.NewBinding(key.WithKeys("right"), key.WithHelp("→", "step")),
		key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "type")),
		key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "close")),
	}
}

func (p *PromptForge) FullHelp() [][]key.Binding {
	return [][]key.Binding{p.ShortHelp()}
}

func (p *PromptForge) syncFromConfig() {
	opts := config.NormalizeDeveloperPromptOptions(promptForgeOptions(p.com.Config()))
	selectedKey := ""
	if len(p.entries) > 0 && p.selected >= 0 && p.selected < len(p.entries) {
		selectedKey = p.entries[p.selected].Key
	}
	prefix, providerID, providerEditable := currentProviderPromptPrefix(p.com.Config())
	preset, _ := config.DeveloperPromptPresetMeta(opts.Preset)

	entries := make([]promptForgeEntryView, 0, len(promptForgeSpecs))
	for _, spec := range promptForgeSpecs {
		value := ""
		switch spec.Key {
		case "preset":
			value = preset.Title
			if value == "" {
				value = opts.Preset
			}
		case "preset_description":
			value = compactString(preset.Description, 28)
		case "preset_prompt":
			value = compactString(opts.PresetPrompt, 28)
			if value == "" {
				value = "none"
			}
		case "custom":
			value = compactString(opts.Custom, 28)
			if value == "" {
				value = "none"
			}
		case "provider_prefix":
			value = compactString(prefix, 28)
			if value == "" {
				value = "default"
			}
			if !providerEditable {
				value = "unavailable"
				spec.Editable = false
				spec.Description = "No active provider prefix is writable for the current model selection."
			} else {
				spec.Description = "Edit the active provider prefix for " + cmp.Or(providerID, "no provider")
			}
		case "planning_points":
			value = fmt.Sprintf("%d", opts.Points.Planning)
		case "tools_points":
			value = fmt.Sprintf("%d", opts.Points.Tools)
		case "verification_points":
			value = fmt.Sprintf("%d", opts.Points.Verification)
		case "aesthetics_points":
			value = fmt.Sprintf("%d", opts.Points.Aesthetics)
		case "speed_points":
			value = fmt.Sprintf("%d", opts.Points.Speed)
		}
		entries = append(entries, promptForgeEntryView{
			promptForgeEntrySpec: spec,
			Value:                value,
		})
	}
	p.entries = entries
	if selectedKey != "" {
		for i, entry := range p.entries {
			if entry.Key == selectedKey {
				p.selected = i
				break
			}
		}
	}
	p.selected = min(max(0, p.selected), max(0, len(p.entries)-1))
}

func (p *PromptForge) summaryLine() string {
	opts := config.NormalizeDeveloperPromptOptions(promptForgeOptions(p.com.Config()))
	return config.DeveloperPromptSummary(opts)
}

func (p *PromptForge) profileSnapshot(width int) string {
	opts := config.NormalizeDeveloperPromptOptions(promptForgeOptions(p.com.Config()))
	preset, _ := config.DeveloperPromptPresetMeta(opts.Preset)
	lines := []string{
		p.com.Styles.Section.Title.Render(strings.ToUpper(cmp.Or(preset.Title, opts.Preset))),
		p.com.Styles.Muted.Width(width).Render(cmp.Or(preset.Description, "Preset metadata unavailable.")),
	}
	if strings.TrimSpace(opts.PresetPrompt) != "" {
		lines = append(lines, p.com.Styles.Subtle.Width(width).Render("Base: "+compactString(opts.PresetPrompt, max(16, width-6))))
	}
	if strings.TrimSpace(opts.Custom) != "" {
		lines = append(lines, p.com.Styles.HalfMuted.Width(width).Render("Custom: "+compactString(opts.Custom, max(16, width-8))))
	} else {
		lines = append(lines, p.com.Styles.Subtle.Width(width).Render("Custom: none"))
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func (p *PromptForge) renderEntries(width, maxHeight int) string {
	start, end := p.visibleRange(maxHeight)
	var lines []string
	currentSection := ""
	for i := start; i < end; i++ {
		entry := p.entries[i]
		if entry.Section != currentSection {
			if len(lines) > 0 {
				lines = append(lines, "")
			}
			lines = append(lines, p.com.Styles.Section.Title.Render(strings.ToUpper(entry.Section)))
			currentSection = entry.Section
		}
		style := p.com.Styles.Dialog.NormalItem
		if i == p.selected {
			style = p.com.Styles.Dialog.SelectedItem
		}
		lines = append(lines, style.Width(width).Render(promptForgeEntryLine(entry, width)))
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func (p *PromptForge) visibleRange(maxHeight int) (int, int) {
	if maxHeight <= 0 || len(p.entries) <= maxHeight {
		return 0, len(p.entries)
	}
	start := max(0, p.selected-maxHeight/2)
	end := min(len(p.entries), start+maxHeight)
	if end-start < maxHeight {
		start = max(0, end-maxHeight)
	}
	return start, end
}

func (p *PromptForge) startEdit() {
	entry := p.selectedEntry()
	if !entry.Editable {
		return
	}
	p.edit = true
	p.editID = entry.Key
	p.input.Reset()
	p.input.SetValue(p.editValue(entry))
	p.input.CursorEnd()
	p.input.Focus()
}

func (p *PromptForge) stopEdit() {
	p.edit = false
	p.editID = ""
	p.input.Blur()
}

func (p *PromptForge) editValue(entry promptForgeEntryView) string {
	switch entry.Key {
	case "custom":
		return promptForgeOptions(p.com.Config()).Custom
	case "provider_prefix":
		prefix, _, _ := currentProviderPromptPrefix(p.com.Config())
		return prefix
	default:
		return entry.Value
	}
}

func (p *PromptForge) stepSelected(dir int) Action {
	entry := p.selectedEntry()
	switch entry.Key {
	case "preset":
		ids := config.DeveloperPromptPresetIDs()
		if len(ids) == 0 {
			return nil
		}
		opts := config.NormalizeDeveloperPromptOptions(promptForgeOptions(p.com.Config()))
		idx := 0
		for i, id := range ids {
			if id == opts.Preset {
				idx = i
				break
			}
		}
		idx = (idx + dir + len(ids)) % len(ids)
		return ActionApplyDeveloperPromptPreset{PresetID: ids[idx]}
	case "custom", "provider_prefix":
		p.startEdit()
		return nil
	case "planning_points", "tools_points", "verification_points", "aesthetics_points", "speed_points":
		return ActionCycleDeveloperPromptField{Key: entry.Key}
	default:
		return nil
	}
}

func (p *PromptForge) selectedEntry() promptForgeEntryView {
	if len(p.entries) == 0 {
		return promptForgeEntryView{}
	}
	return p.entries[p.selected]
}

func promptForgeOptions(cfg *config.Config) *config.DeveloperPromptOptions {
	if cfg == nil || cfg.Options == nil || cfg.Options.DeveloperPrompt == nil {
		opts := config.DefaultDeveloperPromptOptions()
		return &opts
	}
	return cfg.Options.DeveloperPrompt
}

func currentProviderPromptPrefix(cfg *config.Config) (string, string, bool) {
	if cfg == nil {
		return "", "", false
	}
	modelType := config.SelectedModelTypeLarge
	if agentCfg, ok := cfg.Agents[config.AgentCoder]; ok {
		modelType = agentCfg.Model
	}
	model := cfg.Models[modelType]
	if model.Provider == "" {
		return "", "", false
	}
	provider, ok := cfg.Providers.Get(model.Provider)
	if !ok {
		return "", model.Provider, false
	}
	return provider.SystemPromptPrefix, provider.ID, true
}

func promptForgeEntryLine(entry promptForgeEntryView, width int) string {
	if width <= 28 {
		title := compactString(entry.Title, max(6, width))
		value := compactString(entry.Value, max(6, width-2))
		return lipgloss.JoinVertical(lipgloss.Left, title, "  "+value)
	}
	valueWidth := min(18, max(8, width/4))
	titleWidth := max(12, width-valueWidth-4)
	return fmt.Sprintf(
		"%-*s %*s",
		titleWidth,
		compactString(entry.Title, titleWidth),
		valueWidth,
		compactString(entry.Value, valueWidth),
	)
}

func compactString(s string, maxLen int) string {
	s = strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
	if len(s) <= maxLen {
		return s
	}
	if maxLen < 2 {
		return s[:maxLen]
	}
	return s[:maxLen-1] + "…"
}

var promptForgeSpecs = []promptForgeEntrySpec{
	{Section: "preset", Key: "preset", Title: "Preset", Description: "Load a full developer prompt preset.", Editable: false},
	{Section: "preset", Key: "preset_description", Title: "Intent", Description: "Quick summary of the active preset bias.", Editable: false},
	{Section: "preset", Key: "preset_prompt", Title: "Base Prompt", Description: "Built-in preset instructions applied before your custom prompt.", Editable: false},
	{Section: "prompt", Key: "custom", Title: "Custom", Description: "Append custom developer instructions to the coder prompt.", Editable: true},
	{Section: "prompt", Key: "provider_prefix", Title: "Provider Prefix", Description: "Edit the active provider system prompt prefix.", Editable: true},
	{Section: "points", Key: "planning_points", Title: "Planning", Description: "How strongly the agent should formalize a plan before editing.", Editable: true},
	{Section: "points", Key: "tools_points", Title: "Tools", Description: "How aggressively the agent should inspect and use tools.", Editable: true},
	{Section: "points", Key: "verification_points", Title: "Verification", Description: "How strongly the agent should test and prove outcomes.", Editable: true},
	{Section: "points", Key: "aesthetics_points", Title: "Aesthetics", Description: "How much weight to give polish, clarity, and visual quality.", Editable: true},
	{Section: "points", Key: "speed_points", Title: "Speed", Description: "How much to bias toward fast completion and momentum.", Editable: true},
}
