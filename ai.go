package main

import (
	"bufio"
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

type Provider struct {
	Name    string `json:"name"`
	BaseURL string `json:"base_url"`
	APIKey  string `json:"api_key_env"`
	Model   string `json:"model"`
	Kind    string `json:"kind"` // openai | anthropic
}

var Presets = []Provider{
	{"OpenAI", "https://api.openai.com/v1", "OPENAI_API_KEY", "gpt-5", "openai"},
	{"Anthropic", "https://api.anthropic.com/v1", "ANTHROPIC_API_KEY", "claude-sonnet-4-5", "anthropic"},
	{"OpenRouter", "https://openrouter.ai/api/v1", "OPENROUTER_API_KEY", "openai/gpt-5", "openai"},
	{"Ollama (local)", "http://localhost:11434/v1", "OLLAMA_API_KEY", "llama3.1", "openai"},
	{"LM Studio (local)", "http://localhost:1234/v1", "LMSTUDIO_API_KEY", "local-model", "openai"},
	{"xAI", "https://api.x.ai/v1", "XAI_API_KEY", "grok-4", "openai"},
	{"DeepSeek", "https://api.deepseek.com/v1", "DEEPSEEK_API_KEY", "deepseek-chat", "openai"},
	{"Custom (SALAMEY_BASE_URL)", "", "SALAMEY_API_KEY", "custom-model", "openai"},
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func loadConfig() Provider {
	p := Presets[0]
	switch {
	case os.Getenv("ANTHROPIC_API_KEY") != "" && os.Getenv("SALAMEY_PROVIDER") == "":
		p = Presets[1]
	case os.Getenv("OPENROUTER_API_KEY") != "":
		p = Presets[2]
	case os.Getenv("SALAMEY_BASE_URL") != "":
		p = Provider{"Custom", os.Getenv("SALAMEY_BASE_URL"), "SALAMEY_API_KEY", envOr("SALAMEY_MODEL", "custom-model"), "openai"}
	}
	if os.Getenv("SALAMEY_PROVIDER") != "" {
		for _, pr := range Presets {
			if strings.EqualFold(pr.Name, os.Getenv("SALAMEY_PROVIDER")) {
				p = pr
			}
		}
	}
	if os.Getenv("SALAMEY_MODEL") != "" {
		p.Model = os.Getenv("SALAMEY_MODEL")
	}
	if os.Getenv("SALAMEY_BASE_URL") != "" && os.Getenv("SALAMEY_PROVIDER") == "" {
		p.BaseURL = os.Getenv("SALAMEY_BASE_URL")
	}
	return p
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func systemPrompt(root string) string {
	return "You are SALAMEY OMNI, an expert coding agent in the user's terminal. " +
		"Be precise, concise, and ship working code. You have tools: read_file, list_dir, grep, write_file, run_shell. " +
		"Use tools instead of guessing file contents. Current project: " + root + ". " +
		"Respond in the user's language."
}

type aiChunk struct {
	Text string
	Err  error
	Done bool
}

func streamChat(ctx context.Context, p Provider, root string, msgs []Message, out chan<- aiChunk) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				out <- aiChunk{Err: fmt.Errorf("%v", r)}
			}
			out <- aiChunk{Done: true}
		}()
		key := os.Getenv(p.APIKey)
		var url string
		var payload any
		hist := append([]Message{{"system", systemPrompt(root)}}, msgs...)
		if p.Kind == "anthropic" {
			url = strings.TrimRight(p.BaseURL, "/") + "/messages"
			payload = map[string]any{"model": p.Model, "max_tokens": 8192, "system": systemPrompt(root), "stream": true, "messages": msgsToAnthropic(msgs)}
		} else {
			url = strings.TrimRight(p.BaseURL, "/") + "/chat/completions"
			payload = map[string]any{"model": p.Model, "stream": true, "messages": hist, "tools": toolDefs()}
		}
		body, _ := json.Marshal(payload)
		req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
		if err != nil {
			out <- aiChunk{Err: err}
			return
		}
		req.Header.Set("Content-Type", "application/json")
		if p.Kind == "anthropic" {
			req.Header.Set("x-api-key", key)
			req.Header.Set("anthropic-version", "2023-06-01")
		} else if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		client := &http.Client{Timeout: 10 * time.Minute}
		resp, err := client.Do(req)
		if err != nil {
			out <- aiChunk{Err: fmt.Errorf("request failed (%s): %w — check provider/key (env %s)", p.Name, err, p.APIKey)}
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			out <- aiChunk{Err: fmt.Errorf("provider %s HTTP %d: %s", p.Name, resp.StatusCode, strings.TrimSpace(string(b)))}
			return
		}
		sc := bufio.NewScanner(resp.Body)
		sc.Buffer(make([]byte, 0, 64*1024), 4<<20)
		for sc.Scan() {
			line := sc.Text()
			if !strings.HasPrefix(line, "data:") {
				continue
			}
			data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if data == "[DONE]" {
				break
			}
			var ev map[string]any
			if json.Unmarshal([]byte(data), &ev) != nil {
				continue
			}
			if txt := extractDelta(ev, p.Kind); txt != "" {
				out <- aiChunk{Text: txt}
			}
		}
		if err := sc.Err(); err != nil {
			out <- aiChunk{Err: err}
		}
	}()
}

func msgsToAnthropic(msgs []Message) []Message {
	var out []Message
	for _, m := range msgs {
		if m.Role == "system" {
			continue
		}
		out = append(out, m)
	}
	return out
}

func extractDelta(ev map[string]any, kind string) string {
	if kind == "anthropic" {
		if ev["type"] == "content_block_delta" {
			if d, ok := ev["delta"].(map[string]any); ok {
				if t, ok := d["text"].(string); ok {
					return t
				}
			}
		}
		return ""
	}
	choices, _ := ev["choices"].([]any)
	if len(choices) == 0 {
		return ""
	}
	c0, _ := choices[0].(map[string]any)
	delta, _ := c0["delta"].(map[string]any)
	if c, ok := delta["content"].(string); ok {
		return c
	}
	return ""
}

func toolDefs() []any {
	str := map[string]any{"type": "string"}
	return []any{
		map[string]any{"type": "function", "function": map[string]any{"name": "read_file", "description": "Read a file in the project", "parameters": map[string]any{"type": "object", "properties": map[string]any{"path": str}, "required": []string{"path"}}}},
		map[string]any{"type": "function", "function": map[string]any{"name": "list_dir", "description": "List directory entries", "parameters": map[string]any{"type": "object", "properties": map[string]any{"path": str}, "required": []string{"path"}}}},
		map[string]any{"type": "function", "function": map[string]any{"name": "grep", "description": "Search text in project files", "parameters": map[string]any{"type": "object", "properties": map[string]any{"pattern": str, "path": str}, "required": []string{"pattern"}}}},
		map[string]any{"type": "function", "function": map[string]any{"name": "write_file", "description": "Write a file (requires user approval in TUI)", "parameters": map[string]any{"type": "object", "properties": map[string]any{"path": str, "content": str}, "required": []string{"path", "content"}}}},
		map[string]any{"type": "function", "function": map[string]any{"name": "run_shell", "description": "Run a shell command (requires user approval in TUI)", "parameters": map[string]any{"type": "object", "properties": map[string]any{"command": str}, "required": []string{"command"}}}},
	}
}
