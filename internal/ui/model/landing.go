package model

import (
	"context"
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/salamey/salamey/internal/agent"
	"github.com/salamey/salamey/internal/brand"
	"github.com/salamey/salamey/internal/config"
	"github.com/salamey/salamey/internal/home"
	"github.com/salamey/salamey/internal/shell"
	"github.com/salamey/salamey/internal/ui/styles"
)

// selectedLargeModel returns the currently selected large language model from
// the agent coordinator, if one exists.
func (m *UI) selectedLargeModel() *agent.Model {
	if m.com.App.AgentCoordinator != nil {
		model := m.com.App.AgentCoordinator.Model()
		return &model
	}
	return nil
}

// gitBranchInfo returns the current git branch of the working directory.
// If not a git repo or branch cannot be determined, returns empty string.
func (m *UI) gitBranchInfo() string {
	dir := m.com.Config().WorkingDir()
	sh := shell.NewShell(&shell.Options{
		WorkingDir: dir,
	})
	ctx := context.Background()
	out, _, err := sh.Exec(ctx, "git branch --show-current 2>/dev/null")
	if err != nil {
		return ""
	}
	branch := strings.TrimSpace(out)
	if branch == "" {
		return ""
	}
	return branch
}

// sessionStatsInfo returns a string summarizing session statistics: number of
// messages, files changed, total additions, and deletions.
func (m *UI) sessionStatsInfo() string {
	if m.session == nil {
		return ""
	}
	msgCount := m.chat.Len()
	fileCount := len(m.sessionFiles)
	var additions, deletions int
	for _, f := range m.sessionFiles {
		additions += f.Additions
		deletions += f.Deletions
	}
	parts := []string{}
	if msgCount > 0 {
		parts = append(parts, fmt.Sprintf("%d messages", msgCount))
	}
	if fileCount > 0 {
		parts = append(parts, fmt.Sprintf("%d files", fileCount))
	}
	if additions > 0 {
		parts = append(parts, fmt.Sprintf("+%d", additions))
	}
	if deletions > 0 {
		parts = append(parts, fmt.Sprintf("-%d", deletions))
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, " | ")
}

// activeToolsInfo returns a string showing the number of active tools available.
// This includes built-in tools and MCP tools.
func (m *UI) activeToolsInfo() string {
	// Count built-in tools from agent configuration.
	builtInCount := 0
	cfg := m.com.Config()
	if cfg != nil && cfg.Agents != nil {
		if agentCfg, ok := cfg.Agents[config.AgentCoder]; ok {
			builtInCount = len(agentCfg.AllowedTools)
		}
	}
	// Count MCP tools from loaded states.
	mcpTools := 0
	for _, state := range m.mcpStates {
		mcpTools += state.Counts.Tools
	}
	total := builtInCount + mcpTools
	if total == 0 {
		return ""
	}
	return fmt.Sprintf("%d tools", total)
}

// landingView renders the SALAMEY workspace shell.
func (m *UI) landingView() string {
	t := m.com.Styles
	width := m.layout.main.Dx()
	if width < 1 {
		return ""
	}

	if m.layout.main.Dy() < 28 {
		return m.tightLandingView(width)
	}

	if width < 68 {
		return m.compactLandingView(width)
	}

	cfg := m.com.Config()
	panelGap := 1
	leftWidth := (width - panelGap) / 2
	rightWidth := width - panelGap - leftWidth
	panelHeight := max(1, m.layout.main.Dy()-10)

	workspaceWidth := max(16, leftWidth-4)
	workspaceLines := []string{
		t.Landing.Ready.Render("● READY") + "  " + t.Landing.Label.Render("WORKSPACE"),
		t.Landing.Value.Render(ansiTruncate(homePath(cfg.WorkingDir()), workspaceWidth)),
	}
	if branch := m.gitBranchInfo(); branch != "" {
		workspaceLines = append(workspaceLines, t.Landing.Meta.Render("⌘  "+branch))
	}
	if stats := m.sessionStatsInfo(); stats != "" {
		workspaceLines = append(workspaceLines, t.Landing.Meta.Render(stats))
	}
	if tools := m.activeToolsInfo(); tools != "" {
		workspaceLines = append(workspaceLines, t.Landing.Meta.Render("◈  "+tools))
	}
	workspaceLines = append(workspaceLines, "", t.Landing.Meta.Render("Drop a request into the forge."))

	intelligenceLines := []string{
		t.Landing.Ready.Render("● ONLINE") + "  " + t.Landing.Label.Render("INTELLIGENCE"),
		m.modelInfo(max(16, rightWidth-4)),
	}
	if metrics := m.metrics.Render(t, max(16, rightWidth-4)); metrics != "" {
		intelligenceLines = append(intelligenceLines, "", t.Landing.Meta.Render(metrics))
	}

	topRow := lipgloss.JoinHorizontal(
		lipgloss.Top,
		landingPanel(t, leftWidth, "WORKSPACE", strings.Join(workspaceLines, "\n")),
		strings.Repeat(" ", panelGap),
		landingPanel(t, rightWidth, "INTELLIGENCE", strings.Join(intelligenceLines, "\n")),
	)

	signalWidth := max(16, width-4)
	signalColumnWidth := max(8, (signalWidth-2)/2)
	lsp := m.lspInfo(signalColumnWidth, panelHeight, false)
	mcp := m.mcpInfo(signalColumnWidth, panelHeight, false)
	signals := lipgloss.JoinHorizontal(lipgloss.Top, lsp, "  ", mcp)
	signalPanel := landingPanel(t, width, "LIVE SIGNALS", signals)

	commands := landingCommandRail(t, width)
	hero := landingHero(t)
	content := lipgloss.JoinVertical(lipgloss.Left, hero, "", topRow, "", signalPanel, "", commands)

	return lipgloss.NewStyle().
		Width(width).
		Height(max(1, m.layout.main.Dy()-1)).
		PaddingTop(1).
		Render(content)
}

// tightLandingView preserves the landing hierarchy when the terminal is short.
func (m *UI) tightLandingView(width int) string {
	t := m.com.Styles
	cfg := m.com.Config()
	innerWidth := max(12, width-4)
	model := t.Landing.Meta.MaxHeight(1).Render(m.modelInfo(innerWidth))
	workspace := t.Landing.Value.Render(ansiTruncate(homePath(cfg.WorkingDir()), innerWidth))
	signals := ansiTruncate(t.Landing.Meta.Render("LIVE SIGNALS  ·  LSP / MCP  ·  READY"), width)
	eyebrow := ansiTruncate(t.Landing.Eyebrow.Render(brand.HeaderMark+"  "+brand.ProductLine), width)
	title := ansiTruncate(styles.ApplyBoldForegroundGrad(t, "Forge the next move.", t.Secondary, t.Primary), width)
	content := lipgloss.JoinVertical(
		lipgloss.Left,
		eyebrow,
		title,
		"",
		landingPanel(t, width, "WORKSPACE", workspace),
		landingPanel(t, width, "INTELLIGENCE", model),
		signals,
	)
	return lipgloss.NewStyle().
		Width(width).
		Height(max(1, m.layout.main.Dy()-1)).
		PaddingTop(1).
		Render(content)
}

// compactLandingView keeps the product shell legible in narrow terminals.
func (m *UI) compactLandingView(width int) string {
	t := m.com.Styles
	cfg := m.com.Config()
	innerWidth := max(12, width-4)

	workspace := strings.Join([]string{
		t.Landing.Ready.Render("● READY") + "  " + t.Landing.Label.Render("WORKSPACE"),
		t.Landing.Value.Render(ansiTruncate(homePath(cfg.WorkingDir()), innerWidth)),
		t.Landing.Meta.Render("ctrl+p  commands   ctrl+l  models"),
	}, "\n")
	intelligence := strings.Join([]string{
		t.Landing.Ready.Render("● ONLINE") + "  " + t.Landing.Label.Render("INTELLIGENCE"),
		m.modelInfo(innerWidth),
	}, "\n")
	signals := lipgloss.JoinVertical(
		lipgloss.Left,
		m.lspInfo(innerWidth, 2, false),
		"",
		m.mcpInfo(innerWidth, 2, false),
	)

	content := lipgloss.JoinVertical(
		lipgloss.Left,
		landingHeroWidth(t, width),
		"",
		landingPanel(t, width, "WORKSPACE", workspace),
		"",
		landingPanel(t, width, "INTELLIGENCE", intelligence),
		"",
		landingPanel(t, width, "LIVE SIGNALS", signals),
	)
	return lipgloss.NewStyle().
		Width(width).
		Height(max(1, m.layout.main.Dy()-1)).
		PaddingTop(1).
		Render(content)
}

func landingHero(t *styles.Styles) string {
	return landingHeroWidth(t, 0)
}

func landingHeroWidth(t *styles.Styles, width int) string {
	eyebrow := t.Landing.Eyebrow.Render(brand.HeaderMark+"  "+brand.ProductLine) +
		"  " + t.Landing.Meta.Render("TERMINAL-NATIVE AI")
	title := styles.ApplyBoldForegroundGrad(t, "Forge the next move.", t.Secondary, t.Primary)
	tagline := t.Landing.Tagline.Render(brand.Motto + "  ·  Your code, in motion.")
	if width > 0 {
		eyebrow = ansiTruncate(eyebrow, width)
		title = ansiTruncate(title, width)
		tagline = ansiTruncate(tagline, width)
	}
	return lipgloss.JoinVertical(lipgloss.Left, eyebrow, title, tagline)
}

func landingPanel(t *styles.Styles, width int, title, body string) string {
	innerWidth := max(1, width-4)
	titleView := t.Landing.PanelTitle.Render(title)
	ruleWidth := max(1, innerWidth-lipgloss.Width(title)-1)
	rule := t.Landing.PanelRule.Render(strings.Repeat("─", ruleWidth))
	header := lipgloss.JoinHorizontal(lipgloss.Top, titleView, " ", rule)
	content := lipgloss.JoinVertical(lipgloss.Left, header, body)
	return t.Landing.Panel.Width(max(1, width)).Render(content)
}

func landingCommandRail(t *styles.Styles, width int) string {
	hint := func(key, description string) string {
		return t.Landing.Key.Render(key) + " " + t.Landing.KeyDescription.Render(description)
	}
	rail := strings.Join([]string{
		hint("ctrl+p", "COMMANDS"),
		hint("ctrl+l", "MODELS"),
		hint("ctrl+n", "NEW SESSION"),
		hint("f2", "SETTINGS"),
	}, "   ")
	return ansiTruncate(t.Landing.Meta.Render("QUICK ACCESS  ")+rail, width)
}

func homePath(path string) string {
	return home.Short(path)
}

func ansiTruncate(value string, width int) string {
	return ansi.Truncate(value, max(0, width), "…")
}
