package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// ---------- agent ----------

func (m model) startOfflineAgent() (tea.Model, tea.Cmd) {
	m.mode = vAgent
	m.agentLog = nil
	m.agentRunning = true
	m.status = "agent working…"
	m.addLog("AGENT", "offline run started · scan → plan → grep → vm")
	ctx, cancel := context.WithCancel(context.Background())
	m.agentCancel = cancel
	ch := make(chan AgentEvent, 64)
	m.agentCh = ch
	root := m.root
	go func() {
		defer close(ch)
		_, _ = RunAgentOffline(ctx, root, "audit demo", func(e AgentEvent) {
			ch <- e
		})
	}()
	return m, listenAgentCmd(ch)
}

func wrapIndent(s, firstPrefix, contPrefix string, w int) []string {
	lines := wrapPlain(s, max(8, w-lipgloss.Width(contPrefix)))
	if len(lines) == 0 {
		return []string{firstPrefix}
	}
	out := make([]string, 0, len(lines))
	for i, ln := range lines {
		if i == 0 {
			out = append(out, firstPrefix+ln)
		} else {
			out = append(out, contPrefix+ln)
		}
	}
	return out
}

func renderAgentEvent(e AgentEvent, w int) []string {
	ic, col := iconForKind(e.Kind)
	step := lipgloss.NewStyle().Foreground(cFaint).Render(fmt.Sprintf("[%d]", e.Step))
	icon := lipgloss.NewStyle().Foreground(lipgloss.Color(col)).Bold(true).Render(ic)
	label := lipgloss.NewStyle().Foreground(lipgloss.Color(col)).Bold(true).Render(fmt.Sprintf("%-6s", e.Kind))
	prefix := " " + step + " " + icon + " " + label + " "
	cont := "                   "
	var lines []string
	switch e.Kind {
	case "TOOL":
		lines = wrapIndent(e.Text, prefix, cont, w)
		// highlight the tool line in cyan
		for i := range lines {
			lines[i] = strings.Replace(lines[i], e.Text, stCyan.Render(e.Text), 1)
		}
	case "ANSWER":
		lines = wrapIndent(e.Text, "", "  ", w)
		for i := range lines {
			lines[i] = stBold.Render(lines[i])
		}
		lines = append([]string{" " + step + " " + icon + " " + pill("ANSWER", hexAmber, hexInk, true) + "  " + stFaint.Render("─ "+strings.Repeat("─", max(0, 10)))}, lines...)
	case "ERROR":
		lines = wrapIndent(e.Text, prefix, cont, w)
		for i := range lines {
			lines[i] = strings.Replace(lines[i], e.Text, stBad.Render(e.Text), 1)
		}
	case "RESULT":
		lines = wrapIndent(e.Text, prefix, cont, w)
		for i := range lines {
			lines[i] = strings.Replace(lines[i], e.Text, stDim.Render(e.Text), 1)
		}
	default:
		lines = wrapIndent(e.Text, prefix, cont, w)
	}
	return lines
}

func (m model) agentView() string {
	mainW := m.mainW()
	inner := mainW - 4
	bodyLines := m.cardH()

	var header []string
	header = append(header, "  "+stDim.Render("Deterministic offline agent — runs the real tool pipeline without an LLM."))
	pills := pillCyan("scan") + stFaint.Render(" → ") + pill(pillPlain("plan"), hexViolet, hexInk, true) + stFaint.Render(" → ") + pillPink("grep") + stFaint.Render(" → ") + pill(pillPlain("vm"), hexAmber, hexInk, true)
	header = append(header, "  "+pills+"   "+kbd("g", "run again")+" "+kbd("esc", "dashboard"))
	header = append(header, "  "+stFaint.Render(strings.Repeat("─", inner-4)))
	header = append(header, "")

	var evLines []string
	for _, e := range m.agentLog {
		if e.Kind == "DONE" {
			continue
		}
		evLines = append(evLines, renderAgentEvent(e, inner-2)...)
		if e.Kind == "ANSWER" {
			evLines = append(evLines, "")
		}
	}

	footer := []string{""}
	if m.agentRunning {
		spin := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}[m.tick%10]
		footer = append(footer, "  "+stPink.Render(spin+" agent working…")+"  "+equalizer(m.tick, 8))
	} else if len(m.agentLog) > 0 {
		footer = append(footer, "  "+stGood.Render("✔ agent finished")+"  "+stDim.Render("— press [g] to run again or [esc] to return"))
	} else {
		footer = append(footer, "  "+stDim.Render("idle — press [g] to launch the offline agent"))
	}

	budget := bodyLines - len(header) - len(footer)
	if len(evLines) > budget {
		evLines = evLines[len(evLines)-budget:]
	}
	all := append(header, evLines...)
	all = append(all, footer...)
	body := padBody(strings.Join(all, "\n"), bodyLines)
	right := "idle"
	if m.agentRunning {
		right = "● running"
	} else if len(m.agentLog) > 0 {
		right = "✔ finished"
	}
	return cardBox(mainW, "AGENT RUNTIME", right, body, true)
}

func pillPlain(s string) string { return s }

// ---------- plan ----------

func (m model) planView() string {
	mainW := m.mainW()
	inner := mainW - 4
	bodyLines := m.cardH()
	var lines []string
	if m.rep == nil {
		body := padBody("  scanning "+m.root+" …", bodyLines)
		return cardBox(mainW, "PLANNER", "waiting for scan", body, false)
	}
	lines = append(lines, "  "+stDim.Render("Deterministic fix ordering — beam search over action sequences, verified by Monte-Carlo rollouts."))
	lines = append(lines, "  "+pillPink("beam width 8")+"  "+pill(pillPlain("rollouts 1500"), hexViolet, hexInk, true)+"  "+pillCyan("deterministic LCG")+"  "+pillGhost(fmt.Sprintf("findings %d", len(m.rep.Findings))))
	lines = append(lines, "  "+stFaint.Render(strings.Repeat("─", inner-4)))
	lines = append(lines, "")

	plan := Plan(m.rep)
	if len(plan) == 0 {
		lines = append(lines, "")
		art := []string{
			"", "   " + lipgloss.NewStyle().Foreground(cGreen).Bold(true).Render("✓  NOTHING TO FIX"),
			"", "   " + stDim.Render("The planner found no actionable findings."),
			"   " + stDim.Render("Zero loose ends. Ship it. 🚀"), "",
			"   " + kbd("esc", "dashboard") + "  " + kbd("v", "inspect the VM") + "  " + kbd("g", "run the agent"),
		}
		lines = append(lines, art...)
		return cardBox(mainW, "PLANNER", "clean", padBody(strings.Join(lines, "\n"), bodyLines), false)
	}

	maxScore := 1
	for _, a := range plan {
		if sc := actionScore(a); sc > maxScore {
			maxScore = sc
		}
	}
	lines = append(lines, "  "+lipgloss.NewStyle().Foreground(cFaint).Bold(true).Render("#  ACTION           COUNT   SCORE   IMPACT"))
	for i, a := range plan {
		sc := actionScore(a)
		bw := max(1, int(float64(sc)/float64(maxScore)*22))
		bar := lipgloss.NewStyle().Foreground(lipgloss.Color(sampleGradient(float64(sc)/float64(maxScore), gradientStops))).Bold(true).Render(strings.Repeat("█", bw)) +
			lipgloss.NewStyle().Foreground(cBorder).Render(strings.Repeat("░", 22-bw))
		lines = append(lines, fmt.Sprintf("  %s %s %s %s %s",
			stFaint.Render(fmt.Sprintf("%d", i+1)),
			kindStyle(a.Kind).Render(fmt.Sprintf("%-15s", truncate(a.Kind, 15))),
			stBold.Render(fmt.Sprintf("x%-6d", a.Count)),
			stText.Render(fmt.Sprintf("%-7d", sc)),
			bar))
		lines = append(lines, fmt.Sprintf("     %s", stFaint.Render(fmt.Sprintf("value %d · cost %d · risk %d · world model: value×count − 3·cost − 5·risk", a.Value, a.Cost, a.Risk))))
	}
	lines = append(lines, "")
	lines = append(lines, "  "+stFaint.Render(strings.Repeat("─", inner-4)))
	lines = append(lines, "")

	mc, sc := PlanMC(m.rep, 1500)
	lines = append(lines, "  "+gradText("MONTE-CARLO VERIFIED ORDER")+"  "+pill(pillPlain(fmt.Sprintf("rollout score %.1f", sc)), hexGreen, hexInk, true))
	lines = append(lines, "")
	var chips []string
	for i, a := range mc {
		chips = append(chips, kindStyle(a.Kind).Render(fmt.Sprintf("%d. %s", i+1, a.Kind)))
	}
	lines = append(lines, "  "+strings.Join(chips, stFaint.Render("  →  ")))
	lines = append(lines, "")
	lines = append(lines, "  "+stDim.Render("Each rollout perturbs the world model with deterministic LCG noise and re-scores the ordering."))
	lines = append(lines, "  "+stDim.Render("Same repo state → same plan, every run. No network, no randomness."))
	lines = append(lines, "")
	lines = append(lines, "  "+kbd("esc", "dashboard")+"  "+kbd("r", "rescan")+"  "+kbd("e", "export reports"))
	body := padBody(strings.Join(lines, "\n"), bodyLines)
	return cardBox(mainW, "PLANNER — BEAM + MONTE-CARLO", fmt.Sprintf("%d actions", len(plan)), body, true)
}

// ---------- VM ----------

const vmDemoSource = `PUSH 0
SETR 0
PUSH 1
SETR 1
PUSH 0
SETR 2
loop:
GETR 2
PUSH 10
SUB
JZ done
GETR 1
SETR 3
GETR 0
GETR 1
ADD
SETR 1
GETR 3
SETR 0
GETR 2
PUSH 1
ADD
SETR 2
JMP loop
done:
GETR 1
PRINT
PUSH 0
HALT
`

func (m model) vmView() string {
	mainW := m.mainW()
	inner := mainW - 4
	bodyLines := m.cardH()
	var lines []string

	trace, code, out, err := TraceRun(m.root, vmDemoSource, 0)
	steps := len(trace)
	var exit int64
	if err == nil {
		exit = code
	}
	lines = append(lines, "  "+stDim.Render("SALAMEY VM demo — fib(10) on our own stack machine (64 KiB RAM · 1K stack · 8 registers)."))
	lines = append(lines, "  "+
		pill(pillPlain("OUTPUT "+strings.TrimSpace(out)), hexGreen, hexInk, true)+" "+
		pillCyan(fmt.Sprintf("STEPS %d", steps))+" "+
		pill(pillPlain(fmt.Sprintf("EXIT %d", exit)), hexViolet, hexInk, true)+" "+
		pillGhost("INSNS 27")+" "+pillGhost("64 KiB")+" "+pillGhost("SVM1 bytecode"))
	lines = append(lines, "")

	// left: disassembly + final registers; right: execution trace
	leftW := 48
	rightW := inner - leftW - 2
	if rightW < 40 {
		leftW = max(24, inner/2)
		rightW = inner - leftW - 2
	}

	var left []string
	left = append(left, "  "+lipgloss.NewStyle().Foreground(cFaint).Bold(true).Render("DISASSEMBLY"))
	if prog, aerr := Assemble(vmDemoSource); aerr == nil {
		dis := strings.Split(strings.TrimRight(Disassemble(prog), "\n"), "\n")
		ln := 0
		maxDis := max(8, bodyLines-17)
		for i, l := range dis {
			if len(left) >= maxDis {
				left = append(left, fmt.Sprintf("  %s", stFaint.Render(fmt.Sprintf("… %d more instructions", len(dis)-i))))
				break
			}
			trim := strings.TrimSpace(l)
			switch {
			case strings.HasSuffix(trim, ":"):
				left = append(left, "  "+lipgloss.NewStyle().Foreground(cAmber).Bold(true).Render(trim))
			default:
				ln++
				parts := strings.Fields(trim)
				rendered := ""
				if len(parts) > 0 {
					opCol := hexCyan
					switch parts[0] {
					case "JMP", "JZ", "JNZ", "JL", "JGE", "CALL", "RET":
						opCol = hexPink
					case "PRINT", "HALT":
						opCol = hexGreen
					}
					rendered = lipgloss.NewStyle().Foreground(lipgloss.Color(opCol)).Bold(true).Render(fmt.Sprintf("%-7s", parts[0]))
					if len(parts) > 1 {
						rendered += " " + stText.Render(strings.Join(parts[1:], " "))
					}
				}
				left = append(left, "  "+stFaint.Render(fmt.Sprintf("%02d ", ln))+" "+rendered)
			}
		}
	}
	left = append(left, "", "  "+lipgloss.NewStyle().Foreground(cFaint).Bold(true).Render("FINAL REGISTERS"))
	if len(trace) > 0 {
		last := trace[len(trace)-1]
		var regs []string
		for i, v := range last.Regs {
			regs = append(regs, stFaint.Render(fmt.Sprintf("R%d", i))+stBold.Render(fmt.Sprintf("=%-3d", v)))
		}
		left = append(left, "  "+strings.Join(regs[:4], " "))
		left = append(left, "  "+strings.Join(regs[4:], " "))
		left = append(left, "", "  "+lipgloss.NewStyle().Foreground(cFaint).Bold(true).Render("STACK SNAPSHOT")+"  "+stFaint.Render(fmt.Sprintf("sp=%d", last.SP)))
		stack := last.Stack
		if len(stack) > 8 {
			stack = stack[len(stack)-8:]
		}
		var vals []string
		for _, v := range stack {
			vals = append(vals, stText.Render(fmt.Sprint(v)))
		}
		left = append(left, "  "+stDim.Render("stack ▸ ")+strings.Join(vals, " ")+stDim.Render(" ◂"))
	}

	var right []string
	right = append(right, "  "+lipgloss.NewStyle().Foreground(cFaint).Bold(true).Render("EXECUTION TRACE")+"  "+stFaint.Render("(last steps · live register + stack state)"))
	right = append(right, "  "+stFaint.Render(fmt.Sprintf("%-5s %-4s %-7s %-4s %-4s %-4s %-11s %s", "STEP", "PC", "OP", "ARG", "SP", "TOP", "OUTPUT", "REGS")))
	rows := bodyLines - 8
	if rows < 6 {
		rows = 6
	}
	start := 0
	if len(trace) > rows {
		start = len(trace) - rows
	}
	var prevRegs [8]int64
	for i := 0; i < start; i++ {
		prevRegs = trace[i].Regs
	}
	for i := start; i < len(trace); i++ {
		s := trace[i]
		top := "-"
		if v, ok := s.Top(); ok {
			top = fmt.Sprint(v)
		}
		outCol := "-"
		if strings.TrimSpace(s.Output) != "" {
			outCol = truncate(strings.ReplaceAll(strings.TrimSpace(s.Output), "\n", ","), 10)
		}
		changed := s.ChangedRegs(prevRegs)
		prevRegs = s.Regs
		if len(changed) > 12 {
			changed = changed[:12]
		}
		if changed == "" {
			changed = "-"
		}
		line := fmt.Sprintf("  %s %s %s %s %s %s %s %s",
			stFaint.Render(fmt.Sprintf("%-5d", i+1)),
			stDim.Render(fmt.Sprintf("%-4d", s.PC)),
			lipgloss.NewStyle().Foreground(cCyan).Bold(true).Render(fmt.Sprintf("%-7s", s.Op)),
			stText.Render(fmt.Sprintf("%-4d", s.Arg)),
			stDim.Render(fmt.Sprintf("%-4d", s.SP)),
			stText.Render(fmt.Sprintf("%-4s", top)),
			lipgloss.NewStyle().Foreground(cGreen).Render(fmt.Sprintf("%-11s", outCol)),
			lipgloss.NewStyle().Foreground(cViolet).Render(changed),
		)
		if i == len(trace)-1 {
			line = stGood.Render("▸ ") + line[2:]
		}
		right = append(right, line)
	}
	if err != nil {
		right = append(right, "  "+stBad.Render("runtime error: "+err.Error()))
	}

	// join left/right
	maxLines := max(len(left), len(right))
	for i := 0; i < maxLines; i++ {
		l, r := "", ""
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		lines = append(lines, fitWidth(l, leftW)+"  "+r)
	}
	lines = append(lines, "")
	lines = append(lines, "  "+kbd("esc", "dashboard")+"  "+stDim.Render("CLI:")+" "+stCyan.Render("salamey vm trace examples/fib.svm")+"  "+stFaint.Render("· compile · runbc · dis"))
	body := padBody(strings.Join(lines, "\n"), bodyLines)
	return cardBox(mainW, "SALAMEY VM", fmt.Sprintf("fib(10)=%s · %d steps", strings.TrimSpace(out), steps), body, true)
}

// ---------- memory ----------

func memKindHex(kind string) string {
	switch kind {
	case "fact":
		return hexCyan
	case "decision":
		return hexAmber
	case "note":
		return hexViolet
	default:
		return hexPink
	}
}

func (m model) memoryView() string {
	mainW := m.mainW()
	inner := mainW - 4
	bodyLines := m.cardH()
	ents := LoadMemory(m.root)
	var lines []string
	lines = append(lines, "  "+stDim.Render("Persistent associative memory — 64-dim hashed bag-of-words embeddings, cosine + lexical + recency."))
	lines = append(lines, "  "+
		pillPink(fmt.Sprintf("%d entries", len(ents)))+" "+
		pillGhost(".salamey/memory.jsonl")+" "+
		pillCyan("64-dim")+" "+pill(pillPlain("no network"), hexViolet, hexInk, true)+" "+pillGhost("deterministic recall"))
	lines = append(lines, "  "+stFaint.Render(strings.Repeat("─", inner-4)))
	lines = append(lines, "")

	if len(ents) == 0 {
		art := []string{
			"", "   " + gradText("◈  MEMORY BANK EMPTY"), "",
			"   " + stDim.Render("Store facts, decisions and notes the machine should remember across sessions:"), "",
			"   " + stCyan.Render(`salamey memory add "SALAMEY VM has 64 KiB memory and 8 registers" --kind fact`),
			"   " + stCyan.Render(`salamey memory add "Planner ranks fixes by value, cost, risk" --kind decision`),
			"   " + stCyan.Render(`salamey memory recall "how much memory does the VM have" 3`), "",
			"   " + stDim.Render("MCP clients (OpenCode etc.) can use salamey_remember and salamey_recall directly."), "",
			"   " + kbd("esc", "dashboard") + "  " + kbd("g", "run agent") + "  " + kbd("v", "inspect VM"),
		}
		lines = append(lines, art...)
		return cardBox(mainW, "MEMORY BANK", "0 entries", padBody(strings.Join(lines, "\n"), bodyLines), false)
	}

	// newest at the bottom, render from newest backwards but display chronologically
	start := 0
	var rendered [][]string
	total := 0
	budget := bodyLines - 6
	for i := len(ents) - 1; i >= 0; i-- {
		e := ents[i]
		kind := e.Kind
		if kind == "" {
			kind = "note"
		}
		ts := e.Time
		if t, err := time.Parse(time.RFC3339, e.Time); err == nil {
			ts = t.Local().Format("2006-01-02 15:04:05")
		}
		block := []string{"  " + pill(" "+strings.ToUpper(kind)+" ", memKindHex(kind), hexInk, true) + " " + stFaint.Render(ts)}
		for _, wl := range wrapPlain(e.Text, inner-8) {
			block = append(block, "    "+stText.Render(wl))
		}
		block = append(block, "")
		if total+len(block) > budget {
			break
		}
		rendered = append(rendered, block)
		total += len(block)
		start = i
	}
	// reverse to chronological
	for i, j := 0, len(rendered)-1; i < j; i, j = i+1, j-1 {
		rendered[i], rendered[j] = rendered[j], rendered[i]
	}
	if start > 0 {
		lines = append(lines, "  "+stFaint.Render(fmt.Sprintf("… %d earlier entries hidden — run: salamey memory list", start)))
		lines = append(lines, "")
	}
	for _, b := range rendered {
		lines = append(lines, b...)
	}
	lines = append(lines, "  "+kbd("esc", "dashboard")+"  "+stDim.Render("recall:")+" "+stCyan.Render(`salamey memory recall "your question" 5`))
	body := padBody(strings.Join(lines, "\n"), bodyLines)
	return cardBox(mainW, "MEMORY BANK", fmt.Sprintf("%d entries · newest first", len(ents)), body, true)
}
