package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

var (
	cAccent = lipgloss.Color("#FF6B9D")
	cCyan   = lipgloss.Color("#22D3EE")
	cGreen  = lipgloss.Color("#4ADE80")
	cAmber  = lipgloss.Color("#FBBF24")
	cRed    = lipgloss.Color("#F87171")
	cDim    = lipgloss.Color("#8B8B9E")
	cPanel  = lipgloss.Color("#17171F")
	cBorder = lipgloss.Color("#2E2E3D")
	stBrand = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
	stTitle = lipgloss.NewStyle().Foreground(cCyan).Bold(true)
	stDim   = lipgloss.NewStyle().Foreground(cDim)
	stGood  = lipgloss.NewStyle().Foreground(cGreen).Bold(true)
	stWarn  = lipgloss.NewStyle().Foreground(cAmber).Bold(true)
	stBad   = lipgloss.NewStyle().Foreground(cRed).Bold(true)
	stPanel = lipgloss.NewStyle().Background(cPanel).Border(lipgloss.RoundedBorder()).BorderForeground(cBorder).Padding(1, 2)
	stInput = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFFFF")).Background(lipgloss.Color("#23232F")).Padding(0, 1)
	stUser  = lipgloss.NewStyle().Foreground(cCyan).Bold(true)
	stAI    = lipgloss.NewStyle().Foreground(cAccent).Bold(true)
)

const version = "1.0.0"

type viewMode int

const (
	vDash viewMode = iota
	vChat
	vHelp
	vModels
	vPlan
	vVM
	vMemory
)

type model struct {
	root      string
	rep       *Report
	provider  Provider
	mode      viewMode
	w, h      int
	input     string
	msgs      []Message
	streaming bool
	ch        chan aiChunk
	cancel    context.CancelFunc
	status    string
	sel       int // findings cursor
	presetSel int
	approval  *pendingTool
	tick      int
}

type pendingTool struct {
	name string
	args map[string]string
}

type scanDoneMsg struct{ r *Report }
type aiMsg struct{ c aiChunk }

func newModel(root string, p Provider) model {
	return model{root: root, provider: p, mode: vDash, status: "ready — set API key env, then press c to chat"}
}

func scanCmd(root string) tea.Cmd {
	return func() tea.Msg {
		r, err := scanRepo(root)
		if err != nil {
			return scanDoneMsg{nil}
		}
		return scanDoneMsg{r}
	}
}

func listenCmd(ch chan aiChunk) tea.Cmd {
	return func() tea.Msg {
		c, ok := <-ch
		if !ok {
			return aiMsg{aiChunk{Done: true}}
		}
		return aiMsg{c}
	}
}

func (m model) Init() tea.Cmd { return scanCmd(m.root) }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		return m, nil
	case scanDoneMsg:
		m.rep = msg.r
		m.status = "scan complete"
		return m, nil
	case aiMsg:
		if msg.c.Err != nil {
			m.msgs = append(m.msgs, Message{"system", "⚠ " + msg.c.Err.Error()})
			m.streaming = false
			return m, nil
		}
		if msg.c.Done {
			m.streaming = false
			_ = saveSession(m.root, m.msgs)
			return m, nil
		}
		if len(m.msgs) == 0 || m.msgs[len(m.msgs)-1].Role != "assistant" {
			m.msgs = append(m.msgs, Message{"assistant", ""})
		}
		m.msgs[len(m.msgs)-1].Content += msg.c.Text
		return m, listenCmd(m.ch)
	case tea.KeyPressMsg:
		// tool approval gate
		if m.approval != nil {
			switch msg.String() {
			case "y":
				res := RunTool(context.Background(), m.root, m.approval.name, m.approval.args)
				m.msgs = append(m.msgs, Message{"system", fmt.Sprintf("🔧 %s → %s", m.approval.name, truncate(res, 2000))})
				m.approval = nil
			default:
				m.msgs = append(m.msgs, Message{"system", "✖ tool rejected by user"})
				m.approval = nil
			}
			return m, nil
		}
		switch m.mode {
		case vChat:
			return m.updateChat(msg)
		case vModels:
			switch msg.String() {
			case "esc", "q":
				m.mode = vDash
			case "j", "down":
				m.presetSel = (m.presetSel + 1) % len(Presets)
			case "k", "up":
				m.presetSel = (m.presetSel - 1 + len(Presets)) % len(Presets)
			case "enter":
				m.provider = Presets[m.presetSel]
				if os.Getenv("SALAMEY_MODEL") != "" {
					m.provider.Model = os.Getenv("SALAMEY_MODEL")
				}
				m.status = "provider: " + m.provider.Name + " / " + m.provider.Model
				m.mode = vDash
			}
			return m, nil
		case vHelp, vPlan, vVM, vMemory:
			if msg.String() == "esc" || msg.String() == "q" || msg.String() == "?" || msg.String() == "b" {
				m.mode = vDash
			}
			return m, nil
		default: // dashboard
			switch msg.String() {
			case "q", "ctrl+c":
				return m, tea.Quit
			case "c":
				m.mode = vChat
			case "m":
				m.mode = vModels
			case "p":
				m.mode = vPlan
			case "v":
				m.mode = vVM
			case "b":
				m.mode = vMemory
			case "?":
				m.mode = vHelp
			case "r":
				return m, scanCmd(m.root)
			case "e":
				if m.rep != nil {
					writeReportFiles(m.root, m.rep)
					m.status = "exported REPORT.md / report.json / report.html"
				}
			case "j", "down":
				m.sel++
			case "k", "up":
				if m.sel > 0 {
					m.sel--
				}
			case "a":
				// ask AI about findings quickly
				m.mode = vChat
				m.input = "Analyse the top findings of this scan and propose concrete fixes, ordered by severity: "
				if m.rep != nil {
					for _, f := range m.rep.Findings[:min(10, len(m.rep.Findings))] {
						m.input += fmt.Sprintf("\n- %s %s:%d %s", f.Kind, f.Path, f.Line, f.Text)
					}
				}
			}
			return m, nil
		}
	}
	return m, nil
}

func (m model) updateChat(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.mode = vDash
		return m, nil
	case "ctrl+c":
		if m.cancel != nil {
			m.cancel()
		}
		return m, tea.Quit
	case "enter":
		text := strings.TrimSpace(m.input)
		if text == "" || m.streaming {
			return m, nil
		}
		m.input = ""
		m.msgs = append(m.msgs, Message{"user", text})
		ctx, cancel := context.WithCancel(context.Background())
		m.cancel = cancel
		m.ch = make(chan aiChunk, 64)
		m.streaming = true
		streamChat(ctx, m.provider, m.root, m.msgs, m.ch)
		return m, listenCmd(m.ch)
	case "backspace":
		if len(m.input) > 0 {
			r := []rune(m.input)
			m.input = string(r[:len(r)-1])
		}
	case "ctrl+u":
		m.input = ""
	default:
		if len(msg.String()) == 1 {
			m.input += msg.String()
		}
	}
	return m, nil
}

func (m model) View() tea.View {
	var b strings.Builder
	b.WriteString(m.header())
	switch m.mode {
	case vChat:
		b.WriteString(m.chatView())
	case vModels:
		b.WriteString(m.modelsView())
	case vHelp:
		b.WriteString(m.helpView())
	case vPlan:
		b.WriteString(m.planView())
	case vVM:
		b.WriteString(m.vmView())
	case vMemory:
		b.WriteString(m.memoryView())
	default:
		b.WriteString(m.dashView())
	}
	b.WriteString("\n" + stDim.Render(m.footer()) + "\n")
	v := tea.NewView(b.String())
	v.AltScreen = true
	return v
}

func (m model) header() string {
	logo := stBrand.Render("✦ SALAMEY OMNI") + stDim.Render("  v"+version+"  ·  charm.land  ·  ")
	right := fmt.Sprintf("%s/%s", m.provider.Name, m.provider.Model)
	bar := lipgloss.NewStyle().Width(max(20, m.w-4)).Render(logo + stTitle.Render(right) + "   " + stDim.Render(m.root))
	return bar + "\n\n"
}

func (m model) footer() string {
	switch m.mode {
	case vChat:
		return "[esc] dashboard · [enter] send · streaming: " + fmt.Sprint(m.streaming) + " · " + m.status
	case vModels:
		return "[j/k] choose · [enter] activate provider · [esc] back"
	case vHelp, vPlan, vVM, vMemory:
		return "[esc] back to dashboard"
	default:
		return "[c] chat · [a] ask AI · [p] plan · [v] VM · [b] memory · [m] models · [r] rescan · [e] export · [?] help · [q] quit · " + m.status
	}
}

func healthStyle(s int) lipgloss.Style {
	switch {
	case s >= 75:
		return stGood
	case s >= 50:
		return stWarn
	default:
		return stBad
	}
}

func gauge(score, width int) string {
	filled := score * width / 100
	return "[" + strings.Repeat("█", filled) + strings.Repeat("░", width-filled) + "]"
}

func (m model) dashView() string {
	if m.rep == nil {
		return stPanel.Render("Scanning " + m.root + " …")
	}
	r := m.rep
	left := fmt.Sprintf("%s\n\nHealth  %s %s  %d/100 (%s)\nFiles   %d\nLines   %d\nBytes   %.1f MB\nGit     %d commits · dirty=%v\n\nLanguages\n",
		stTitle.Render("WORKSPACE"), gauge(r.Health, 18), healthStyle(r.Health).Render(fmt.Sprint(r.Health)), r.Health, r.Grade,
		r.Files, r.TotalLines, float64(r.TotalBytes)/1e6, r.GitCommits, r.GitDirty)
	type kv struct {
		k string
		v int
	}
	var ls []kv
	for k, v := range r.Languages {
		ls = append(ls, kv{k, v})
	}
	// simple insertion sort desc (small)
	for i := 1; i < len(ls); i++ {
		for j := i; j > 0 && ls[j].v > ls[j-1].v; j-- {
			ls[j], ls[j-1] = ls[j-1], ls[j]
		}
	}
	for _, l := range ls[:min(8, len(ls))] {
		left += fmt.Sprintf("  %-12s %6d\n", l.k, l.v)
	}
	left += fmt.Sprintf("\nDuplicate groups: %d\nFindings: %d\n", len(r.Duplicates), len(r.Findings))

	var rightB strings.Builder
	rightB.WriteString(stTitle.Render("FINDINGS") + stDim.Render("  (j/k navigate)\n\n"))
	if len(r.Findings) == 0 {
		rightB.WriteString("  none 🎉\n")
	}
	for i, f := range r.Findings[:min(14, len(r.Findings))] {
		cursor := "  "
		sel := stDim
		if i == m.sel {
			cursor = "▸ "
			sel = stWarn
		}
		rightB.WriteString(fmt.Sprintf("%s%s %-8s %s:%d %s\n", cursor, sel.Render(f.Kind), f.Kind, f.Path, f.Line, truncate(f.Text, 40)))
	}
	if len(r.Findings) > 14 {
		rightB.WriteString(stDim.Render(fmt.Sprintf("  … +%d more\n", len(r.Findings)-14)))
	}
	rightB.WriteString("\n" + stTitle.Render("LARGEST") + "\n")
	for _, f := range r.Largest[:min(5, len(r.Largest))] {
		rightB.WriteString(fmt.Sprintf("  %6d B  %s\n", f.Bytes, f.Path))
	}
	panelW := max(30, (m.w-6)*45/100)
	leftP := stPanel.Width(panelW).Render(left)
	rightP := stPanel.Width(panelW).Render(rightB.String())
	return lipgloss.JoinHorizontal(lipgloss.Top, leftP, " ", rightP)
}

func (m model) chatView() string {
	var sb strings.Builder
	sb.WriteString(stTitle.Render("AI CODING AGENT") + stDim.Render(fmt.Sprintf("  —  %s · %s · tools: read/list/grep/write/shell(approved)\n\n", m.provider.Name, m.provider.Model)))
	if len(m.msgs) == 0 {
		sb.WriteString(stDim.Render("  Ask anything about this codebase. The agent streams tokens live and can use tools.\n  Tip: press [a] on dashboard to auto-analyse findings.\n\n"))
	}
	for _, msg := range m.msgs {
		switch msg.Role {
		case "user":
			sb.WriteString(stUser.Render("YOU  ") + msg.Content + "\n\n")
		case "assistant":
			sb.WriteString(stAI.Render("FORGE ") + strings.TrimSpace(msg.Content) + "\n\n")
		default:
			sb.WriteString(stDim.Render("⚙ "+truncate(msg.Content, 300)) + "\n\n")
		}
	}
	if m.streaming {
		sb.WriteString(stAccentBlink(m.tick))
	}
	if m.approval != nil {
		sb.WriteString(stWarn.Render(fmt.Sprintf("⚠ APPROVE TOOL %s %v ? [y]es / any-key = no\n", m.approval.name, m.approval.args)))
	}
	sb.WriteString(stInput.Render("› "+m.input+"▌") + "\n")
	return sb.String()
}

func stAccentBlink(t int) string {
	if t%2 == 0 {
		return stBrand.Render("● streaming…\n\n")
	}
	return stBrand.Render("○ streaming…\n\n")
}

func (m model) modelsView() string {
	var sb strings.Builder
	sb.WriteString(stTitle.Render("MODEL PROVIDERS") + stDim.Render("  — [enter] activates · keys from env\n\n"))
	for i, p := range Presets {
		cur := "  "
		if i == m.presetSel {
			cur = "▸ "
		}
		active := ""
		if p.Name == m.provider.Name {
			active = stGood.Render(" ● active")
		}
		hasKey := "✖"
		keyStyle := stBad
		if _, ok := lookupEnv(p.APIKey); ok {
			hasKey = "✔"
			keyStyle = stGood
		}
		sb.WriteString(fmt.Sprintf("%s%s  %-22s %-42s %s %s%s\n", cur, p.Model, p.Name, p.BaseURL, keyStyle.Render(hasKey+" "+p.APIKey), "", active))
	}
	sb.WriteString(stDim.Render("\nOverride anytime: SALAMEY_PROVIDER=OpenAI SALAMEY_MODEL=... SALAMEY_BASE_URL=... or any OpenAI-compatible endpoint (LM Studio, Ollama, vLLM, Groq, Together…).\n"))
	return sb.String()
}

func (m model) helpView() string {
	return stPanel.Render(`KEYS
  Dashboard:  c chat · a ask-AI-findings · m models · r rescan · e export · j/k navigate · ? help · q quit
  Chat:       enter send · esc back · ctrl+c quit · ctrl+u clear input
  Models:     j/k choose · enter activate

ENV
  OPENAI_API_KEY / ANTHROPIC_API_KEY / OPENROUTER_API_KEY / XAI_API_KEY / DEEPSEEK_API_KEY
  SALAMEY_PROVIDER, SALAMEY_MODEL, SALAMEY_BASE_URL, SALAMEY_API_KEY  (any OpenAI-compatible API)

TOOLS (agent): read_file · list_dir · grep · write_file* · run_shell*   (* = approval in TUI)

Session transcript is saved to .salamey/last-session.md
Reports: REPORT.md · report.json · report.html (press e)`)
}

func lookupEnv(k string) (string, bool) {
	v := getenv(k)
	return v, v != ""
}

var _ = time.Now
