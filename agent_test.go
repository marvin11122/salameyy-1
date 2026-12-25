package main

import (
	"context"
	"strings"
	"testing"
)

func TestRunAgentOfflineEvents(t *testing.T) {
	root := t.TempDir()
	var kinds []string
	var answer string
	_, err := RunAgentOffline(context.Background(), root, "audit", func(e AgentEvent) {
		kinds = append(kinds, e.Kind)
		if e.Kind == "ANSWER" {
			answer = e.Text
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(kinds, ",")
	for _, want := range []string{"THINK", "TOOL", "RESULT", "ANSWER", "DONE"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing event %s in %s", want, joined)
		}
	}
	if !strings.Contains(answer, "health") || !strings.Contains(answer, "fib(10)=89") {
		t.Fatalf("answer=%q", answer)
	}
}

func TestCompactArgs(t *testing.T) {
	s := compactArgs(map[string]string{"path": "main.go"})
	if !strings.Contains(s, "main.go") {
		t.Fatalf("args=%q", s)
	}
}
