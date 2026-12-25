package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

func safePath(root, p string) (string, error) {
	if p == "" {
		p = "."
	}
	full := filepath.Join(root, p)
	rel, err := filepath.Rel(root, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("path escapes project: %s", p)
	}
	return full, nil
}

// RunTool executes a tool. Dangerous tools (write/shell) must be approved by caller in TUI.
func RunTool(ctx context.Context, root, name string, args map[string]string) string {
	switch name {
	case "read_file":
		full, err := safePath(root, args["path"])
		if err != nil {
			return "ERROR: " + err.Error()
		}
		b, err := os.ReadFile(full)
		if err != nil {
			return "ERROR: " + err.Error()
		}
		if len(b) > 64*1024 {
			b = b[:64*1024]
		}
		return string(b)
	case "list_dir":
		full, err := safePath(root, args["path"])
		if err != nil {
			return "ERROR: " + err.Error()
		}
		ents, err := os.ReadDir(full)
		if err != nil {
			return "ERROR: " + err.Error()
		}
		var sb strings.Builder
		for _, e := range ents {
			kind := "file"
			if e.IsDir() {
				kind = "dir "
			}
			fmt.Fprintf(&sb, "%s %s\n", kind, e.Name())
		}
		return sb.String()
	case "grep":
		pat, err := regexp.Compile(args["pattern"])
		if err != nil {
			return "ERROR: " + err.Error()
		}
		scanRoot, _ := safePath(root, args["path"])
		var hits []string
		filepath.WalkDir(scanRoot, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if skipDirs[d.Name()] {
					return filepath.SkipDir
				}
				return nil
			}
			if len(hits) > 200 {
				return nil
			}
			info, serr := os.Stat(p)
			if serr != nil || info.Size() > 2<<20 {
				return nil // skip huge files (usually binaries) in grep
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return nil
			}
			probe := b
			if len(probe) > 4096 {
				probe = probe[:4096]
			}
			if bytes.IndexByte(probe, 0) >= 0 {
				return nil // binary file
			}
			for i, line := range strings.Split(string(b), "\n") {
				if pat.MatchString(line) {
					rel, _ := filepath.Rel(root, p)
					hits = append(hits, fmt.Sprintf("%s:%d: %s", rel, i+1, strings.TrimSpace(line)))
				}
			}
			return nil
		})
		return strings.Join(hits, "\n")
	case "write_file":
		full, err := safePath(root, args["path"])
		if err != nil {
			return "ERROR: " + err.Error()
		}
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return "ERROR: " + err.Error()
		}
		if err := os.WriteFile(full, []byte(args["content"]), 0o644); err != nil {
			return "ERROR: " + err.Error()
		}
		return fmt.Sprintf("wrote %s (%d bytes)", args["path"], len(args["content"]))
	case "run_shell":
		cctx, cancel := context.WithTimeout(ctx, 120*time.Second)
		defer cancel()
		cmd := exec.CommandContext(cctx, "sh", "-c", args["command"])
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		if len(out) > 32*1024 {
			out = out[:32*1024]
		}
		if err != nil {
			return fmt.Sprintf("exit %v\n%s", err, out)
		}
		return string(out)
	default:
		return "ERROR: unknown tool " + name
	}
}

func NeedsApproval(tool string) bool {
	return tool == "write_file" || tool == "run_shell"
}

// Persist session as JSONL-ish file in project .salamey/sessions.jsonl
func saveSession(root string, msgs []Message) error {
	dir := filepath.Join(root, ".salamey")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var sb strings.Builder
	for _, m := range msgs {
		sb.WriteString(fmt.Sprintf("[%s] %s\n\n", m.Role, m.Content))
	}
	return os.WriteFile(filepath.Join(dir, "last-session.md"), []byte(sb.String()), 0o644)
}
