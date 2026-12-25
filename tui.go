package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	"charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const version = "1.0.0"

const sidebarW = 22

type viewMode int

const (
	vDash viewMode = iota
	vChat
	vHelp
	vModels
	vPlan
	vVM
	vMemory
	vAgent
)

type navItem struct {
	mode  viewMode
	icon  string
	label string
	key   string
}

var navItems = []navItem{
	{vDash, "◆", "Dashboard", "esc"},
	{vChat, "✦", "Chat", "c"},
	{vAgent, "⚡", "Agent", "g"},
	{vPlan, "◎", "Plan", "p"},
	{vVM, "▶", "VM", "v"},
	{vMemory, "◈", "Memory", "b"},
	{vModels, "◇", "Models", "m"},
	{vHelp, "?", "Help", "?"},
}

type actItem struct {
	at   string
	kind string
	text string
}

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

	agentLog     []AgentEvent
	agentRunning bool
	agentCh      chan AgentEvent
	agentCancel  context.CancelFunc
	activity     []actItem
}

type pendingTool struct {
	name string
	args map[string]string
}

type scanDoneMsg struct{ r *Report }
type aiMsg struct{ c aiChunk }
type agentEventMsg struct{ e AgentEvent }
type tickMsg time.Time

func tickCmd() tea.Cmd {
	return tea.Tick(180*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func listenAgentCmd(ch chan AgentEvent) tea.Cmd {
	return func() tea.Msg {
		e, ok := <-ch
		if !ok {
			return agentEventMsg{AgentEvent{Kind: "DONE"}}
		}
		return agentEventMsg{e}
	}
}

func newModel(root string, p Provider) model {
	m := model{root: root, provider: p, mode: vDash, status: "ready"}
	m.addLog("BOOT", "SALAMEY OMNI v"+version+" online · press [c] to chat")
	return m
}

func (m *model) addLog(kind, text string) {
	m.activity = append(m.activity, actItem{at: clockNow(), kind: kind, text: text})
	if len(m.activity) > 60 {
		m.activity = m.activity[len(m.activity)-60:]
	}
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

func (m model) Init() tea.Cmd { return tea.Batch(scanCmd(m.root), tickCmd()) }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tickMsg:
		m.tick++
		return m, tickCmd()
	case tea.WindowSizeMsg:
		m.w, m.h = msg.Width, msg.Height
		return m, nil
	case scanDoneMsg:
		m.rep = msg.r
		m.status = "scan complete"
		if msg.r != nil {
			m.addLog("SCAN", fmt.Sprintf("health %d/100 (%s) · %d files · %d lines · %d findings", msg.r.Health, msg.r.Grade, msg.r.Files, msg.r.TotalLines, len(msg.r.Findings)))
		}
		return m, nil
	case agentEventMsg:
		if msg.e.Kind == "DONE" {
			m.agentRunning = false
			m.status = "agent finished"
			return m, nil
		}
		m.agentLog = append(m.agentLog, msg.e)
		if len(m.agentLog) > 80 {
			m.agentLog = m.agentLog[len(m.agentLog)-80:]
		}
		if msg.e.Kind == "ANSWER" {
			m.addLog("ANSWER", truncate(msg.e.Text, 160))
		} else if msg.e.Kind == "TOOL" {
			m.addLog("TOOL", truncate(msg.e.Text, 100))
		}
		return m, listenAgentCmd(m.agentCh)
	case aiMsg:
		if msg.c.Err != nil {
			m.msgs = append(m.msgs, Message{"system", "⚠ " + msg.c.Err.Error()})
			m.status = "provider error"
			m.addLog("ERROR", truncate(msg.c.Err.Error(), 120))
			m.streaming = false
			return m, nil
		}
		if msg.c.Done {
			m.streaming = false
			m.status = "answer complete"
			m.addLog("CHAT", "response complete · "+m.provider.Name+"/"+m.provider.Model)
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
				m.addLog("APPROVE", m.approval.name)
				m.approval = nil
			default:
				m.msgs = append(m.msgs, Message{"system", "✖ tool rejected by user"})
				m.addLog("REJECT", "tool call denied")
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
				m.addLog("MODEL", m.provider.Name+" / "+m.provider.Model)
				m.mode = vDash
			}
			return m, nil
		case vHelp, vPlan, vVM, vMemory:
			if k := msg.String(); k == "esc" || k == "q" {
				m.mode = vDash
			}
			return m, nil
		case vAgent:
			switch msg.String() {
			case "esc":
				m.mode = vDash
			case "g":
				if !m.agentRunning {
					return m.startOfflineAgent()
				}
			}
			return m, nil
		default: // dashboard
			switch msg.String() {
			case "q", "ctrl+c":
				return m, tea.Quit
			case "c", "2":
				m.mode = vChat
			case "m", "7":
				m.mode = vModels
			case "p", "4":
				m.mode = vPlan
			case "v", "5":
				m.mode = vVM
			case "b", "6":
				m.mode = vMemory
			case "g", "3":
				return m.startOfflineAgent()
			case "?", "8":
				m.mode = vHelp
			case "r":
				m.status = "rescanning…"
				m.addLog("SCAN", "rescan requested")
				return m, scanCmd(m.root)
			case "e":
				if m.rep != nil {
					writeReportFiles(m.root, m.rep)
					m.status = "exported REPORT.md / report.json / report.html"
					m.addLog("EXPORT", "REPORT.md · report.json · report.html")
				}
			case "j", "down":
				if m.rep != nil && len(m.rep.Findings) > 0 {
					m.sel = (m.sel + 1) % len(m.rep.Findings)
				}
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
				m.addLog("CHAT", "prefilled findings analysis")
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
		m.status = "streaming from " + m.provider.Name
		m.addLog("CHAT", "you: "+truncate(text, 90))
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
		if msg.Text != "" {
			m.input += msg.Text
		} else if r := []rune(msg.String()); len(r) == 1 {
			m.input += msg.String()
		}
	}
	return m, nil
}

// ---------- layout metrics ----------

func (m model) termW() int {
	if m.w <= 0 {
		return 150
	}
	return m.w
}
func (m model) termH() int {
	if m.h <= 0 {
		return 44
	}
	return m.h
}
func (m model) bodyH() int  { return max(20, m.termH()-3) }
func (m model) mainW() int  { return max(60, m.termW()-sidebarW-1) }
func (m model) cardH() int  { return m.bodyH() - 3 } // body lines so total card height == bodyH
func (m model) innerW() int { return m.mainW() - 4 }

// mood maps app state to the face animation state.
func (m model) mood() string {
	if m.agentRunning {
		return "agent"
	}
	if m.streaming {
		return "talk"
	}
	if m.rep == nil {
		return "scan"
	}
	if m.rep.Health < 50 {
		return "alert"
	}
	return "idle"
}

func (m model) View() tea.View {
	var b strings.Builder
	b.WriteString(m.header())
	b.WriteString("\n")
	side := m.sidebar()
	main := m.mainView()
	b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, side, " ", main))
	b.WriteString("\n" + m.footer())
	v := tea.NewView(b.String())
	v.AltScreen = true
	v.WindowTitle = "SALAMEY OMNI — The machine that builds machines"
	v.BackgroundColor = lipgloss.Color(hexBg)
	v.ForegroundColor = lipgloss.Color(hexText)
	return v
}

func (m model) mainView() string {
	switch m.mode {
	case vChat:
		return m.chatView()
	case vModels:
		return m.modelsView()
	case vHelp:
		return m.helpView()
	case vPlan:
		return m.planView()
	case vVM:
		return m.vmView()
	case vMemory:
		return m.memoryView()
	case vAgent:
		return m.agentView()
	default:
		return m.dashView()
	}
}

func (m model) header() string {
	w := m.termW() - 1
	mark := gradText("◆ SALAMEY OMNI")
	ver := lipgloss.NewStyle().Foreground(cFaint).Render("v" + version)
	modelTxt := m.provider.Name + " / " + m.provider.Model
	if len(modelTxt) > 34 {
		modelTxt = modelTxt[:33] + "…"
	}
	left := mark + " " + ver + "  " + pillGhost("✦ "+modelTxt)

	var right string
	if m.rep != nil {
		hp := pillGreen(fmt.Sprintf("HEALTH %d %s", m.rep.Health, m.rep.Grade))
		if m.rep.Health < 50 {
			hp = pillRed(fmt.Sprintf("HEALTH %d %s", m.rep.Health, m.rep.Grade))
		} else if m.rep.Health < 75 {
			hp = pillAmber(fmt.Sprintf("HEALTH %d %s", m.rep.Health, m.rep.Grade))
		}
		right = hp + " " + lipgloss.NewStyle().Foreground(cFaint).Render("OMNI MODE")
	} else {
		right = pillAmber("SCANNING REPOSITORY")
	}
	line1 := justify(left, right, w)
	line2 := gradRule(w, m.tick/2)
	return line1 + "\n" + line2
}

func (m model) footer() string {
	w := m.termW() - 1
	var left string
	switch m.mode {
	case vChat:
		left = kbd("enter", "send") + "  " + kbd("esc", "dashboard") + "  " + kbd("ctrl+u", "clear")
	case vModels:
		left = kbd("j/k", "choose") + "  " + kbd("enter", "activate") + "  " + kbd("esc", "back")
	case vHelp, vPlan, vVM, vMemory:
		left = kbd("esc", "dashboard")
	case vAgent:
		left = kbd("g", "run agent") + "  " + kbd("esc", "dashboard")
	default:
		left = kbd("c", "chat") + " " + kbd("g", "agent") + " " + kbd("p", "plan") + " " + kbd("v", "vm") + " " + kbd("b", "memory") + " " + kbd("r", "rescan") + " " + kbd("q", "quit")
	}
	right := stDim.Render(clipANSI(m.status, 40)) + " " + stFaint.Render("· "+clockNow())
	line := justify(left, right, w)
	return " " + line
}

// ---------- sidebar ----------

func (m model) sidebar() string {
	inner := sidebarW - 4
	var lines []string
	lines = append(lines, "")
	lines = append(lines, lipgloss.NewStyle().Foreground(cFaint).Bold(true).Render("CORE"))
	lines = append(lines, " "+equalizer(m.tick, 8)+" "+faceDot(m.tick, m.mood()))
	lines = append(lines, "")

	active := -1
	for i, n := range navItems {
		if n.mode == m.mode {
			active = i
		}
	}
	if m.mode == vChat || m.mode == vAgent || m.mode == vModels || m.mode == vHelp || m.mode == vPlan || m.mode == vVM || m.mode == vMemory {
		// active already found
	}
	for i, n := range navItems {
		label := " " + n.icon + " " + n.label
		if i == active {
			txt := " " + n.icon + " " + n.label
			txt = fitWidth(txt, inner-len(n.key)-2) + " " + n.key + " "
			lines = append(lines, lipgloss.NewStyle().Background(cPink).Foreground(cInkC).Bold(true).Render(txt))
		} else {
			lines = append(lines, justify(stDim.Render(label), stFaint.Render(n.key+" "), inner))
		}
	}
	lines = append(lines, "")
	lines = append(lines, lipgloss.NewStyle().Foreground(cFaint).Bold(true).Render("WORKSPACE"))
	if m.rep != nil {
		r := m.rep
		hs := healthStyle(r.Health)
		lines = append(lines, justify(stDim.Render(" health"), hs.Render(fmt.Sprintf("%d/100 %s", r.Health, r.Grade)), inner))
		lines = append(lines, " "+gaugeBar(r.Health, inner-2))
		lines = append(lines, justify(stDim.Render(" files"), stBold.Render(fmt.Sprint(r.Files)), inner))
		lines = append(lines, justify(stDim.Render(" lines"), stBold.Render(fmt.Sprint(r.TotalLines)), inner))
		lines = append(lines, justify(stDim.Render(" findings"), healthStyle(max(0, 100-len(r.Findings)*10)).Render(fmt.Sprint(len(r.Findings))), inner))
		git := fmt.Sprintf("%d commits", r.GitCommits)
		if r.GitDirty {
			git += " ●"
		}
		lines = append(lines, justify(stDim.Render(" git"), stBold.Render(git), inner))
	} else {
		lines = append(lines, stDim.Render(" scanning…"))
	}
	lines = append(lines, "")
	lines = append(lines, lipgloss.NewStyle().Foreground(cFaint).Bold(true).Render("MEMORY"))
	mem := LoadMemory(m.root)
	lines = append(lines, justify(stDim.Render(" entries"), stBold.Render(fmt.Sprint(len(mem))), inner))
	lines = append(lines, "")
	lines = append(lines, lipgloss.NewStyle().Foreground(cFaint).Bold(true).Render("MODEL"))
	modelName := m.provider.Name
	if len(modelName) > inner-2 {
		modelName = modelName[:inner-3] + "…"
	}
	lines = append(lines, " "+stCyan.Render(modelName))
	lines = append(lines, "")
	lines = append(lines, lipgloss.NewStyle().Foreground(cFaint).Bold(true).Render("PIPELINE"))
	lines = append(lines, stDim.Render(" scan▸plan▸ship"))
	lines = append(lines, stDim.Render(" verify▸repeat"))

	body := padBody(strings.Join(lines, "\n"), m.cardH())
	return cardBox(sidebarW, "OMNI", "", body, true)
}

func faceDot(tick int, mood string) string {
	dots := []string{"◉", "◎", "○", "◎"}
	col := hexCyan
	switch mood {
	case "alert":
		col = hexRed
	case "agent", "talk":
		col = hexPink
	case "happy":
		col = hexGreen
	}
	return lipgloss.NewStyle().Foreground(lipgloss.Color(col)).Bold(true).Render(dots[tick%len(dots)])
}

// ---------- dashboard ----------

func kindStyle(kind string) lipgloss.Style {
	switch kind {
	case kindFixme:
		return lipgloss.NewStyle().Foreground(cRed).Bold(true)
	case kindTodo:
		return lipgloss.NewStyle().Foreground(cAmber).Bold(true)
	case kindHack:
		return lipgloss.NewStyle().Foreground(cPink).Bold(true)
	case "possible-secret":
		return lipgloss.NewStyle().Foreground(cRed).Bold(true).Underline(true)
	case "oversized-file":
		return lipgloss.NewStyle().Foreground(cViolet).Bold(true)
	default:
		return lipgloss.NewStyle().Foreground(cDim).Bold(true)
	}
}

func (m model) dashView() string {
	mainW := m.mainW()
	bodyH := m.bodyH()
	row1H := 13
	if bodyH < 30 {
		row1H = 11
	}
	row2H := bodyH - row1H

	// ---- row 1: face + hero ----
	faceW := 31
	heroW := mainW - faceW - 1
	faceBody := renderFace(m.mood(), m.tick, faceW-4, row1H-3)
	moodLabel := map[string]string{
		"idle": "● ONLINE", "scan": "◎ SCANNING", "talk": "◉ STREAMING", "agent": "⚡ WORKING", "alert": "▲ ATTENTION", "happy": "★ CLEAN",
	}[m.mood()]
	faceCard := cardBox(faceW, "OMNI CORE", moodLabel, padBody(faceBody, row1H-3), true)
	heroCard := cardBox(heroW, "IDENTITY", "OMNI // ∞", padBody(m.heroBody(row1H-3), row1H-3), false)
	row1 := lipgloss.JoinHorizontal(lipgloss.Top, faceCard, " ", heroCard)

	// ---- row 2: workspace | findings | activity ----
	leftW := 36
	midW := 44
	rightW := mainW - leftW - midW - 2
	if rightW < 24 {
		midW = max(24, midW-(24-rightW))
		rightW = mainW - leftW - midW - 2
	}
	if rightW < 16 {
		leftW = 28
		rightW = max(12, mainW-leftW-midW-2)
	}
	inner2 := row2H - 3

	leftBody := m.workspaceBody(inner2)
	midBody := m.findingsBody(inner2)
	rightBody := m.activityBody(inner2)

	leftRight := ""
	if m.rep != nil {
		leftRight = fmt.Sprintf("git %d", m.rep.GitCommits)
		if m.rep.GitDirty {
			leftRight += " ●"
		}
	}
	cLeft := cardBox(leftW, "WORKSPACE", leftRight, padBody(leftBody, inner2), false)
	cMid := cardBox(midW, "FINDINGS", fmt.Sprintf("j/k · %d", len(m.findings())), padBody(midBody, inner2), false)
	cRight := cardBox(rightW, "ACTIVITY", "live feed", padBody(rightBody, inner2), false)
	row2 := lipgloss.JoinHorizontal(lipgloss.Top, cLeft, " ", cMid, " ", cRight)
	return row1 + "\n" + row2
}

func (m model) findings() []Finding {
	if m.rep == nil {
		return nil
	}
	return m.rep.Findings
}

func (m model) heroBody(h int) string {
	var sb strings.Builder
	logo := blockWordmark()
	// right of the block logo
	var id []string
	id = append(id, gradText("S A L A M E Y", hexPink, hexViolet, hexCyan))
	id = append(id, stBold.Render("THE MACHINE THAT BUILDS MACHINES"))
	id = append(id, stDim.Render("ONE BINARY. ZERO MERCY. ∞ POTENTIAL."))
	id = append(id, "")
	chips := pillPink("v"+version) + " " + pillGhost("charm.land") + " " + pillCyan("MCP 14 tools") + " " + pillGhost("Go 1.26")
	id = append(id, chips)
	rightBlock := strings.Join(id, "\n")
	joined := lipgloss.JoinHorizontal(lipgloss.Top, logo, "  ", rightBlock)
	sb.WriteString(joined + "\n")

	if m.rep == nil {
		sb.WriteString("\n" + stDim.Render("  scanning "+m.root+" …"))
		return sb.String()
	}
	r := m.rep
	sb.WriteString("\n")
	hs := healthStyle(r.Health)
	healthLine := "  " + stFaint.Render("HEALTH ") + gaugeBar(r.Health, 30) + "  " + hs.Render(fmt.Sprintf("%d/100", r.Health)) + "  " +
		pill(r.Grade, gradeHex(r.Health), hexInk, true) + "   " + stDim.Render("findings ") + stBold.Render(fmt.Sprint(len(r.Findings))) +
		"  " + stDim.Render("dups ") + stBold.Render(fmt.Sprint(len(r.Duplicates)))
	sb.WriteString(healthLine + "\n")

	pipe := []struct{ icon, label string }{
		{"◎", "SCAN"}, {"◈", "PLAN"}, {"▶", "VM"}, {"◈", "MEMORY"}, {"✦", "CHAT"},
	}
	var parts []string
	for i, p := range pipe {
		col := []string{hexPink, hexViolet, hexIndigo, hexCyan, hexGreen}[i%5]
		seg := lipgloss.NewStyle().Foreground(lipgloss.Color(col)).Bold(true).Render(p.icon + " " + p.label)
		parts = append(parts, seg)
	}
	sb.WriteString("  " + strings.Join(parts, stFaint.Render("  →  ")) + "\n")
	sb.WriteString("  " + kbd("c", "chat") + "  " + kbd("g", "run agent") + "  " + kbd("p", "plan") + "  " + kbd("v", "vm trace") + "  " + kbd("b", "memory"))
	lines := strings.Split(sb.String(), "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	return strings.Join(lines, "\n")
}

func gradeHex(s int) string {
	switch {
	case s >= 90:
		return hexGreen
	case s >= 75:
		return hexCyan
	case s >= 60:
		return hexAmber
	default:
		return hexRed
	}
}

func (m model) workspaceBody(limit int) string {
	if m.rep == nil {
		return stDim.Render(" scanning " + m.root + " …")
	}
	r := m.rep
	hs := healthStyle(r.Health)
	var lines []string
	lines = append(lines, justify(stDim.Render("  Health"), hs.Render(fmt.Sprintf("%d/100  %s", r.Health, r.Grade)), 32))
	lines = append(lines, "  "+gaugeBar(r.Health, 30))
	lines = append(lines, justify(stDim.Render("  Files"), stBold.Render(fmt.Sprint(r.Files)), 32))
	lines = append(lines, justify(stDim.Render("  Lines"), stBold.Render(fmt.Sprint(r.TotalLines)), 32))
	lines = append(lines, justify(stDim.Render("  Size"), stBold.Render(humanBytes(r.TotalBytes)), 32))
	gitTxt := fmt.Sprintf("%d commits · clean", r.GitCommits)
	if r.GitDirty {
		gitTxt = fmt.Sprintf("%d commits · ", r.GitCommits) + stWarn.Render("dirty ●")
	} else {
		gitTxt = fmt.Sprintf("%d commits · ", r.GitCommits) + stGood.Render("clean ✓")
	}
	lines = append(lines, lipgloss.NewStyle().Foreground(cDim).Render("  Git")+" "+gitTxt)
	lines = append(lines, "")

	type kv struct {
		k string
		v int
	}
	var ls []kv
	maxV := 1
	for k, v := range r.Languages {
		ls = append(ls, kv{k, v})
		if v > maxV {
			maxV = v
		}
	}
	for i := 1; i < len(ls); i++ {
		for j := i; j > 0 && ls[j].v > ls[j-1].v; j-- {
			ls[j], ls[j-1] = ls[j-1], ls[j]
		}
	}
	lines = append(lines, justify("  "+lipgloss.NewStyle().Foreground(cFaint).Bold(true).Render("LANGUAGES"), stFaint.Render("lines"), 32))
	for _, l := range ls[:min(6, len(ls))] {
		bw := int(math.Round(float64(l.v) / float64(maxV) * 10))
		if bw < 1 {
			bw = 1
		}
		bar := lipgloss.NewStyle().Foreground(lipgloss.Color(sampleGradient(float64(l.v)/float64(maxV), gradientStops))).Render(strings.Repeat("█", bw))
		lines = append(lines, justify("  "+stBold.Render(fmt.Sprintf("%-9s", truncate(l.k, 9)))+" "+bar, stDim.Render(fmt.Sprint(l.v)), 32))
	}
	lines = append(lines, "")
	lines = append(lines, "  "+lipgloss.NewStyle().Foreground(cFaint).Bold(true).Render("LARGEST FILES"))
	for _, f := range r.Largest[:min(4, len(r.Largest))] {
		lines = append(lines, justify("  "+stDim.Render(truncate(f.Path, 22)), stFaint.Render(humanBytes(f.Bytes)), 32))
	}
	if len(lines) > limit {
		lines = lines[:limit]
	}
	return strings.Join(lines, "\n")
}

func (m model) findingsBody(limit int) string {
	fs := m.findings()
	if len(fs) == 0 {
		art := []string{
			"",
			"  " + lipgloss.NewStyle().Foreground(cGreen).Bold(true).Render("✓  ZERO FINDINGS"),
			"",
			"  " + stDim.Render("No issue markers, no secret patterns,"),
			"  " + stDim.Render("no duplicates. The workspace is clean."),
			"",
			"  " + kbd("r", "rescan") + "  " + kbd("e", "export report"),
			"",
			"  " + lipgloss.NewStyle().Foreground(cFaint).Render("Try it on another repo:"),
			"  " + stCyan.Render("salamey /path/to/project"),
		}
		return strings.Join(art, "\n")
	}
	var lines []string
	width := 42
	per := 2
	if limit < 22 {
		per = 1
	}
	for i, f := range fs {
		if len(lines)+per > limit {
			lines = append(lines, stFaint.Render(fmt.Sprintf("  … +%d more findings", len(fs)-i)))
			break
		}
		cursor := "  "
		if i == m.sel {
			cursor = stPink.Render("▸ ")
		}
		kind := fmt.Sprintf("%-14s", truncate(f.Kind, 14))
		lines = append(lines, cursor+kindStyle(f.Kind).Render(kind)+stFaint.Render(truncate(f.Path, 20)+fmt.Sprintf(":%d", f.Line)))
		if per == 2 {
			lines = append(lines, "    "+stDim.Render(truncate(strings.ReplaceAll(f.Text, "\n", " "), width)))
		}
	}
	return strings.Join(lines, "\n")
}

func (m model) activityBody(limit int) string {
	var lines []string
	lines = append(lines, "  "+lipgloss.NewStyle().Foreground(cFaint).Bold(true).Render("EVENT STREAM")+" "+stFaint.Render("newest first"))
	lines = append(lines, "")
	width := m.termW() - sidebarW - 1 - 36 - 44 - 2 - 4
	if width < 20 {
		width = 30
	}
	avail := limit - 2
	used := 0
	for i := len(m.activity) - 1; i >= 0 && used < avail; i-- {
		a := m.activity[i]
		ic, col := iconForKind(a.kind)
		if a.kind == "SCAN" {
			ic, col = "◎", hexCyan
		} else if a.kind == "BOOT" {
			ic, col = "◆", hexPink
		} else if a.kind == "CHAT" {
			ic, col = "✦", hexCyan
		} else if a.kind == "MODEL" {
			ic, col = "◇", hexViolet
		} else if a.kind == "EXPORT" {
			ic, col = "⇩", hexGreen
		} else if a.kind == "APPROVE" {
			ic, col = "✔", hexGreen
		}
		icon := lipgloss.NewStyle().Foreground(lipgloss.Color(col)).Bold(true).Render(ic)
		txt := clipANSI(a.text, width)
		lines = append(lines, fmt.Sprintf("  %s %s %s", stFaint.Render(a.at), icon, stText.Render(txt)))
		used++
	}
	return strings.Join(lines, "\n")
}

// ---------- chat ----------

func wrapPlain(s string, w int) []string {
	if w < 8 {
		w = 8
	}
	var out []string
	for _, para := range strings.Split(s, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		cur := ""
		for _, wd := range words {
			if cur == "" {
				cur = wd
				continue
			}
			if lipgloss.Width(cur)+1+lipgloss.Width(wd) <= w {
				cur += " " + wd
			} else {
				out = append(out, cur)
				cur = wd
			}
		}
		if cur != "" {
			out = append(out, cur)
		}
	}
	return out
}

func (m model) chatView() string {
	mainW := m.mainW()
	inner := mainW - 4
	bodyLines := m.cardH()

	right := m.provider.Name + " · " + m.provider.Model
	if m.streaming {
		right = "● streaming"
	}
	var blocks [][]string
	for _, msg := range m.msgs {
		switch msg.Role {
		case "user":
			ws := wrapPlain(msg.Content, inner-6)
			var bl []string
			for i, ln := range ws {
				if i == 0 {
					bl = append(bl, pill("YOU", hexCyan, hexInk, true)+" "+stBold.Render(ln))
				} else {
					bl = append(bl, "    "+stText.Render(ln))
				}
			}
			bl = append(bl, "")
			blocks = append(blocks, bl)
		case "assistant":
			ws := wrapPlain(strings.TrimSpace(msg.Content), inner-7)
			var bl []string
			for i, ln := range ws {
				if i == 0 {
					bl = append(bl, pill("OMNI", hexPink, hexInk, true)+" "+stText.Render(ln))
				} else {
					bl = append(bl, "       "+stText.Render(ln))
				}
			}
			bl = append(bl, "")
			blocks = append(blocks, bl)
		default:
			ws := wrapPlain(msg.Content, inner-6)
			var bl []string
			for _, ln := range ws {
				bl = append(bl, "  "+stFaint.Render("⚙ "+ln))
			}
			bl = append(bl, "")
			blocks = append(blocks, bl)
		}
	}

	budget := bodyLines - 8 // header + input area
	var shown []string
	used := 0
	hidden := false
	for i := len(blocks) - 1; i >= 0; i-- {
		if used+len(blocks[i]) > budget {
			hidden = i >= 0 && len(shown) > 0
			break
		}
		shown = append(blocks[i], shown...)
		used += len(blocks[i])
	}

	var sb strings.Builder
	sb.WriteString(stFaint.Render("  model ") + " " + stBold.Render(m.provider.Name+" / "+m.provider.Model) + stFaint.Render("   tools: read · list · grep · write · shell (approval)"))
	sb.WriteString("\n" + stFaint.Render("  "+strings.Repeat("─", inner-2)) + "\n")
	if hidden {
		sb.WriteString(stFaint.Render("  … earlier messages hidden · ctrl+u clears input") + "\n")
	}
	if len(m.msgs) == 0 {
		sb.WriteString("\n")
		sb.WriteString("  " + gradText("ASK ANYTHING ABOUT THIS CODEBASE") + "\n\n")
		sb.WriteString("  " + stDim.Render("Streaming chat with tool use. The agent can read files, search") + "\n")
		sb.WriteString("  " + stDim.Render("the repo, and (with your approval) write files or run shell commands.") + "\n\n")
		tips := []string{
			kbd("a", "on dashboard: analyse all findings automatically"),
			kbd("m", "pick a provider: OpenAI · Anthropic · OpenRouter · Ollama · LM Studio"),
			kbd("esc", "back to the cockpit"),
		}
		for _, t := range tips {
			sb.WriteString("  " + t + "\n")
		}
		sb.WriteString("\n  " + stFaint.Render("session transcript → .salamey/last-session.md"))
	} else {
		current := strings.Join(shown, "\n")
		curLines := strings.Split(current, "\n")
		// keep only what fits
		if len(curLines) > budget {
			curLines = curLines[len(curLines)-budget:]
		}
		sb.WriteString(strings.Join(curLines, "\n"))
	}
	// fill to fixed height
	curCount := strings.Count(sb.String(), "\n") + 1
	pad := bodyLines - 4 - curCount
	if pad < 1 {
		pad = 1
	}
	sb.WriteString(strings.Repeat("\n", pad))

	if m.streaming {
		spin := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}[m.tick%10]
		sb.WriteString("  " + stPink.Render(spin+" OMNI is thinking…") + "\n")
	} else if m.approval != nil {
		sb.WriteString("  " + pillAmber("APPROVAL REQUIRED") + " " + stWarn.Render(fmt.Sprintf("%s %v", m.approval.name, m.approval.args)) + "  " + kbd("y", "approve") + " " + kbd("n", "reject") + "\n")
	} else {
		sb.WriteString("\n")
	}
	inputBox := lipgloss.NewStyle().
		Background(lipgloss.Color(hexPanel2)).
		Border(lipgloss.RoundedBorder()).
		BorderForegroundBlend(lipgloss.Color(hexPink), lipgloss.Color(hexViolet), lipgloss.Color(hexCyan)).
		Padding(0, 1).
		Width(inner).
		Render(lipgloss.NewStyle().Foreground(cCyan).Bold(true).Render("› ") + m.input + stPink.Render("▌"))
	sb.WriteString(inputBox + "\n")
	sb.WriteString("  " + stFaint.Render("enter · send     esc · dashboard     ctrl+u · clear"))

	body := padBody(strings.Join(strings.Split(sb.String(), "\n"), "\n"), bodyLines)
	return cardBox(mainW, "AI CODING AGENT", right, body, true)
}

// ---------- models ----------

func (m model) modelsView() string {
	mainW := m.mainW()
	var lines []string
	lines = append(lines, stDim.Render("  Choose a model provider. Keys come from environment variables; local runtimes need none.")+"\n")
	for i, p := range Presets {
		hasKey := os.Getenv(p.APIKey) != ""
		local := strings.Contains(p.Name, "local")
		var keyPill string
		switch {
		case hasKey:
			keyPill = pillGreen("KEY SET")
		case local:
			keyPill = pillCyan("NO KEY")
		default:
			keyPill = pill("KEY MISSING", hexPanel3, hexDim, false)
		}
		active := p.Name == m.provider.Name
		marker := "  "
		nameStyle := stBold
		if i == m.presetSel {
			marker = stPink.Render("▸ ")
			nameStyle = lipgloss.NewStyle().Foreground(cPink).Bold(true)
		}
		row := fmt.Sprintf("%s%-22s %-30s %-12s %-18s", marker, nameStyle.Render(p.Name), stDim.Render(p.Model), stFaint.Render(p.APIKey), keyPill)
		if active {
			row += "  " + pillPink("● ACTIVE")
		}
		if i == m.presetSel {
			row = marker + lipgloss.NewStyle().Background(lipgloss.Color(hexPanel2)).Render(fmt.Sprintf(" %-21s %-30s %-20s ", nameStyle.Render(p.Name), stText.Render(p.Model), keyPill)) + func() string {
				if active {
					return "  " + pillPink("● ACTIVE")
				}
				return ""
			}()
		}
		lines = append(lines, row)
		lines = append(lines, "    "+stFaint.Render(p.BaseURL))
		lines = append(lines, "")
	}
	lines = append(lines, "  "+lipgloss.NewStyle().Foreground(cFaint).Bold(true).Render("OVERRIDES"))
	lines = append(lines, "  "+stDim.Render("SALAMEY_PROVIDER=OpenAI  SALAMEY_MODEL=...  SALAMEY_BASE_URL=...  SALAMEY_API_KEY=..."))
	lines = append(lines, "  "+stDim.Render("Anything OpenAI-compatible works: Ollama, LM Studio, vLLM, Groq, Together, custom gateways."))
	lines = append(lines, "")
	lines = append(lines, "  "+kbd("j/k", "choose")+"   "+kbd("enter", "activate")+"   "+kbd("esc", "back"))
	body := padBody(strings.Join(lines, "\n"), m.cardH())
	return cardBox(mainW, "MODEL PROVIDERS", fmt.Sprintf("%d available", len(Presets)), body, true)
}

// ---------- help ----------

func (m model) helpView() string {
	mainW := m.mainW()
	var lines []string
	lines = append(lines, "  "+gradText("SALAMEY OMNI — KEYMAP & CONCEPTS")+"\n")
	lines = append(lines, "")
	lines = append(lines, "  "+lipgloss.NewStyle().Foreground(cFaint).Bold(true).Render("DASHBOARD"))
	lines = append(lines, "  "+kbd("c", "chat with AI")+"    "+kbd("a", "ask AI about findings")+"    "+kbd("g", "run offline agent"))
	lines = append(lines, "  "+kbd("p", "beam + MC plan")+"    "+kbd("v", "VM inspector")+"    "+kbd("b", "memory bank")+"    "+kbd("m", "models"))
	lines = append(lines, "  "+kbd("j/k", "navigate findings")+"    "+kbd("r", "rescan")+"    "+kbd("e", "export reports")+"    "+kbd("q", "quit"))
	lines = append(lines, "")
	lines = append(lines, "  "+lipgloss.NewStyle().Foreground(cFaint).Bold(true).Render("CHAT & AGENT"))
	lines = append(lines, "  "+kbd("enter", "send")+"    "+kbd("esc", "back")+"    "+kbd("ctrl+u", "clear input")+"    "+kbd("ctrl+c", "cancel + quit"))
	lines = append(lines, "  "+kbd("y", "approve tool")+"    any other key rejects. write_file and run_shell always ask first.")
	lines = append(lines, "")
	lines = append(lines, "  "+lipgloss.NewStyle().Foreground(cFaint).Bold(true).Render("COMPONENTS"))
	rows := [][2]string{
		{"OMNI TUI", "charm.land BubbleTea v2 + Lipgloss v2 cockpit"},
		{"SALAMEY VM", "stack machine · 64 KiB · 8 regs · assembler + bytecode SVM1"},
		{"PLANNER", "beam search + Monte-Carlo rollouts over fix actions"},
		{"MEMORY", "persistent 64-dim hashed embeddings in .salamey/memory.jsonl"},
		{"SCANNER", "deterministic repo health, secrets, issue markers, duplicates"},
		{"AI", "OpenAI · Anthropic · OpenRouter · xAI · DeepSeek · Ollama · LM Studio"},
		{"MCP SERVER", "salamey-mcp · 14 tools · stdio JSON-RPC"},
	}
	for _, r := range rows {
		lines = append(lines, "  "+stCyan.Render(fmt.Sprintf("%-12s", r[0]))+" "+stDim.Render(r[1]))
	}
	lines = append(lines, "")
	lines = append(lines, "  "+lipgloss.NewStyle().Foreground(cFaint).Bold(true).Render("CLI"))
	lines = append(lines, "  "+stDim.Render("salamey scan . --json · salamey plan . · salamey ask \"…\" . · salamey agent --offline ."))
	lines = append(lines, "  "+stDim.Render("salamey vm run|trace|compile|runbc|dis FILE · salamey memory add|list|recall"))
	lines = append(lines, "")
	lines = append(lines, "  "+stFaint.Render("Reports: REPORT.md · report.json · report.html (press e on dashboard)"))
	body := padBody(strings.Join(lines, "\n"), m.cardH())
	return cardBox(mainW, "HELP", "keys · env · components", body, false)
}

func lookupEnv(k string) (string, bool) {
	v := getenv(k)
	return v, v != ""
}

var _ = time.Now
