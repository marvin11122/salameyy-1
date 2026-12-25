package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"
)

func ansi(code, s string) string {
	if fi, err := os.Stdout.Stat(); err == nil && fi.Mode()&os.ModeCharDevice != 0 {
		return "\x1b[" + code + "m" + s + "\x1b[0m"
	}
	return s
}

func agentEventLine(e AgentEvent) string {
	var tag string
	switch e.Kind {
	case "THINK":
		tag = ansi("36;1", fmt.Sprintf("[%d] THINK ", e.Step))
	case "TOOL":
		tag = ansi("35;1", fmt.Sprintf("[%d] TOOL  ", e.Step))
	case "RESULT":
		tag = ansi("32", fmt.Sprintf("[%d] RESULT", e.Step))
	case "ANSWER":
		tag = ansi("33;1", fmt.Sprintf("[%d] ANSWER", e.Step))
	case "ERROR":
		tag = ansi("31;1", fmt.Sprintf("[%d] ERROR ", e.Step))
	default:
		return ""
	}
	text := strings.ReplaceAll(e.Text, "\n", "\n              ")
	return tag + " " + text
}

func runAgentCLI(args []string) {
	offline := false
	allowWrite := false
	maxSteps := 6
	var pos []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--offline":
			offline = true
		case "--allow-write":
			allowWrite = true
		case "--max":
			if i+1 < len(args) {
				i++
				fmt.Sscan(args[i], &maxSteps)
			}
		default:
			pos = append(pos, args[i])
		}
	}
	goal, root := "Analyze this repository and report what to fix.", "."
	if len(pos) > 0 {
		goal = pos[0]
	}
	if len(pos) > 1 {
		root = pos[1]
	}
	p := loadConfig()
	mode := "LLM " + p.Name + "/" + p.Model
	if offline {
		mode = "offline deterministic (no LLM)"
	}
	fmt.Println(ansi("35;1", "✦ SALAMEY OMNI AGENT") + "  ·  " + mode + "  ·  root=" + root)
	fmt.Println(ansi("2", strings.Repeat("─", 78)))
	start := time.Now()
	emit := func(e AgentEvent) {
		if e.Kind == "DONE" {
			return
		}
		fmt.Println(agentEventLine(e))
	}
	var err error
	if offline {
		_, err = RunAgentOffline(context.Background(), root, goal, emit)
	} else {
		_, err = RunAgent(context.Background(), p, root, goal, maxSteps, allowWrite, emit)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, ansi("31;1", "agent error: ")+err.Error())
		os.Exit(1)
	}
	fmt.Println(ansi("2", strings.Repeat("─", 78)) + fmt.Sprintf("  done in %s", time.Since(start).Round(time.Millisecond)))
}
