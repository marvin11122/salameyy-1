package main

import (
	"os"
	"strings"
	"testing"
)

func TestTraceRunFib10(t *testing.T) {
	src, err := os.ReadFile("examples/fib.svm")
	if err != nil {
		t.Fatalf("read examples/fib.svm: %v", err)
	}
	trace, code, out, err := TraceRun(".", string(src), 0)
	if err != nil {
		t.Fatalf("TraceRun fib: %v", err)
	}
	if code != 0 {
		t.Fatalf("exit=%d, want 0", code)
	}
	if out != "89\n" {
		t.Fatalf("output=%q, want %q", out, "89\n")
	}
	// 6 init + 10 iterations * 17 + 4 final check + 4 tail = 184 steps.
	const wantSteps = 184
	if len(trace) != wantSteps {
		t.Fatalf("trace length=%d, want %d", len(trace), wantSteps)
	}
	// RunSource must keep returning the same program result and step count.
	code2, out2, steps, err := RunSource(".", string(src))
	if err != nil || code2 != 0 || out2 != "89\n" {
		t.Fatalf("RunSource fib code=%d out=%q err=%v", code2, out2, err)
	}
	if steps != wantSteps {
		t.Fatalf("RunSource steps=%d, want %d", steps, wantSteps)
	}
	if len(trace) != steps {
		t.Fatalf("trace length=%d != steps=%d", len(trace), steps)
	}

	first := trace[0]
	if first.PC != 0 || first.Op != "PUSH" || first.Arg != 0 {
		t.Fatalf("unexpected first step: %+v", first)
	}
	if first.SP != 1 || len(first.Stack) != 1 || first.Stack[0] != 0 {
		t.Fatalf("unexpected first step stack: %+v", first)
	}
	if first.Output != "" {
		t.Fatalf("first step output=%q, want empty", first.Output)
	}

	prog, err := Assemble(string(src))
	if err != nil {
		t.Fatalf("Assemble fib: %v", err)
	}
	last := trace[len(trace)-1]
	if last.Op != "HALT" || last.PC != len(prog.Code)-1 || last.Arg != 0 {
		t.Fatalf("unexpected last step: %+v", last)
	}
	// JZ does not pop its comparison value, so the 11 loop checks (i=0..10)
	// leave 11 values on the stack; HALT then pops the final 0 and leaves 11.
	if last.SP != 11 {
		t.Fatalf("HALT step SP=%d, want 11", last.SP)
	}
	if top, ok := last.Top(); !ok || top != 0 {
		t.Fatalf("HALT step TOS=%d,%v, want 0,true", top, ok)
	}
	if len(last.Stack) != traceStackCap {
		t.Fatalf("HALT step stack snapshot len=%d, want %d", len(last.Stack), traceStackCap)
	}
	if last.Output != "89\n" {
		t.Fatalf("last step cumulative output=%q, want %q", last.Output, "89\n")
	}
	wantRegs := [8]int64{55, 89, 10, 55, 0, 0, 0, 0}
	if last.Regs != wantRegs {
		t.Fatalf("final regs=%v, want %v", last.Regs, wantRegs)
	}

	// PRINT must show cumulative output right at the step that printed it and
	// must pop exactly one value.
	prints := 0
	for i, s := range trace {
		if s.Op == "PRINT" {
			prints++
			if s.PC != 24 {
				t.Fatalf("PRINT at step %d pc=%d, want 24", i+1, s.PC)
			}
			if s.Output != "89\n" {
				t.Fatalf("PRINT step output=%q, want %q", s.Output, "89\n")
			}
			if i == 0 || trace[i-1].Op != "GETR" || s.SP != trace[i-1].SP-1 {
				t.Fatalf("PRINT step %d did not pop: prev=%+v cur=%+v", i+1, trace[i-1], s)
			}
		}
		if len(s.Stack) > traceStackCap {
			t.Fatalf("step %d stack snapshot length=%d > %d", i+1, len(s.Stack), traceStackCap)
		}
		if len(s.Stack) != min(s.SP, traceStackCap) {
			t.Fatalf("step %d stack snapshot length=%d, want %d", i+1, len(s.Stack), min(s.SP, traceStackCap))
		}
	}
	if prints != 1 {
		t.Fatalf("PRINT executed %d times, want 1", prints)
	}
}

func TestTraceRunTinyTwoStep(t *testing.T) {
	trace, code, out, err := TraceRun(".", "PUSH 7\nHALT\n", 0)
	if err != nil {
		t.Fatalf("TraceRun: %v", err)
	}
	if code != 7 {
		t.Fatalf("exit=%d, want 7", code)
	}
	if out != "" {
		t.Fatalf("output=%q, want empty", out)
	}
	if len(trace) != 2 {
		t.Fatalf("trace length=%d, want 2", len(trace))
	}
	s0, s1 := trace[0], trace[1]
	if s0.PC != 0 || s0.Op != "PUSH" || s0.Arg != 7 || s0.SP != 1 || len(s0.Stack) != 1 || s0.Stack[0] != 7 {
		t.Fatalf("unexpected step 0: %+v", s0)
	}
	if s0.Regs != ([8]int64{}) {
		t.Fatalf("step 0 regs=%v, want zero", s0.Regs)
	}
	if s1.PC != 1 || s1.Op != "HALT" || s1.Arg != 0 || s1.SP != 0 || len(s1.Stack) != 0 {
		t.Fatalf("unexpected step 1: %+v", s1)
	}
	if s1.Output != "" {
		t.Fatalf("step 1 output=%q, want empty", s1.Output)
	}
	// RunSource for the same program must still report 2 steps.
	if c, o, steps, err := RunSource(".", "PUSH 7\nHALT\n"); err != nil || c != 7 || o != "" || steps != 2 {
		t.Fatalf("RunSource code=%d out=%q steps=%d err=%v", c, o, steps, err)
	}
}

func TestTraceSnapshotsAreCopies(t *testing.T) {
	src := "PUSH 1\nPUSH 2\nPUSH 3\nPUSH 4\nPUSH 5\nPUSH 6\nPUSH 7\nPUSH 8\nPUSH 9\nPUSH 10\nHALT\n"
	trace, code, _, err := TraceRun(".", src, 0)
	if err != nil || code != 10 {
		t.Fatalf("TraceRun code=%d err=%v, want code 10", code, err)
	}
	if len(trace) != 11 {
		t.Fatalf("trace length=%d, want 11", len(trace))
	}
	// Step 10 (index 9) has SP=10 but the snapshot keeps only the 8 top slots.
	s9 := trace[9]
	if s9.SP != 10 {
		t.Fatalf("step 9 SP=%d, want 10", s9.SP)
	}
	want := []int64{3, 4, 5, 6, 7, 8, 9, 10}
	if len(s9.Stack) != len(want) {
		t.Fatalf("step 9 stack=%v, want %v", s9.Stack, want)
	}
	for i := range want {
		if s9.Stack[i] != want[i] {
			t.Fatalf("step 9 stack=%v, want %v", s9.Stack, want)
		}
	}
	if top, ok := s9.Top(); !ok || top != 10 {
		t.Fatalf("step 9 Top()=%d,%v want 10,true", top, ok)
	}
	// HALT pops 10 (the exit value) and leaves 1..9 on the stack.
	s10 := trace[10]
	if s10.Op != "HALT" || s10.SP != 9 {
		t.Fatalf("step 10=%+v, want HALT with SP=9", s10)
	}
	if top, ok := s10.Top(); !ok || top != 9 {
		t.Fatalf("step 10 Top()=%d,%v want 9,true", top, ok)
	}

	// Snapshots must not alias the live VM stack or each other.
	trace[0].Stack[0] = -999
	if trace[1].Stack[0] != 1 || trace[1].Stack[1] != 2 {
		t.Fatalf("mutating an earlier snapshot changed a later one: %v", trace[1].Stack)
	}
	if trace[9].Stack[0] != 3 {
		t.Fatalf("mutating trace[0] changed trace[9]: %v", trace[9].Stack)
	}
}

func TestTraceChangedRegs(t *testing.T) {
	src := "PUSH 5\nSETR 2\nPUSH 0\nHALT\n"
	trace, code, _, err := TraceRun(".", src, 0)
	if err != nil || code != 0 {
		t.Fatalf("TraceRun code=%d err=%v", code, err)
	}
	if len(trace) != 4 {
		t.Fatalf("trace length=%d, want 4", len(trace))
	}
	if got := trace[1].ChangedRegs(trace[0].Regs); got != "R2=5" {
		t.Fatalf("ChangedRegs=%q, want %q", got, "R2=5")
	}
	if got := trace[1].ChangedRegs(trace[1].Regs); got != "" {
		t.Fatalf("ChangedRegs against self=%q, want empty", got)
	}
	if trace[1].Regs != ([8]int64{0, 0, 5, 0, 0, 0, 0, 0}) {
		t.Fatalf("regs after SETR=%v", trace[1].Regs)
	}
}

func TestTraceRunStepLimit(t *testing.T) {
	trace, _, _, err := TraceRun(".", "loop:\nJMP loop\n", 10)
	if err == nil {
		t.Fatal("infinite loop must hit the step limit")
	}
	if !strings.Contains(err.Error(), "step limit exceeded") {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(trace) != 10 {
		t.Fatalf("trace length=%d, want 10", len(trace))
	}
	for i, s := range trace {
		if s.Op != "JMP" || s.PC != 0 || s.Arg != 0 {
			t.Fatalf("step %d=%+v, want JMP 0 -> 0", i+1, s)
		}
	}
}

func TestTraceRunErrors(t *testing.T) {
	if trace, _, _, err := TraceRun(".", "BOGUS\n", 0); err == nil || len(trace) != 0 {
		t.Fatalf("assemble error: trace=%v err=%v", trace, err)
	}
	// The failing DIV step is executed (and traced) before the error surfaces.
	trace, _, _, err := TraceRun(".", "PUSH 1\nPUSH 0\nDIV\nHALT\n", 0)
	if err == nil {
		t.Fatal("division by zero must error")
	}
	if len(trace) != 3 {
		t.Fatalf("trace length=%d, want 3", len(trace))
	}
	if last := trace[len(trace)-1]; last.Op != "DIV" || last.SP != 0 {
		t.Fatalf("unexpected failing step: %+v", last)
	}
}
