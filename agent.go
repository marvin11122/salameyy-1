package main

// AGENT — tool-calling loop for OpenAI-compatible providers + a deterministic
// offline agent that runs the same tool pipeline without any LLM.
//
// Events are emitted live so the CLI and TUI can show the agent working:
//   THINK · TOOL · RESULT · ANSWER · ERROR · DONE

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

type AgentEvent struct {
	Step int
	Kind string // THINK | TOOL | RESULT | ANSWER | ERROR | DONE
	Text string
}

type oaToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type oaMessage struct {
	Role       string       `json:"role"`
	Content    any          `json:"content,omitempty"`
	ToolCalls  []oaToolCall `json:"tool_calls,omitempty"`
	ToolCallID string       `json:"tool_call_id,omitempty"`
}

const agentSystem = `You are SALAMEY OMNI, an autonomous coding agent in a terminal.
You have tools: read_file, list_dir, grep, write_file, run_shell.
Work like a senior engineer: inspect before concluding, use tools instead of guessing,
keep answers short and concrete. Finish with a short summary of what you found.`

// RunAgent executes an LLM tool-calling loop (OpenAI-compatible chat completions).
// Dangerous tools (write_file, run_shell) are only executed when allowWrite is true.
func RunAgent(ctx context.Context, p Provider, root, goal string, maxSteps int, allowWrite bool, emit func(AgentEvent)) (string, error) {
	if maxSteps <= 0 {
		maxSteps = 6
	}
	if p.Kind == "anthropic" {
		// Anthropic uses a different tool schema; fall back to streaming text.
		emit(AgentEvent{0, "THINK", "provider " + p.Name + " — using streaming text mode (no tool calls)"})
		ch := make(chan aiChunk, 64)
		streamChat(ctx, p, root, []Message{{"user", goal}}, ch)
		var sb strings.Builder
		for c := range ch {
			if c.Err != nil {
				emit(AgentEvent{0, "ERROR", c.Err.Error()})
				return "", c.Err
			}
			if c.Done {
				break
			}
			sb.WriteString(c.Text)
			emit(AgentEvent{0, "THINK", c.Text})
		}
		out := sb.String()
		emit(AgentEvent{1, "ANSWER", out})
		return out, nil
	}
	msgs := []oaMessage{
		{Role: "system", Content: agentSystem},
		{Role: "user", Content: goal},
	}
	var final string
	for step := 1; step <= maxSteps; step++ {
		emit(AgentEvent{step, "THINK", fmt.Sprintf("calling %s/%s (%d messages)", p.Name, p.Model, len(msgs))})
		resp, err := oaChat(ctx, p, msgs)
		if err != nil {
			emit(AgentEvent{step, "ERROR", err.Error()})
			return "", err
		}
		msg := resp.Choices[0].Message
		content, _ := msg.Content.(string)
		if len(msg.ToolCalls) == 0 {
			final = content
			emit(AgentEvent{step, "ANSWER", final})
			break
		}
		if strings.TrimSpace(content) != "" {
			emit(AgentEvent{step, "THINK", content})
		}
		msgs = append(msgs, oaMessage{Role: "assistant", Content: msg.Content, ToolCalls: msg.ToolCalls})
		for _, tc := range msg.ToolCalls {
			args := map[string]string{}
			_ = json.Unmarshal([]byte(tc.Function.Arguments), &args)
			emit(AgentEvent{step, "TOOL", fmt.Sprintf("%s %s", tc.Function.Name, compactArgs(args))})
			var result string
			if NeedsApproval(tc.Function.Name) && !allowWrite {
				result = "DENIED: destructive tool requires --allow-write in CLI or approval in TUI"
			} else {
				result = RunTool(ctx, root, tc.Function.Name, args)
			}
			emit(AgentEvent{step, "RESULT", truncate(strings.TrimSpace(result), 600)})
			msgs = append(msgs, oaMessage{Role: "tool", ToolCallID: tc.ID, Content: result})
		}
	}
	if final == "" {
		final = "(agent reached max steps without a final answer)"
	}
	emit(AgentEvent{maxSteps, "DONE", ""})
	return final, nil
}

func compactArgs(args map[string]string) string {
	b, _ := json.Marshal(args)
	s := string(b)
	if len(s) > 180 {
		s = s[:180] + "…"
	}
	return s
}

type oaChatResponse struct {
	Choices []struct {
		Message oaMessage `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func oaChat(ctx context.Context, p Provider, msgs []oaMessage) (*oaChatResponse, error) {
	key := os.Getenv(p.APIKey)
	payload := map[string]any{
		"model":    p.Model,
		"messages": msgs,
		"tools":    toolDefs(),
		// streaming disabled for the tool loop: we need structured tool_calls
		"stream": false,
	}
	body, _ := json.Marshal(payload)
	url := strings.TrimRight(p.BaseURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	// OpenRouter attribution headers (optional, harmless elsewhere)
	req.Header.Set("HTTP-Referer", "https://github.com/marvin11122/salameyy-1")
	req.Header.Set("X-Title", "SALAMEY OMNI")
	client := &http.Client{Timeout: 5 * time.Minute}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed (%s): %w", p.Name, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("provider %s HTTP %d: %s", p.Name, resp.StatusCode, truncate(strings.TrimSpace(string(b)), 400))
	}
	var out oaChatResponse
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("bad provider response: %w — %s", err, truncate(string(b), 200))
	}
	if out.Error != nil {
		return nil, fmt.Errorf("provider error: %s", out.Error.Message)
	}
	if len(out.Choices) == 0 {
		return nil, fmt.Errorf("provider returned no choices")
	}
	return &out, nil
}

// RunAgentOffline is the deterministic, LLM-free agent: it really executes the
// scanner, the planner, the VM and the grep tool, emitting live events.
func RunAgentOffline(ctx context.Context, root, goal string, emit func(AgentEvent)) (string, error) {
	step := 1
	emit(AgentEvent{step, "THINK", "offline deterministic mode — no LLM, real tools"})
	emit(AgentEvent{step, "TOOL", fmt.Sprintf("salamey_scan {\"root\":%q}", root)})
	rep, err := scanRepo(root)
	if err != nil {
		emit(AgentEvent{step, "ERROR", err.Error()})
		return "", err
	}
	emit(AgentEvent{step, "RESULT", fmt.Sprintf("health=%d/100 (%s) files=%d lines=%d findings=%d duplicates=%d", rep.Health, rep.Grade, rep.Files, rep.TotalLines, len(rep.Findings), len(rep.Duplicates))})

	step++
	emit(AgentEvent{step, "THINK", "scoring fix actions with beam search + Monte-Carlo rollouts"})
	plan := Plan(rep)
	mc, sc := PlanMC(rep, 1500)
	var ps []string
	for i, a := range plan {
		ps = append(ps, fmt.Sprintf("%d.%s x%d", i+1, a.Kind, a.Count))
	}
	emit(AgentEvent{step, "TOOL", "salamey_plan {beam:8, mc_samples:1500}"})
	emit(AgentEvent{step, "RESULT", "plan: " + strings.Join(ps, " → ") + fmt.Sprintf(" | MC rollout=%.1f", sc)})
	if len(mc) > 0 {
		var names []string
		for _, a := range mc {
			names = append(names, a.Kind)
		}
		emit(AgentEvent{step, "RESULT", "MC order: " + strings.Join(names, " → ")})
	}

	step++
	markers := kindTodo + "|" + kindFixme
	emit(AgentEvent{step, "THINK", "inspecting the codebase with grep (issue markers)"})
	emit(AgentEvent{step, "TOOL", "grep {\"pattern\":\"" + markers + "\"}"})
	hits := RunTool(ctx, root, "grep", map[string]string{"pattern": markers})
	emit(AgentEvent{step, "RESULT", truncate(firstLines(hits, 4), 400)})

	step++
	emit(AgentEvent{step, "THINK", "running the embedded SALAMEY VM (fib(10)) as a self-test"})
	emit(AgentEvent{step, "TOOL", "salamey_vm_run {file:\"examples/fib.svm\"}"})
	code, out, steps, verr := RunSource(root, fibDemoSource)
	if verr != nil {
		emit(AgentEvent{step, "ERROR", verr.Error()})
	} else {
		emit(AgentEvent{step, "RESULT", fmt.Sprintf("output=%s steps=%d exit=%d", strings.TrimSpace(out), steps, code)})
	}

	step++
	summary := fmt.Sprintf("Analyzed %s: health %d/100 (%s), %d findings. Next fix order: %s. VM self-test: fib(10)=%s in %d steps.",
		root, rep.Health, rep.Grade, len(rep.Findings), strings.Join(ps, " → "), strings.TrimSpace(out), steps)
	emit(AgentEvent{step, "ANSWER", summary})
	emit(AgentEvent{step, "DONE", ""})
	return summary, nil
}

func firstLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[:n]
	}
	return strings.Join(lines, "\n")
}

const fibDemoSource = `PUSH 0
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
