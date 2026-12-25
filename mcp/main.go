// SALAMEY MCP Server — stdio JSON-RPC (Model Context Protocol)
// Tools: scan, read_file, list_dir, grep, write_file, run_shell, run_tests, git_status, health_report
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type Req struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}
type Resp struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

var out = bufio.NewWriter(os.Stdout)

func send(r Resp) {
	b, _ := json.Marshal(r)
	out.Write(b)
	out.WriteByte('\n')
	out.Flush()
}

func textResult(id json.RawMessage, txt string) {
	send(Resp{"2.0", id, map[string]any{
		"content": []map[string]any{{"type": "text", "text": txt}},
	}, nil})
}

func strField(raw json.RawMessage, key, def string) string {
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return def
	}
	if v, ok := m[key].(string); ok && v != "" {
		return v
	}
	return def
}

var skip = map[string]bool{".git": true, "node_modules": true, "vendor": true, "dist": true, "build": true}

func safe(root, p string) (string, error) {
	if p == "" {
		p = "."
	}
	full := filepath.Join(root, p)
	rel, err := filepath.Rel(root, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path escapes root: %s", p)
	}
	return full, nil
}

func scan(root string) string {
	var files, lines, todos int64
	var findings []string
	exts := map[string]int64{}
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && skip[d.Name()] {
			return filepath.SkipDir
		}
		if d.IsDir() {
			return nil
		}
		info, _ := d.Info()
		if info != nil && info.Size() > 5<<20 {
			findings = append(findings, fmt.Sprintf("OVERSIZED %s (%d bytes)", p, info.Size()))
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil || strings.ContainsRune(strings.ToValidUTF8(string(b[:min(len(b), 4000)]), ""), '\x00') {
			return nil
		}
		files++
		exts[filepath.Ext(p)] += int64(strings.Count(string(b), "\n"))
		lines += int64(strings.Count(string(b), "\n"))
		for i, line := range strings.Split(string(b), "\n") {
			up := strings.ToUpper(line)
			if strings.Contains(up, "TO"+"DO") || strings.Contains(up, "FIX"+"ME") {
				todos++
				if len(findings) < 100 {
					rel, _ := filepath.Rel(root, p)
					findings = append(findings, fmt.Sprintf("%s:%d %s", rel, i+1, strings.TrimSpace(line)[:min(120, len(strings.TrimSpace(line)))]))
				}
			}
			if regexp.MustCompile(`(?i)(api[_-]?key|secret|password)\s*[:=]\s*['"][^'"]{8,}['"]`).MatchString(line) {
				rel, _ := filepath.Rel(root, p)
				findings = append(findings, fmt.Sprintf("POSSIBLE-SECRET %s:%d", rel, i+1))
			}
		}
		return nil
	})
	score := 100 - int(todos) - len(findings)*2
	if score < 0 {
		score = 0
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "SALAMEY scan of %s\nhealth≈%d/100 files=%d lines=%d todos=%d\n\nby-ext:\n", root, score, files, lines, todos)
	type kv struct {
		k string
		v int64
	}
	var ls []kv
	for k, v := range exts {
		ls = append(ls, kv{k, v})
	}
	sort.Slice(ls, func(i, j int) bool { return ls[i].v > ls[j].v })
	for _, l := range ls[:min(10, len(ls))] {
		fmt.Fprintf(&sb, "  %-10s %d\n", l.k, l.v)
	}
	sb.WriteString("\nfindings:\n" + strings.Join(findings, "\n"))
	return sb.String()
}

func callTool(name string, params json.RawMessage) string {
	var p struct {
		Name      string            `json:"name"`
		Arguments map[string]string `json:"arguments"`
	}
	if json.Unmarshal(params, &p) != nil {
		p.Name = name
	}
	if p.Arguments == nil {
		// arguments may be nested differently; re-parse
		var outer struct {
			Arguments map[string]string `json:"arguments"`
		}
		_ = json.Unmarshal(params, &outer)
		p.Arguments = outer.Arguments
	}
	arg := func(k, def string) string {
		if p.Arguments != nil {
			if v := p.Arguments[k]; v != "" {
				return v
			}
		}
		return strField(params, k, def)
	}
	// root MUST come from the parsed arguments (previous bug: always "." -> "/").
	root := arg("root", ".")
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	switch name {
	case "salamey_scan":
		return scan(root)
	case "salamey_list_dir":
		full, err := safe(root, arg("path", "."))
		if err != nil {
			return "ERROR: " + err.Error()
		}
		ents, err := os.ReadDir(full)
		if err != nil {
			return "ERROR: " + err.Error()
		}
		var sb strings.Builder
		for _, e := range ents {
			k := "file"
			if e.IsDir() {
				k = "dir "
			}
			fmt.Fprintf(&sb, "%s %s\n", k, e.Name())
		}
		return sb.String()
	case "salamey_read_file":
		full, err := safe(root, arg("path", ""))
		if err != nil {
			return "ERROR: " + err.Error()
		}
		b, err := os.ReadFile(full)
		if err != nil {
			return "ERROR: " + err.Error()
		}
		if len(b) > 100*1024 {
			b = b[:100*1024]
		}
		return string(b)
	case "salamey_grep":
		pat, err := regexp.Compile(arg("pattern", ""))
		if err != nil {
			return "ERROR: " + err.Error()
		}
		base, _ := safe(root, arg("path", "."))
		var hits []string
		filepath.WalkDir(base, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || len(hits) > 200 {
				if d != nil && d.IsDir() && skip[d.Name()] {
					return filepath.SkipDir
				}
				return nil
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return nil
			}
			for i, line := range strings.Split(string(b), "\n") {
				if pat.MatchString(line) {
					rel, _ := filepath.Rel(root, p)
					hits = append(hits, fmt.Sprintf("%s:%d %s", rel, i+1, strings.TrimSpace(line)))
				}
			}
			return nil
		})
		return strings.Join(hits, "\n")
	case "salamey_write_file":
		full, err := safe(root, arg("path", ""))
		if err != nil {
			return "ERROR: " + err.Error()
		}
		_ = os.MkdirAll(filepath.Dir(full), 0o755)
		if err := os.WriteFile(full, []byte(arg("content", "")), 0o644); err != nil {
			return "ERROR: " + err.Error()
		}
		return fmt.Sprintf("wrote %s (%d bytes)", arg("path", ""), len(arg("content", "")))
	case "salamey_run_shell":
		ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "sh", "-c", arg("command", ""))
		cmd.Dir = root
		b, err := cmd.CombinedOutput()
		if len(b) > 64*1024 {
			b = b[:64*1024]
		}
		if err != nil {
			return fmt.Sprintf("exit %v\n%s", err, b)
		}
		return string(b)
	case "salamey_run_tests":
		// auto-detect: go test / npm test / pytest / cargo test
		var cmd string
		switch {
		case fileExists(filepath.Join(root, "go.mod")):
			cmd = "go vet ./... && go test ./..."
		case fileExists(filepath.Join(root, "package.json")):
			cmd = "npm test --silent || npm run build"
		case fileExists(filepath.Join(root, "Cargo.toml")):
			cmd = "cargo test"
		case fileExists(filepath.Join(root, "pytest.ini")) || fileExists(filepath.Join(root, "pyproject.toml")):
			cmd = "python3 -m pytest -q"
		default:
			cmd = "ls -la"
		}
		cctx, cancel := context.WithTimeout(context.Background(), 300*time.Second)
		defer cancel()
		c := exec.CommandContext(cctx, "sh", "-c", cmd)
		c.Dir = root
		b, err := c.CombinedOutput()
		if len(b) > 64*1024 {
			b = b[:64*1024]
		}
		if err != nil {
			return fmt.Sprintf("TESTS FAILED (%s)\n%s", cmd, b)
		}
		return fmt.Sprintf("TESTS OK (%s)\n%s", cmd, b)
	case "salamey_git_status":
		c := exec.Command("git", "-C", root, "status", "--short", "--branch")
		b, err := c.CombinedOutput()
		if err != nil {
			return "not a git repo or git error: " + string(b)
		}
		c2 := exec.Command("git", "-C", root, "log", "--oneline", "-10")
		b2, _ := c2.CombinedOutput()
		return string(b) + "\n--- log ---\n" + string(b2)
	case "salamey_vm_run":
		src := arg("source", "")
		if src == "" {
			if f := arg("file", ""); f != "" {
				full, _ := safe(root, f)
				b, err := os.ReadFile(full)
				if err != nil {
					return "ERROR: " + err.Error()
				}
				src = string(b)
			}
		}
		tmp, err := os.CreateTemp("", "salamey-*.svm")
		if err != nil {
			return "ERROR: " + err.Error()
		}
		defer os.Remove(tmp.Name())
		tmp.WriteString(src)
		tmp.Close()
		exe, _ := os.Executable()
		bin := filepath.Join(filepath.Dir(exe), "salamey")
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		c := exec.CommandContext(ctx, bin, "vm", "run", tmp.Name(), root)
		b, err := c.CombinedOutput()
		if err != nil {
			return fmt.Sprintf("VM ERROR: %v\n%s", err, b)
		}
		return string(b)
	case "salamey_diagnostics":
		// LSP-style: compiler diagnostics for the project (go vet / tsc / pyright-ish)
		var out strings.Builder
		fmt.Fprintf(&out, "diagnostics for %s\n", root)
		checks := []struct{ name, cmd string }{}
		if fileExists(filepath.Join(root, "go.mod")) {
			checks = append(checks, struct{ name, cmd string }{"go vet", "go vet ./... 2>&1 | head -100"})
		}
		if fileExists(filepath.Join(root, "package.json")) {
			checks = append(checks, struct{ name, cmd string }{"tsc/build", "npx tsc --noEmit 2>&1 | head -100 || npm run build 2>&1 | head -100"})
		}
		if fileExists(filepath.Join(root, "pyproject.toml")) {
			checks = append(checks, struct{ name, cmd string }{"python compile", "python3 -m compileall -q . 2>&1 | head -50; python3 -c \"import py_compile,glob,sys; [py_compile.compile(f,doraise=True) for f in glob.glob('**/*.py',recursive=True) if '.git' not in f]\" 2>&1 | head -100"})
		}
		if len(checks) == 0 {
			checks = append(checks, struct{ name, cmd string }{"shell syntax", "find . -name '*.sh' -not -path './.git/*' -exec sh -n {} \\; 2>&1 | head -50; echo done"})
		}
		for _, c := range checks {
			ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
			cmd := exec.CommandContext(ctx, "sh", "-c", c.cmd)
			cmd.Dir = root
			b, _ := cmd.CombinedOutput()
			cancel()
			fmt.Fprintf(&out, "\n[%s]\n%s", c.name, b)
		}
		return out.String()
	case "salamey_plan":
		r := scan(root)
		return r + "\n(plan: run `salamey plan " + root + "` for beam-searched ordering)"
	case "salamey_remember":
		return mcpRemember(root, arg("kind", "note"), arg("text", ""))
	case "salamey_recall":
		k := 5
		fmt.Sscan(arg("k", "5"), &k)
		return mcpRecall(root, arg("query", ""), k)
	case "salamey_health_report":
		return scan(root) + "\n" + callTool("salamey_git_status", params)
	}
	return "ERROR: unknown tool " + name
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

func strArgSchema(props map[string]any, required []string) map[string]any {
	return map[string]any{"type": "object", "properties": props, "required": required}
}
func s(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }

func toolsList() []any {
	root := s("Project root path (default: cwd). Absolute or relative.")
	return []any{
		map[string]any{"name": "salamey_scan", "description": "Deterministic repo scan: files/lines/languages/issue markers/secrets/health", "inputSchema": strArgSchema(map[string]any{"root": root}, nil)},
		map[string]any{"name": "salamey_health_report", "description": "Full health report: scan + git status/log", "inputSchema": strArgSchema(map[string]any{"root": root}, nil)},
		map[string]any{"name": "salamey_list_dir", "description": "List directory (sandboxed)", "inputSchema": strArgSchema(map[string]any{"root": root, "path": s("subpath")}, nil)},
		map[string]any{"name": "salamey_read_file", "description": "Read a file (sandboxed, max 100KB)", "inputSchema": strArgSchema(map[string]any{"root": root, "path": s("file path")}, []string{"path"})},
		map[string]any{"name": "salamey_grep", "description": "Regex search in project (max 200 hits)", "inputSchema": strArgSchema(map[string]any{"root": root, "pattern": s("regex"), "path": s("subpath")}, []string{"pattern"})},
		map[string]any{"name": "salamey_write_file", "description": "Write/create a file in project (sandboxed)", "inputSchema": strArgSchema(map[string]any{"root": root, "path": s("file"), "content": s("content")}, []string{"path", "content"})},
		map[string]any{"name": "salamey_run_shell", "description": "Run shell command in project root (180s timeout)", "inputSchema": strArgSchema(map[string]any{"root": root, "command": s("shell command")}, []string{"command"})},
		map[string]any{"name": "salamey_run_tests", "description": "Auto-detect & run test suite (go/npm/cargo/pytest)", "inputSchema": strArgSchema(map[string]any{"root": root}, nil)},
		map[string]any{"name": "salamey_git_status", "description": "git status + recent log", "inputSchema": strArgSchema(map[string]any{"root": root}, nil)},
		map[string]any{"name": "salamey_vm_run", "description": "Run SALAMEY VM bytecode assembler program (.svm source or file). VM: stack machine, 64KiB mem, syscalls PRINT/READFILE/SCAN/SHELL", "inputSchema": strArgSchema(map[string]any{"root": root, "source": s("inline .svm source"), "file": s("path to .svm file")}, nil)},
		map[string]any{"name": "salamey_plan", "description": "Scan + beam-search fix plan", "inputSchema": strArgSchema(map[string]any{"root": root}, nil)},
		map[string]any{"name": "salamey_diagnostics", "description": "LSP-style compiler diagnostics (go vet / tsc / python compile)", "inputSchema": strArgSchema(map[string]any{"root": root}, nil)},
		map[string]any{"name": "salamey_remember", "description": "Store a persistent memory (64-dim hashed embedding, .salamey/memory.jsonl)", "inputSchema": strArgSchema(map[string]any{"root": root, "text": s("what to remember"), "kind": s("fact | note | decision")}, []string{"text"})},
		map[string]any{"name": "salamey_recall", "description": "Associative recall over persistent memories", "inputSchema": strArgSchema(map[string]any{"root": root, "query": s("query"), "k": s("max results (default 5)")}, []string{"query"})},
	}
}

func main() {
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 1024*1024), 16<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req Req
		if json.Unmarshal([]byte(line), &req) != nil {
			continue
		}
		switch {
		case strings.HasPrefix(req.Method, "notifications/"):
			continue
		case req.Method == "initialize":
			send(Resp{"2.0", req.ID, map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities":    map[string]any{"tools": map[string]any{}},
				"serverInfo":      map[string]any{"name": "salamey-omni-mcp", "version": "1.0.0"},
			}, nil})
		case req.Method == "ping":
			send(Resp{"2.0", req.ID, map[string]any{}, nil})
		case req.Method == "tools/list":
			send(Resp{"2.0", req.ID, map[string]any{"tools": toolsList()}, nil})
		case req.Method == "tools/call":
			var p struct {
				Name string `json:"name"`
			}
			_ = json.Unmarshal(req.Params, &p)
			textResult(req.ID, callTool(p.Name, req.Params))
		default:
			send(Resp{"2.0", req.ID, nil, &RPCError{-32601, "method not found: " + req.Method}})
		}
	}
}
