package model

import (
	"cmp"
	"fmt"

	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/ultraviolet/layout"
	"github.com/salamey/salamey/internal/agent"
	"github.com/salamey/salamey/internal/config"
	"github.com/salamey/salamey/internal/session"
	"github.com/salamey/salamey/internal/ui/common"
	"github.com/salamey/salamey/internal/ui/logo"
)

// modelInfo renders the current model information including reasoning
// settings and context usage/cost for the sidebar.
func (m *UI) modelInfo(width int) string {
	cfg := m.com.Config()
	model := m.selectedLargeModel()
	modelName, providerName, reasoningInfo, modelContext := resolveModelInfo(cfg, model, m.session)
	info := common.ModelInfo(m.com.Styles, modelName, providerName, reasoningInfo, modelContext, width)
	var extras []string
	if model != nil {
		samplingInfo := config.SamplingSummary(model.ModelCfg)
		if samplingInfo != "" {
			extras = append(extras, m.com.Styles.Subtle.Width(width).Render(samplingInfo))
		}
	}
	if cfg := m.com.Config(); cfg != nil && cfg.Options != nil && cfg.Options.DeveloperPrompt != nil {
		promptInfo := config.DeveloperPromptSummary(*cfg.Options.DeveloperPrompt)
		if promptInfo != "" {
			extras = append(extras, m.com.Styles.Muted.Width(width).Render(promptInfo))
		}
	}
	if len(extras) > 0 {
		info = lipgloss.JoinVertical(lipgloss.Left, append([]string{info, ""}, extras...)...)
	}
	return info
}

func resolveModelInfo(cfg *config.Config, model *agent.Model, sess *session.Session) (string, string, string, *common.ModelContextInfo) {
	modelName := "No model selected"
	providerName := ""
	reasoningInfo := ""
	var modelContext *common.ModelContextInfo

	if model != nil {
		modelName = cmp.Or(model.CatwalkCfg.Name, model.ModelCfg.Model, modelName)
		if cfg != nil && cfg.Providers != nil && model.ModelCfg.Provider != "" {
			if providerConfig, ok := cfg.Providers.Get(model.ModelCfg.Provider); ok {
				providerName = providerConfig.Name
			}
		}
		if model.CatwalkCfg.CanReason {
			if len(model.CatwalkCfg.ReasoningLevels) == 0 {
				if model.ModelCfg.Think {
					reasoningInfo = "Reasoning ON"
				} else {
					reasoningInfo = "Reasoning OFF"
				}
			} else {
				reasoningEffort := cmp.Or(model.ModelCfg.ReasoningEffort, model.CatwalkCfg.DefaultReasoningEffort)
				reasoningInfo = fmt.Sprintf("Reasoning %s", common.FormatReasoningEffort(reasoningEffort))
			}
		}
		if sess != nil && model.CatwalkCfg.ContextWindow > 0 {
			modelContext = &common.ModelContextInfo{
				ContextUsed:  sess.CompletionTokens + sess.PromptTokens,
				Cost:         sess.Cost,
				ModelContext: model.CatwalkCfg.ContextWindow,
			}
		}
		return modelName, providerName, reasoningInfo, modelContext
	}

	if cfg != nil {
		if selected, ok := cfg.Models[config.SelectedModelTypeLarge]; ok {
			modelName = cmp.Or(selected.Model, modelName)
			if cfg.Providers != nil {
				if providerConfig, ok := cfg.Providers.Get(selected.Provider); ok {
					providerName = providerConfig.Name
				}
			}
		}
	}

	return modelName, providerName, reasoningInfo, modelContext
}

// getDynamicHeightLimits will give us the num of items to show in each section based on the hight
// some items are more important than others.
func getDynamicHeightLimits(availableHeight int) (maxFiles, maxLSPs, maxMCPs int) {
	const (
		minItemsPerSection      = 2
		defaultMaxFilesShown    = 10
		defaultMaxLSPsShown     = 8
		defaultMaxMCPsShown     = 8
		minAvailableHeightLimit = 10
	)

	// If we have very little space, use minimum values
	if availableHeight < minAvailableHeightLimit {
		return minItemsPerSection, minItemsPerSection, minItemsPerSection
	}

	// Distribute available height among the three sections
	// Give priority to files, then LSPs, then MCPs
	totalSections := 3
	heightPerSection := availableHeight / totalSections

	// Calculate limits for each section, ensuring minimums
	maxFiles = max(minItemsPerSection, min(defaultMaxFilesShown, heightPerSection))
	maxLSPs = max(minItemsPerSection, min(defaultMaxLSPsShown, heightPerSection))
	maxMCPs = max(minItemsPerSection, min(defaultMaxMCPsShown, heightPerSection))

	// If we have extra space, give it to files first
	remainingHeight := availableHeight - (maxFiles + maxLSPs + maxMCPs)
	if remainingHeight > 0 {
		extraForFiles := min(remainingHeight, defaultMaxFilesShown-maxFiles)
		maxFiles += extraForFiles
		remainingHeight -= extraForFiles

		if remainingHeight > 0 {
			extraForLSPs := min(remainingHeight, defaultMaxLSPsShown-maxLSPs)
			maxLSPs += extraForLSPs
			remainingHeight -= extraForLSPs

			if remainingHeight > 0 {
				maxMCPs += min(remainingHeight, defaultMaxMCPsShown-maxMCPs)
			}
		}
	}

	return maxFiles, maxLSPs, maxMCPs
}

// sidebar renders the chat sidebar containing session title, working
// directory, model info, file list, LSP status, and MCP status.
func (m *UI) drawSidebar(scr uv.Screen, area uv.Rectangle) {
	if m.session == nil {
		return
	}

	t := m.com.Styles
	width := area.Dx()
	height := area.Dy()

	title := lipgloss.JoinVertical(
		lipgloss.Left,
		t.Landing.PanelTitle.Render("ACTIVE SESSION"),
		t.Landing.Value.Width(width).MaxHeight(2).Render(m.session.Title),
	)
	cwd := common.PrettyPath(t, m.com.Config().WorkingDir(), max(1, width-5))
	sidebarLogo := logo.SmallRender(m.com.Styles, width)
	blocks := []string{
		sidebarLogo,
		title,
		"",
		t.Landing.Label.Render("ROOT") + " " + cwd,
		"",
		m.modelInfo(width),
		"",
	}

	sidebarHeader := lipgloss.JoinVertical(
		lipgloss.Left,
		blocks...,
	)

	_, remainingHeightArea := layout.SplitVertical(m.layout.sidebar, layout.Fixed(lipgloss.Height(sidebarHeader)))
	remainingHeight := remainingHeightArea.Dy() - 10
	maxFiles, maxLSPs, maxMCPs := getDynamicHeightLimits(remainingHeight)

	lspSection := m.lspInfo(width, maxLSPs, true)
	mcpSection := m.mcpInfo(width, maxMCPs, true)
	filesSection := m.filesInfo(m.com.Config().WorkingDir(), width, maxFiles, true)

	uv.NewStyledString(
		lipgloss.NewStyle().
			MaxWidth(width).
			MaxHeight(height).
			Render(
				lipgloss.JoinVertical(
					lipgloss.Left,
					sidebarHeader,
					filesSection,
					"",
					lspSection,
					"",
					mcpSection,
				),
			),
	).Draw(scr, area)
}
