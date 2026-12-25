// Package dialog provides command palette functionality.
package dialog

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/salamey/salamey/internal/ui/common"
)

const PaletteID = "palette"

// Command represents a command in the palette.
type Command struct {
	ID          string
	Title       string
	Description string
	Category    string
	Shortcut    string
}

// CommandCategory groups commands by category.
type CommandCategory struct {
	Name     string
	Commands []Command
}

// ActionRunCommand is sent when a command should run.
type ActionRunCommand struct {
	Command Command
}

// Palette is a command palette dialog.
type Palette struct {
	com          *common.Common
	id           string
	width        int
	height       int
	filter       string
	categories   []CommandCategory
	filteredCmds []Command
	selectedIdx  int
	input        textinput.Model
}

// NewPalette creates a new command palette.
func NewPalette(com *common.Common) *Palette {
	input := textinput.New()
	input.Placeholder = "Type a command..."
	input.CharLimit = 100

	p := &Palette{
		com:    com,
		id:     PaletteID,
		width:  60,
		height: 20,
		input:  input,
	}

	p.categories = p.defaultCategories()
	p.filteredCmds = p.allCommands()
	p.input.Focus()

	return p
}

// ID returns the dialog ID.
func (p *Palette) ID() string {
	return p.id
}

// SetWidth sets the dialog width.
func (p *Palette) SetWidth(width int) {
	p.width = min(width, 80)
}

// SetHeight sets the dialog height.
func (p *Palette) SetHeight(height int) {
	p.height = min(height, 30)
}

// HandleMsg implements [Dialog].
func (p *Palette) HandleMsg(msg tea.Msg) Action {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "esc":
			return ActionClose{}
		case "enter":
			if len(p.filteredCmds) > 0 && p.selectedIdx < len(p.filteredCmds) {
				cmd := p.filteredCmds[p.selectedIdx]
				return ActionRunCommand{Command: cmd}
			}
			return ActionClose{}
		case "up", "ctrl+k":
			if p.selectedIdx > 0 {
				p.selectedIdx--
			}
			return nil
		case "down", "ctrl+j":
			if p.selectedIdx < len(p.filteredCmds)-1 {
				p.selectedIdx++
			}
			return nil
		}
	}

	// Update text input
	oldFilter := p.input.Value()
	var cmd tea.Cmd
	p.input, cmd = p.input.Update(msg)
	if p.input.Value() != oldFilter {
		p.filter = p.input.Value()
		p.updateFilter()
	}

	if cmd != nil {
		return ActionCmd{Cmd: cmd}
	}
	return nil
}

// View renders the dialog.
func (p *Palette) View() string {
	t := p.com.Styles

	title := t.Dialog.Title.Render("Command Palette")
	inputView := p.input.View()

	var b strings.Builder
	b.WriteString(title)
	b.WriteString("\n")
	b.WriteString(inputView)
	b.WriteString("\n\n")

	// Render filtered commands
	maxVisible := p.height - 5
	startIdx := 0
	if p.selectedIdx >= maxVisible {
		startIdx = p.selectedIdx - maxVisible + 1
	}

	endIdx := min(startIdx+maxVisible, len(p.filteredCmds))

	for i := startIdx; i < endIdx; i++ {
		cmd := p.filteredCmds[i]
		isSelected := i == p.selectedIdx

		view := p.renderCommand(cmd, isSelected, p.width-4)
		b.WriteString(view)
		if i < endIdx-1 {
			b.WriteString("\n")
		}
	}

	if len(p.filteredCmds) == 0 {
		b.WriteString(t.Dialog.SecondaryText.Render("No commands found"))
	}

	content := t.Dialog.View.Render(b.String())
	return content
}

// Draw implements [Dialog].
func (p *Palette) Draw(scr uv.Screen, area uv.Rectangle) *tea.Cursor {
	width := max(0, min(p.width, area.Dx()))
	p.input.SetWidth(max(0, width-4))

	view := p.View()
	cursor := p.input.Cursor()
	DrawCenterCursor(scr, area, view, cursor)
	return cursor
}

// renderCommand renders a single command item.
func (p *Palette) renderCommand(cmd Command, selected bool, width int) string {
	t := p.com.Styles

	style := t.Dialog.NormalItem
	if selected {
		style = t.Dialog.SelectedItem
	}

	// Build the command view
	var parts []string

	// Category indicator
	if cmd.Category != "" {
		parts = append(parts, t.Dialog.SecondaryText.Render(cmd.Category))
	}

	// Title
	title := cmd.Title
	if cmd.Shortcut != "" {
		title += " " + t.Dialog.Help.ShortKey.Render(cmd.Shortcut)
	}
	parts = append(parts, title)

	// Description
	if cmd.Description != "" {
		parts = append(parts, t.Dialog.SecondaryText.Render(cmd.Description))
	}

	view := strings.Join(parts, "  ")
	return style.Width(width).Render(view)
}

// updateFilter updates the filtered command list based on the current filter.
func (p *Palette) updateFilter() {
	if p.filter == "" {
		p.filteredCmds = p.allCommands()
	} else {
		p.filteredCmds = nil
		lowerFilter := strings.ToLower(p.filter)
		for _, cat := range p.categories {
			for _, cmd := range cat.Commands {
				if strings.Contains(strings.ToLower(cmd.Title), lowerFilter) ||
					strings.Contains(strings.ToLower(cmd.Description), lowerFilter) ||
					strings.Contains(strings.ToLower(cmd.Category), lowerFilter) {
					p.filteredCmds = append(p.filteredCmds, cmd)
				}
			}
		}
	}
	p.selectedIdx = 0
}

// allCommands returns all commands flattened.
func (p *Palette) allCommands() []Command {
	var cmds []Command
	for _, cat := range p.categories {
		cmds = append(cmds, cat.Commands...)
	}
	return cmds
}

// defaultCategories returns the default command categories.
func (p *Palette) defaultCategories() []CommandCategory {
	return []CommandCategory{
		{
			Name: "Session",
			Commands: []Command{
				{ID: "new_session", Title: "New Session", Description: "Start a new chat session", Category: "Session", Shortcut: "ctrl+n"},
				{ID: "list_sessions", Title: "List Sessions", Description: "View all sessions", Category: "Session", Shortcut: "ctrl+s"},
			},
		},
		{
			Name: "Model",
			Commands: []Command{
				{ID: "switch_model", Title: "Switch Model", Description: "Change the active model", Category: "Model", Shortcut: "ctrl+m"},
				{ID: "view_models", Title: "View Models", Description: "See available models", Category: "Model"},
				{ID: "sampling", Title: "Sampling Settings", Description: "Adjust sampling parameters", Category: "Model", Shortcut: "f3"},
				{ID: "settings", Title: "Settings", Description: "Configure SALAMEY", Category: "Model", Shortcut: "f2"},
				{ID: "prompt_forge", Title: "Prompt Forge", Description: "Edit developer prompt behavior", Category: "Model", Shortcut: "f4"},
				{ID: "gguf_loader", Title: "GGUF Loader", Description: "Manage local GGUF models", Category: "Model", Shortcut: "f5"},
			},
		},
		{
			Name: "Tools",
			Commands: []Command{
				{ID: "commands", Title: "Commands and Prompts", Description: "Browse custom commands and MCP prompts", Category: "Tools"},
			},
		},
		{
			Name: "View",
			Commands: []Command{
				{ID: "toggle_compact", Title: "Toggle Compact Mode", Description: "Switch between normal and compact view", Category: "View"},
				{ID: "toggle_pills", Title: "Toggle Pills", Description: "Show/hide todo pills", Category: "View"},
			},
		},
		{
			Name: "Help",
			Commands: []Command{
				{ID: "help", Title: "Show Help", Description: "Display keyboard shortcuts", Category: "Help", Shortcut: "ctrl+g"},
				{ID: "docs", Title: "Documentation", Description: "View documentation", Category: "Help"},
			},
		},
	}
}
