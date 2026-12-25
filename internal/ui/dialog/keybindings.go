package dialog

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/salamey/salamey/internal/ui/common"
)

// KeybindingsID is the identifier for the keybindings dialog.
const KeybindingsID = "keybindings"

// KeybindingCategory represents a category of keybindings.
type KeybindingCategory string

const (
	CategoryGeneral    KeybindingCategory = "General"
	CategoryEditor     KeybindingCategory = "Editor"
	CategoryChat       KeybindingCategory = "Chat"
	CategoryNavigation KeybindingCategory = "Navigation"
)

// KeybindingEntry represents a single keybinding action.
type KeybindingEntry struct {
	Category    KeybindingCategory
	Action      string
	Description string
	Keys        []string
	DefaultKeys []string
}

// Keybindings is a simple keybindings viewer/editor dialog.
type Keybindings struct {
	com      *common.Common
	state    int // 0: list, 1: capture
	selected int
	capture  string
	entries  []KeybindingEntry
}

const (
	stateList    = 0
	stateCapture = 1
)

var _ Dialog = (*Keybindings)(nil)

// NewKeybindings creates a new keybindings dialog.
func NewKeybindings(com *common.Common) *Keybindings {
	return &Keybindings{
		com:     com,
		state:   stateList,
		entries: buildKeybindingEntries(),
	}
}

// ID implements [Dialog].
func (k *Keybindings) ID() string {
	return KeybindingsID
}

// HandleMsg implements [Dialog].
func (k *Keybindings) HandleMsg(msg tea.Msg) Action {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if k.state == stateCapture {
			return k.handleCapture(msg)
		}
		return k.handleList(msg)
	}
	return nil
}

func (k *Keybindings) handleList(msg tea.KeyPressMsg) Action {
	switch {
	case key.Matches(msg, CloseKey):
		return ActionClose{}
	case msg.String() == "up", msg.String() == "k":
		k.selected = max(0, k.selected-1)
	case msg.String() == "down", msg.String() == "j":
		k.selected = min(len(k.entries)-1, k.selected+1)
	case msg.String() == "e":
		k.startCapture()
	case msg.String() == "r":
		k.resetSelected()
	case msg.String() == "R":
		k.resetAll()
	}
	return nil
}

func (k *Keybindings) handleCapture(msg tea.KeyPressMsg) Action {
	if msg.String() == "esc" {
		k.state = stateList
		k.capture = ""
		return nil
	}

	if k.selected >= 0 && k.selected < len(k.entries) {
		k.entries[k.selected].Keys = []string{msg.String()}
		k.capture = fmt.Sprintf("Bound to: %s", msg.String())
	}
	k.state = stateList
	return nil
}

func (k *Keybindings) startCapture() {
	if k.selected >= 0 && k.selected < len(k.entries) {
		k.state = stateCapture
		k.capture = "Press any key..."
	}
}

func (k *Keybindings) resetSelected() {
	if k.selected >= 0 && k.selected < len(k.entries) {
		entry := &k.entries[k.selected]
		entry.Keys = make([]string, len(entry.DefaultKeys))
		copy(entry.Keys, entry.DefaultKeys)
	}
}

func (k *Keybindings) resetAll() {
	defaults := buildKeybindingEntries()
	for i := range k.entries {
		for _, def := range defaults {
			if k.entries[i].Action == def.Action {
				k.entries[i].Keys = make([]string, len(def.DefaultKeys))
				copy(k.entries[i].Keys, def.DefaultKeys)
				break
			}
		}
	}
}

// Draw implements [Dialog].
func (k *Keybindings) Draw(scr uv.Screen, area uv.Rectangle) *tea.Cursor {
	t := k.com.Styles

	var lines []string
	var currentCat KeybindingCategory

	for i, entry := range k.entries {
		if entry.Category != currentCat {
			if currentCat != "" {
				lines = append(lines, "")
			}
			lines = append(lines, t.Section.Title.Render(strings.ToUpper(string(entry.Category))))
			currentCat = entry.Category
		}

		keys := strings.Join(entry.Keys, ", ")
		if keys == "" {
			keys = "(none)"
		}

		row := fmt.Sprintf("%-20s %s", entry.Action, keys)
		style := t.Dialog.NormalItem
		if i == k.selected {
			style = t.Dialog.SelectedItem
		}
		lines = append(lines, style.Render(row))
	}

	if k.capture != "" {
		lines = append(lines, "")
		lines = append(lines, t.Dialog.SelectedItem.Render(k.capture))
	}

	content := lipgloss.JoinVertical(lipgloss.Left, lines...)
	view := t.Dialog.View.Render(
		t.Dialog.Title.Render("Keybindings") + "\n\n" + content,
	)
	DrawCenter(scr, area, view)
	return nil
}

// buildKeybindingEntries creates the list of keybinding entries.
func buildKeybindingEntries() []KeybindingEntry {
	return []KeybindingEntry{
		{CategoryGeneral, "quit", "Quit application", []string{"ctrl+c"}, []string{"ctrl+c"}},
		{CategoryGeneral, "help", "Toggle help", []string{"ctrl+g"}, []string{"ctrl+g"}},
		{CategoryGeneral, "commands", "Open command palette", []string{"ctrl+p"}, []string{"ctrl+p"}},
		{CategoryGeneral, "settings", "Open settings", []string{"ctrl+,"}, []string{"ctrl+,"}},
		{CategoryGeneral, "models", "Open model selector", []string{"ctrl+m"}, []string{"ctrl+m"}},
		{CategoryGeneral, "sessions", "Open session list", []string{"ctrl+s"}, []string{"ctrl+s"}},

		{CategoryEditor, "send_message", "Send message", []string{"enter"}, []string{"enter"}},
		{CategoryEditor, "newline", "Insert newline", []string{"shift+enter"}, []string{"shift+enter"}},
		{CategoryEditor, "open_editor", "Open external editor", []string{"ctrl+o"}, []string{"ctrl+o"}},

		{CategoryChat, "new_session", "Create new session", []string{"ctrl+n"}, []string{"ctrl+n"}},
		{CategoryChat, "cancel", "Cancel action", []string{"esc"}, []string{"esc"}},
		{CategoryChat, "scroll_up", "Scroll up", []string{"up"}, []string{"up"}},
		{CategoryChat, "scroll_down", "Scroll down", []string{"down"}, []string{"down"}},
		{CategoryChat, "page_up", "Page up", []string{"pgup"}, []string{"pgup"}},
		{CategoryChat, "page_down", "Page down", []string{"pgdown"}, []string{"pgdown"}},

		{CategoryNavigation, "change_focus", "Cycle focus", []string{"tab"}, []string{"tab"}},
		{CategoryNavigation, "pill_left", "Section left", []string{"left"}, []string{"left"}},
		{CategoryNavigation, "pill_right", "Section right", []string{"right"}, []string{"right"}},
	}
}
