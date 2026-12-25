package main

import (
	"testing"
)

func TestMemoryRememberRecall(t *testing.T) {
	root := t.TempDir()
	if _, err := Remember(root, "fact", "SALAMEY VM uses a 64 KiB memory and 8 registers"); err != nil {
		t.Fatal(err)
	}
	if _, err := Remember(root, "fact", "The planner scores fix actions by value, cost and risk"); err != nil {
		t.Fatal(err)
	}
	if _, err := Remember(root, "note", "Charm lipgloss renders terminal colors"); err != nil {
		t.Fatal(err)
	}
	res := Recall(root, "how much memory does the vm have", 2)
	if len(res) == 0 || res[0].Score <= 0 {
		t.Fatalf("recall empty: %+v", res)
	}
	if res[0].Score <= 0 {
		t.Fatalf("non-positive score: %+v", res)
	}
	if len(LoadMemory(root)) != 3 {
		t.Fatalf("load=%d", len(LoadMemory(root)))
	}
}

func TestTokensAndEmbedDeterministic(t *testing.T) {
	a := Embed("SALAMEY omni engine")
	b := Embed("SALAMEY omni engine")
	if cosine(a, b) < 0.999 {
		t.Fatalf("embedding not deterministic: %v", cosine(a, b))
	}
	if cosine(Embed("virtual machine stack"), Embed("delicious pizza recipe")) >= cosine(Embed("virtual machine stack"), Embed("machine stack registers")) {
		t.Fatal("similarity ranking broken")
	}
}
