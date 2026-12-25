package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

func readyModel(t *testing.T) model {
	t.Helper()
	m := newModel(".", loadConfig())
	m.w, m.h = 150, 44
	r, err := scanRepo(".")
	if err != nil {
		t.Fatal(err)
	}
	m.rep = r
	m.mode = vDash
	return m
}

func TestCardBoxDimensions(t *testing.T) {
	c := cardBox(40, "TITLE", "right", "line one\nline two\nline three", false)
	if w := lipgloss.Width(c); w != 40 {
		t.Fatalf("card width = %d, want 40\n%s", w, c)
	}
	if h := lipgloss.Height(c); h != 6 {
		t.Fatalf("card height = %d, want 6 (2 border + title + 3 lines)\n%s", h, stripANSI(c))
	}
}

func TestFaceFramesRectangular(t *testing.T) {
	for _, st := range []string{"idle", "scan", "think", "talk", "agent", "alert", "happy"} {
		for tick := 0; tick < 24; tick++ {
			raw := faceFrame(st, tick)
			rows := strings.Split(raw, "\n")
			if len(rows) != faceH {
				t.Fatalf("%s/%d rows=%d", st, tick, len(rows))
			}
			for i, r := range rows {
				if w := lipgloss.Width(r); w > faceW {
					t.Fatalf("%s/%d row %d width %d > %d: %q", st, tick, i, w, faceW, r)
				}
			}
		}
	}
}

func TestViewAllModesFitTerminal(t *testing.T) {
	m := readyModel(t)
	modes := []viewMode{vDash, vChat, vAgent, vPlan, vVM, vMemory, vModels, vHelp}
	for _, md := range modes {
		m.mode = md
		m.tick = 3
		if md == vAgent {
			m.agentLog = []AgentEvent{{1, "THINK", "offline mode"}, {2, "TOOL", "grep {\"pattern\":\"x\"}"}, {2, "RESULT", "ok"}, {3, "ANSWER", "done"}}
		}
		out := m.View().Content
		plain := stripANSI(out)
		lines := strings.Split(plain, "\n")
		if len(lines) > 44 {
			t.Fatalf("mode %d: %d lines > 44", md, len(lines))
		}
		for i, ln := range lines {
			if w := lipgloss.Width(ln); w > 151 {
				t.Fatalf("mode %d line %d too wide: %d", md, i, w)
			}
		}
		if !strings.Contains(plain, "SALAMEY OMNI") {
			t.Fatalf("mode %d missing header brand", md)
		}
		if !strings.Contains(plain, "Dashboard") {
			t.Fatalf("mode %d missing sidebar", md)
		}
	}
}

func TestGradientTextPreservesPlain(t *testing.T) {
	if got := stripANSI(gradText("SALAMEY OMNI")); got != "SALAMEY OMNI" {
		t.Fatalf("gradient plain=%q", got)
	}
	if got := stripANSI(pill("x", hexPink, hexInk, true)); !strings.Contains(got, "x") {
		t.Fatalf("pill=%q", got)
	}
}

func TestChatInputTyping(t *testing.T) {
	m := readyModel(t)
	m.mode = vChat
	for _, r := range "hi omni" {
		var msg tea.KeyPressMsg
		msg.Text = string(r)
		msg.Code = r
		nm, _ := m.updateChat(msg)
		m = nm.(model)
	}
	if m.input != "hi omni" {
		t.Fatalf("input=%q", m.input)
	}
}

// TestPreview is a manual helper: go test -run TestPreview -v prints the
// stripped dashboard so layout can be inspected without a terminal.
func TestPreview(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	m := readyModel(t)
	m.tick = 4
	m.addLog("TOOL", `read_file {"path":"go.mod"}`)
	m.addLog("ANSWER", "health is clean — ready to ship")
	switch os.Getenv("PREVIEW_MODE") {
	case "chat":
		m.mode = vChat
		m.msgs = []Message{{"user", "Explain the planner in this repo"}, {"assistant", "The planner ranks fix actions with a beam search and then verifies the ordering with 1500 deterministic Monte-Carlo rollouts. Each action has a value, cost and risk; the score is value×count − 3·cost − 5·risk."}}
		m.input = "how does the VM work?"
	case "agent":
		m.mode = vAgent
		m.agentRunning = false
		_, _ = RunAgentOffline(context.Background(), m.root, "audit", func(e AgentEvent) { m.agentLog = append(m.agentLog, e) })
	case "plan":
		m.mode = vPlan
	case "vm":
		m.mode = vVM
	case "memory":
		m.mode = vMemory
	case "models":
		m.mode = vModels
	case "help":
		m.mode = vHelp
	}
	out := m.View().Content
	lines := strings.Split(out, "\n")
	fmt.Printf("lines=%d widths:", len(lines))
	for i := 0; i < len(lines); i += max(1, len(lines)/8) {
		fmt.Printf(" %d", lipgloss.Width(lines[i]))
	}
	fmt.Println()
	fmt.Println(stripANSI(out))
}
