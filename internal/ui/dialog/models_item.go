package dialog

import (
	"fmt"
	"strings"

	"charm.land/catwalk/pkg/catwalk"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/sahilm/fuzzy"
	"github.com/salamey/salamey/internal/config"
	"github.com/salamey/salamey/internal/ui/common"
	"github.com/salamey/salamey/internal/ui/styles"
)

// ModelGroup represents a group of model items.
type ModelGroup struct {
	ProviderID   string
	Title        string
	Items        []*ModelItem
	PreviewLimit int
	HiddenCount  int
	configured   bool
	t            *styles.Styles
}

// NewModelGroup creates a new ModelGroup.
func NewModelGroup(t *styles.Styles, title string, configured bool, items ...*ModelItem) ModelGroup {
	return ModelGroup{
		Title:      title,
		Items:      items,
		configured: configured,
		t:          t,
	}
}

// AppendItems appends [ModelItem]s to the group.
func (m *ModelGroup) AppendItems(items ...*ModelItem) {
	m.Items = append(m.Items, items...)
}

// Render implements [list.Item].
func (m *ModelGroup) Render(width int) string {
	totalCount := len(m.Items)
	visibleCount := totalCount - m.HiddenCount
	if visibleCount < 0 {
		visibleCount = totalCount
	}
	metaParts := []string{m.t.Subtle.Render(fmt.Sprintf("%d/%d", visibleCount, totalCount))}
	if m.configured {
		metaParts = append([]string{m.t.ToolCallSuccess.Render("Configured")}, metaParts...)
	}
	if m.HiddenCount > 0 {
		metaParts = append(metaParts, m.t.HalfMuted.Render("+"+fmt.Sprintf("%d hidden", m.HiddenCount)))
	}
	configured := strings.Join(metaParts, " • ")

	title := " " + m.Title + " "
	title = ansi.Truncate(title, max(0, width-lipgloss.Width(configured)-1), "…")

	return common.Section(m.t, title, width, configured)
}

// ModelItem represents a list item for a model type.
type ModelItem struct {
	prov      catwalk.Provider
	model     catwalk.Model
	modelType ModelType

	cache        map[int]string
	t            *styles.Styles
	m            fuzzy.Match
	focused      bool
	showProvider bool
	filterText   string
	providerID   string
}

// SelectedModel returns this model item as a [config.SelectedModel] instance.
func (m *ModelItem) SelectedModel() config.SelectedModel {
	return config.SelectedModel{
		Model:           m.model.ID,
		Provider:        string(m.prov.ID),
		ReasoningEffort: m.model.DefaultReasoningEffort,
		MaxTokens:       m.model.DefaultMaxTokens,
	}
}

// SelectedModelType returns the type of model represented by this item.
func (m *ModelItem) SelectedModelType() config.SelectedModelType {
	return m.modelType.Config()
}

var _ ListItem = &ModelItem{}

// NewModelItem creates a new ModelItem.
func NewModelItem(t *styles.Styles, prov catwalk.Provider, model catwalk.Model, typ ModelType, showProvider bool) *ModelItem {
	filterText := strings.TrimSpace(strings.Join([]string{model.Name, model.ID, string(prov.ID), prov.Name}, " "))
	return &ModelItem{
		prov:         prov,
		model:        model,
		modelType:    typ,
		t:            t,
		cache:        make(map[int]string),
		showProvider: showProvider,
		filterText:   filterText,
		providerID:   string(prov.ID),
	}
}

// Filter implements ListItem.
func (m *ModelItem) Filter() string {
	if m.filterText == "" {
		m.filterText = strings.TrimSpace(strings.Join([]string{m.model.Name, m.model.ID, string(m.prov.ID), m.prov.Name}, " "))
	}
	return m.filterText
}

// ID implements ListItem.
func (m *ModelItem) ID() string {
	return modelKey(string(m.prov.ID), m.model.ID)
}

// Render implements ListItem.
func (m *ModelItem) Render(width int) string {
	providerInfo := m.infoLabel()
	title := m.titleLabel()
	styles := ListItemStyles{
		ItemBlurred:     m.t.Dialog.NormalItem,
		ItemFocused:     m.t.Dialog.SelectedItem,
		InfoTextBlurred: m.t.Base,
		InfoTextFocused: m.t.Base,
	}
	return renderItem(styles, title, providerInfo, m.focused, width, m.cache, &m.m)
}

// SetFocused implements ListItem.
func (m *ModelItem) SetFocused(focused bool) {
	if m.focused != focused {
		m.cache = nil
	}
	m.focused = focused
}

// SetMatch implements ListItem.
func (m *ModelItem) SetMatch(fm fuzzy.Match) {
	m.cache = nil
	m.m = fm
}

func (m *ModelItem) titleLabel() string {
	if strings.TrimSpace(m.model.Name) != "" {
		return m.model.Name
	}
	return m.model.ID
}

func (m *ModelItem) infoLabel() string {
	var parts []string
	if m.showProvider {
		parts = append(parts, string(m.prov.ID))
	}
	title := m.titleLabel()
	if m.model.ID != "" && m.model.ID != title {
		parts = append(parts, m.model.ID)
	}
	return strings.Join(parts, "  ")
}
