package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
)

func getenv(k string) string { return os.Getenv(k) }

func writeReportFiles(root string, r *Report) {
	var md strings.Builder
	r.markdown(&md)
	_ = os.WriteFile(filepath.Join(root, "REPORT.md"), []byte(md.String()), 0o644)
	b, _ := json.MarshalIndent(r, "", "  ")
	_ = os.WriteFile(filepath.Join(root, "report.json"), b, 0o644)
	var h strings.Builder
	r.html(&h)
	_ = os.WriteFile(filepath.Join(root, "report.html"), []byte(h.String()), 0o644)
}

func (r *Report) markdown(w interface{ Write([]byte) (int, error) }) {
	fmt.Fprintf(w, "# SALAMEY OMNI Audit\n\n- Root: `%s`\n- **Health: %d/100 (%s)**\n- Files: %d · Lines: %d\n\n", r.Root, r.Health, r.Grade, r.Files, r.TotalLines)
	fmt.Fprintln(w, "## Findings")
	for _, f := range r.Findings {
		fmt.Fprintf(w, "- **%s** `%s:%d` — %s\n", f.Kind, f.Path, f.Line, f.Text)
	}
}
func (r *Report) html(w interface{ Write([]byte) (int, error) }) {
	fmt.Fprintf(w, "<!doctype html><meta charset=utf-8><title>SALAMEY OMNI</title><body style='font-family:monospace;background:#0b0b10;color:#eee;padding:2rem'><h1>✦ SALAMEY OMNI</h1><p>Health <b>%d/100 (%s)</b> · %d files · %d lines</p><pre>%s</pre></body>", r.Health, r.Grade, r.Files, r.TotalLines, htmlEscape(fmt.Sprintf("%+v", r.Findings)))
}
func htmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	return r.Replace(s)
}

func usage() {
	fmt.Println(asciiLogo)
	fmt.Println()
	fmt.Println(productName + " v" + version + " — " + tagline)
	fmt.Println("Usage:")
	fmt.Println("  salamey [path]                       open OMNI TUI cockpit")
	fmt.Println("  salamey scan [path] [--json]         deterministic repo audit")
	fmt.Println("  salamey plan [path]                  beam + Monte-Carlo fix plan")
	fmt.Println("  salamey ask \"prompt\" [path]          one-shot streaming AI answer")
	fmt.Println("  salamey agent [--offline] [--allow-write] \"goal\" [path]")
	fmt.Println("                                       tool-calling agent with live log")
	fmt.Println("  salamey memory add \"text\" [--kind k] persistent memory")
	fmt.Println("  salamey memory list                  list memories")
	fmt.Println("  salamey memory recall \"query\" [k]    associative recall (64-dim hashed embeddings)")
	fmt.Println("  salamey vm run FILE.svm [root]       run SALAMEY VM program")
	fmt.Println("  salamey vm compile FILE.svm [out.bc] assemble to bytecode")
	fmt.Println("  salamey vm runbc FILE.bc [root]      run bytecode")
	fmt.Println("  salamey vm dis FILE.svm|FILE.bc      disassemble")
	fmt.Println("  salamey models                       providers + key status")
	fmt.Println("  salamey about | version | help")
	fmt.Println("\nEnv: OPENAI_API_KEY, ANTHROPIC_API_KEY, OPENROUTER_API_KEY, XAI_API_KEY, DEEPSEEK_API_KEY")
	fmt.Println("     SALAMEY_PROVIDER, SALAMEY_MODEL, SALAMEY_BASE_URL, SALAMEY_API_KEY")
}

func runMemoryCLI(root string, args []string) {
	if len(args) == 0 || args[0] == "list" {
		ents := LoadMemory(root)
		fmt.Printf("MEMORY %s — %d entries\n", memoryFile(root), len(ents))
		for i, e := range ents {
			fmt.Printf("  %3d  %s  %-6s  %s\n", i+1, e.Time, e.Kind, truncate(strings.ReplaceAll(e.Text, "\n", " "), 100))
		}
		return
	}
	switch args[0] {
	case "add", "remember":
		text := strings.Join(args[1:], " ")
		kind := "note"
		if i := strings.Index(text, "--kind "); i >= 0 {
			kind = strings.Fields(text[i+len("--kind "):])[0]
			text = strings.TrimSpace(text[:i])
		}
		if text == "" {
			fmt.Fprintln(os.Stderr, "usage: salamey memory add \"text\" [--kind fact|note|decision]")
			os.Exit(1)
		}
		e, err := Remember(root, kind, text)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		fmt.Printf("remembered [%s] %s\n", e.Kind, truncate(e.Text, 100))
	case "recall", "search":
		q := strings.Join(args[1:], " ")
		k := 5
		if i := strings.LastIndex(q, " --k "); i >= 0 {
			fmt.Sscan(q[i+5:], &k)
			q = q[:i]
		}
		res := Recall(root, q, k)
		if len(res) == 0 {
			fmt.Println("no memories yet — add one with: salamey memory add \"...\"")
			return
		}
		for _, e := range res {
			fmt.Printf("  %.3f  %-6s  %s\n         %s\n", e.Score, e.Kind, e.Time, e.Text)
		}
	default:
		fmt.Fprintln(os.Stderr, "usage: salamey memory [list|add|recall]")
		os.Exit(1)
	}
}

func runAskCLI(root, prompt string) {
	p := loadConfig()
	if prompt == "" {
		fmt.Fprintln(os.Stderr, "usage: salamey ask \"prompt\" [path]")
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "[%s · %s]\n", p.Name, p.Model)
	ch := make(chan aiChunk, 64)
	streamChat(context.Background(), p, root, []Message{{"user", prompt}}, ch)
	for c := range ch {
		if c.Err != nil {
			fmt.Fprintln(os.Stderr, "\nerror:", c.Err)
			os.Exit(1)
		}
		if c.Done {
			break
		}
		fmt.Print(c.Text)
	}
	fmt.Println()
}

func main() {
	args := os.Args[1:]
	if len(args) > 0 {
		switch args[0] {
		case "vm":
			runVMCLI(args[1:])
			return
		case "agent":
			runAgentCLI(args[1:])
			return
		case "about":
			printAbout()
			return
		case "memory", "mem":
			runMemoryCLI(".", args[1:])
			return
		case "ask":
			root := "."
			if len(args) > 2 {
				root = args[len(args)-1]
			}
			runAskCLI(root, strings.Join(args[1:min(len(args), 2)], " "))
			return
		}
	}
	cmd := "tui"
	root := "."
	format := ""
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "scan", "models", "plan", "version", "--version", "-v", "help", "--help", "-h":
			cmd = args[i]
		case "--json":
			format = "json"
		default:
			if !strings.HasPrefix(args[i], "-") {
				root = args[i]
			}
		}
	}
	switch cmd {
	case "version", "--version", "-v":
		fmt.Println("salamey " + version + " (OMNI)")
		return
	case "help", "--help", "-h":
		usage()
		return
	case "models":
		p := loadConfig()
		fmt.Printf("%-22s %-42s %-28s %s\n", "PROVIDER", "BASE URL", "KEY ENV", "STATUS")
		for _, pr := range Presets {
			st := "✖ missing"
			if os.Getenv(pr.APIKey) != "" || pr.Name == "Ollama (local)" || pr.Name == "LM Studio (local)" {
				st = "✔ ready"
			}
			if pr.Name == p.Name {
				st += " ● active"
			}
			fmt.Printf("%-22s %-42s %-28s %s\n", pr.Name, pr.BaseURL, pr.APIKey, st)
		}
		return
	case "plan":
		r, err := scanRepo(root)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		PrintPlan(r)
		return
	case "scan":
		r, err := scanRepo(root)
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		if format == "json" {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(r)
			return
		}
		fmt.Printf("✦ SALAMEY OMNI scan  health=%d/100 (%s) files=%d lines=%d findings=%d dup=%d\n", r.Health, r.Grade, r.Files, r.TotalLines, len(r.Findings), len(r.Duplicates))
		for _, f := range r.Findings[:min(30, len(r.Findings))] {
			fmt.Printf("  %-16s %s:%d %s\n", f.Kind, f.Path, f.Line, truncate(f.Text, 100))
		}
		if r.Health < 60 {
			os.Exit(2)
		}
		return
	default: // TUI
		p := loadConfig()
		prog := tea.NewProgram(newModel(root, p))
		if _, err := prog.Run(); err != nil {
			fmt.Fprintln(os.Stderr, "tui error:", err)
			os.Exit(1)
		}
	}
}
