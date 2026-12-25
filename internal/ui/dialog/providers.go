package dialog

import (
	"fmt"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/salamey/salamey/internal/config"
	"github.com/salamey/salamey/internal/ui/common"
	"github.com/salamey/salamey/internal/ui/util"
)

// ProvidersID is the identifier for the providers management dialog.
const ProvidersID = "providers"

const providersDialogMaxWidth = 80

// Provider represents a provider entry in the list.
type Provider struct {
	ID           string
	Name         string
	Enabled      bool
	HasAPIKey    bool
	ModelCount   int
	IsDefault    bool
	ProviderType string
}

// Providers represents a provider management dialog.
type Providers struct {
	com *common.Common

	keyMap struct {
		Up, Down key.Binding
		Test     key.Binding
		Default  key.Binding
		Toggle   key.Binding
		Close    key.Binding
	}
	help      help.Model
	selected  int
	providers []Provider
}

var _ Dialog = (*Providers)(nil)

// NewProviders creates a new Providers dialog.
func NewProviders(com *common.Common) (*Providers, error) {
	p := &Providers{com: com}

	h := help.New()
	h.Styles = com.Styles.DialogHelpStyles()
	p.help = h

	p.keyMap.Up = key.NewBinding(
		key.WithKeys("up", "k"),
		key.WithHelp("↑/k", "previous"),
	)
	p.keyMap.Down = key.NewBinding(
		key.WithKeys("down", "j"),
		key.WithHelp("↓/j", "next"),
	)
	p.keyMap.Toggle = key.NewBinding(
		key.WithKeys("enter"),
		key.WithHelp("enter", "toggle enable/disable"),
	)
	p.keyMap.Default = key.NewBinding(
		key.WithKeys("d"),
		key.WithHelp("d", "set default"),
	)
	p.keyMap.Test = key.NewBinding(
		key.WithKeys("t"),
		key.WithHelp("t", "test connection"),
	)
	closeKey := CloseKey
	closeKey.SetHelp("esc", "close")
	p.keyMap.Close = closeKey

	p.syncFromConfig()
	return p, nil
}

// ID implements Dialog.
func (p *Providers) ID() string {
	return ProvidersID
}

// HandleMsg implements Dialog.
func (p *Providers) HandleMsg(msg tea.Msg) Action {
	p.syncFromConfig()

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch {
		case key.Matches(msg, p.keyMap.Close):
			return ActionClose{}
		case key.Matches(msg, p.keyMap.Up):
			p.selected = max(0, p.selected-1)
		case key.Matches(msg, p.keyMap.Down):
			p.selected = min(len(p.providers)-1, p.selected+1)
		case key.Matches(msg, p.keyMap.Toggle):
			return p.toggleDisable()
		case key.Matches(msg, p.keyMap.Default):
			return p.setDefault()
		case key.Matches(msg, p.keyMap.Test):
			return p.testProvider()
		}
	}
	return nil
}

// Draw implements Dialog.
func (p *Providers) Draw(scr uv.Screen, area uv.Rectangle) *tea.Cursor {
	t := p.com.Styles
	width := max(0, min(providersDialogMaxWidth, area.Dx()-t.Dialog.View.GetHorizontalBorderSize()))
	innerWidth := max(0, width-t.Dialog.View.GetHorizontalFrameSize())

	rc := NewRenderContext(t, width)
	rc.Title = "Providers"
	rc.TitleInfo = fmt.Sprintf("%d configured", len(p.providers))
	rc.AddPart(p.renderProviders(innerWidth))
	rc.Help = p.help.View(p)

	view := rc.Render()
	DrawCenter(scr, area, view)
	return nil
}

// ShortHelp implements bubbletea.Help.
func (p *Providers) ShortHelp() []key.Binding {
	return []key.Binding{
		p.keyMap.Up,
		p.keyMap.Down,
		p.keyMap.Toggle,
		p.keyMap.Default,
		p.keyMap.Test,
		p.keyMap.Close,
	}
}

// FullHelp implements bubbletea.Help.
func (p *Providers) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{p.keyMap.Up, p.keyMap.Down},
		{p.keyMap.Toggle, p.keyMap.Default, p.keyMap.Test},
		{p.keyMap.Close},
	}
}

// syncFromConfig updates the provider list from config.
func (p *Providers) syncFromConfig() {
	cfg := p.com.Config()
	if cfg == nil {
		p.providers = nil
		return
	}
	selectedID := ""
	if len(p.providers) > 0 && p.selected >= 0 && p.selected < len(p.providers) {
		selectedID = p.providers[p.selected].ID
	}
	p.providers = nil
	defaults := cfg.Models
	for id, prov := range cfg.Providers.Seq2() {
		provider := Provider{
			ID:           id,
			Name:         prov.Name,
			Enabled:      !prov.Disable,
			HasAPIKey:    prov.APIKey != "" || prov.OAuthToken != nil,
			ModelCount:   len(prov.Models),
			IsDefault:    false,
			ProviderType: string(prov.Type),
		}
		if defaults != nil {
			for _, m := range defaults {
				if m.Provider == id {
					provider.IsDefault = true
					break
				}
			}
		}
		p.providers = append(p.providers, provider)
	}
	// restore selection
	if selectedID != "" {
		for i, prov := range p.providers {
			if prov.ID == selectedID {
				p.selected = i
				break
			}
		}
	}
	p.selected = min(max(0, p.selected), max(0, len(p.providers)-1))
}

// renderProviders renders the provider list.
func (p *Providers) renderProviders(width int) string {
	t := p.com.Styles
	var lines []string
	for i, prov := range p.providers {
		style := t.Dialog.NormalItem
		if i == p.selected {
			style = t.Dialog.SelectedItem
		}
		status := "disabled"
		if prov.Enabled {
			if prov.HasAPIKey {
				status = "configured"
			} else {
				status = "no key"
			}
		}
		defaultMark := ""
		if prov.IsDefault {
			defaultMark = " (default)"
		}
		line := fmt.Sprintf("%s %s%s [%s] %d models", prov.Name, status, defaultMark, prov.ProviderType, prov.ModelCount)
		// Truncate if needed
		if len(line) > width {
			line = line[:width-1] + "…"
		}
		lines = append(lines, style.Render(line))
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

// testProvider tests connection for selected provider.
func (p *Providers) testProvider() Action {
	if len(p.providers) == 0 {
		return nil
	}
	prov := p.providers[p.selected]
	cfg := p.com.Config()
	if cfg == nil {
		return nil
	}
	providerConfig, ok := cfg.Providers.Get(prov.ID)
	if !ok {
		return nil
	}
	// Run test connection asynchronously
	return ActionCmd{Cmd: func() tea.Msg {
		err := providerConfig.TestConnection(cfg.Resolver())
		if err != nil {
			return util.InfoMsg{
				Type: util.InfoTypeError,
				Msg:  fmt.Sprintf("Test failed for %s: %v", prov.Name, err),
			}
		}
		return util.InfoMsg{
			Type: util.InfoTypeSuccess,
			Msg:  fmt.Sprintf("Test succeeded for %s", prov.Name),
		}
	}}
}

// setDefault sets the selected provider as default for large model.
func (p *Providers) setDefault() Action {
	if len(p.providers) == 0 {
		return nil
	}
	prov := p.providers[p.selected]
	cfg := p.com.Config()
	if cfg == nil {
		return nil
	}
	// We need to set default model for large (or small). Let's just set first model of provider as default large.
	providerConfig, ok := cfg.Providers.Get(prov.ID)
	if !ok || len(providerConfig.Models) == 0 {
		return nil
	}
	model := providerConfig.Models[0]
	selectedModel := config.SelectedModel{
		Provider: prov.ID,
		Model:    model.ID,
	}
	if err := cfg.UpdatePreferredModel(config.SelectedModelTypeLarge, selectedModel); err != nil {
		return ActionCmd{Cmd: util.ReportError(err)}
	}
	p.syncFromConfig()
	return nil
}

// toggleDisable toggles the enabled state of the selected provider.
func (p *Providers) toggleDisable() Action {
	if len(p.providers) == 0 {
		return nil
	}
	prov := p.providers[p.selected]
	cfg := p.com.Config()
	if cfg == nil {
		return nil
	}
	providerConfig, ok := cfg.Providers.Get(prov.ID)
	if !ok {
		return nil
	}
	newDisable := !providerConfig.Disable
	if err := cfg.SetConfigField(fmt.Sprintf("providers.%s.disable", prov.ID), newDisable); err != nil {
		return ActionCmd{Cmd: util.ReportError(err)}
	}
	p.syncFromConfig()
	return nil
}
