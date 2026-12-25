package main

import (
	"fmt"
	"strings"
)

func (m model) planView() string {
	var sb strings.Builder
	sb.WriteString(stTitle.Render("BEAM + MONTE-CARLO PLAN") + stDim.Render("  — deterministic fix ordering\n\n"))
	if m.rep == nil {
		return stPanel.Render("Scanning " + m.root + " …")
	}
	plan := Plan(m.rep)
	if len(plan) == 0 {
		sb.WriteString(stGood.Render("  Nothing to fix. Ship it. 🚀\n"))
		return stPanel.Render(sb.String())
	}
	for i, a := range plan {
		fmt.Fprintf(&sb, "  %d. %-16s x%-3d value=%-3d cost=%-2d risk=%-2d score=%d\n", i+1, a.Kind, a.Count, a.Value, a.Cost, a.Risk, actionScore(a))
	}
	mc, sc := PlanMC(m.rep, 1500)
	sb.WriteString("\n" + stTitle.Render("MC-VERIFIED ORDER") + fmt.Sprintf("  rollout=%.1f\n  ", sc))
	for _, a := range mc {
		sb.WriteString(a.Kind + "  ")
	}
	sb.WriteString("\n\n" + stDim.Render("World model: value × count − 3·cost − 5·risk, with ±noise rollouts (deterministic LCG)."))
	return stPanel.Render(sb.String())
}

func (m model) vmView() string {
	const demo = `PUSH 0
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
	var sb strings.Builder
	sb.WriteString(stTitle.Render("SALAMEY VM") + stDim.Render("  — stack machine · 64 KiB memory · 8 regs · assembler + bytecode\n\n"))
	if prog, err := Assemble(demo); err == nil {
		sb.WriteString(stDim.Render("  demo: fib(10)\n"))
		code, out, steps, err := RunSource(m.root, demo)
		if err == nil {
			sb.WriteString(fmt.Sprintf("  output=%s  steps=%d  exit=%d\n\n", strings.TrimSpace(out), steps, code))
		}
		dis := Disassemble(prog)
		lines := strings.Split(strings.TrimRight(dis, "\n"), "\n")
		for i, l := range lines {
			if i >= 16 {
				sb.WriteString(stDim.Render(fmt.Sprintf("  … %d more instructions\n", len(lines)-16)))
				break
			}
			sb.WriteString("  " + l + "\n")
		}
	}
	sb.WriteString("\n" + stDim.Render("CLI: salamey vm run examples/fib.svm · vm compile · vm runbc · vm dis"))
	return stPanel.Render(sb.String())
}

func (m model) memoryView() string {
	ents := LoadMemory(m.root)
	var sb strings.Builder
	sb.WriteString(stTitle.Render("MEMORY") + stDim.Render(fmt.Sprintf("  — %d entries · .salamey/memory.jsonl\n\n", len(ents))))
	if len(ents) == 0 {
		sb.WriteString(stDim.Render("  empty — store a memory with:  salamey memory add \"what matters\"\n"))
	} else {
		start := 0
		if len(ents) > 18 {
			start = len(ents) - 18
		}
		for _, e := range ents[start:] {
			text := strings.ReplaceAll(e.Text, "\n", " ")
			fmt.Fprintf(&sb, "  %s  %-6s  %s\n", stDim.Render(e.Time), e.Kind, truncate(text, 90))
		}
	}
	sb.WriteString("\n" + stDim.Render("recall: salamey memory recall \"your question\" · 64-dim hashed embeddings + lexical + recency"))
	return stPanel.Render(sb.String())
}
