package main

import (
	"strings"
	"testing"
)

func TestBytecodeRoundtrip(t *testing.T) {
	src := "start:\nPUSH 40\nPUSH 2\nADD\nPRINT\nPUSH 0\nHALT\n"
	p, err := Assemble(src)
	if err != nil {
		t.Fatal(err)
	}
	b := p.MarshalBinary()
	p2, err := UnmarshalProgram(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(p2.Code) != len(p.Code) {
		t.Fatalf("instrs %d vs %d", len(p2.Code), len(p.Code))
	}
	vm := NewVM(".")
	if _, err := vm.Run(p2); err != nil {
		t.Fatal(err)
	}
	if vm.Output.String() != "42\n" {
		t.Fatalf("out=%q", vm.Output.String())
	}
	dis := Disassemble(p2)
	if !strings.Contains(dis, "start:") || !strings.Contains(dis, "ADD") {
		t.Fatalf("disasm:\n%s", dis)
	}
}
