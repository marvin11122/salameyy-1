package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestToolsSandbox(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "x.txt"), []byte("hello forge"), 0o644)
	if got := RunTool(context.Background(), root, "read_file", map[string]string{"path": "x.txt"}); got != "hello forge" {
		t.Fatalf("read=%q", got)
	}
	if got := RunTool(context.Background(), root, "read_file", map[string]string{"path": "../escape"}); !strings.HasPrefix(got, "ERROR") {
		t.Fatalf("escape not blocked: %q", got)
	}
	if got := RunTool(context.Background(), root, "grep", map[string]string{"pattern": "forge"}); !strings.Contains(got, "x.txt:1") {
		t.Fatalf("grep=%q", got)
	}
}

func TestScanRepo(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "a.go"), []byte("package a\n// "+kindTodo+": thing\n"), 0o644)
	r, err := scanRepo(root)
	if err != nil || r.Files != 1 || len(r.Findings) != 1 {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestPresetsHaveKeys(t *testing.T) {
	for _, p := range Presets {
		if p.BaseURL == "" && !strings.Contains(p.Name, "Custom") {
			t.Fatalf("preset %s missing url", p.Name)
		}
	}
}
