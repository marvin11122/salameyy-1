package main

// SALAMEY VM execution trace.
//
// The VM exposes an optional hook (VM.Trace) that Run invokes after every
// executed instruction. Trace.Run wires a collector into that hook, so the
// interpreter loop exists exactly once and RunSource keeps its original API
// and behaviour.
//
// TraceStep is a post-instruction snapshot:
//   - PC/Op/Arg identify the instruction that just executed at that PC.
//   - SP and Stack describe the value stack after the instruction. Stack holds
//     a copied slice of at most traceStackCap top slots, bottom→top, so the
//     top of stack is Stack[len(Stack)-1] (empty when SP == 0).
//   - Regs is the full register file after the instruction.
//   - Output is the cumulative program output emitted so far.

import "fmt"

// traceStackCap is the maximum number of top-of-stack slots kept per step.
const traceStackCap = 8

// TraceStep records the post-instruction state of one VM step.
type TraceStep struct {
	PC     int
	Op     string
	Arg    int64
	SP     int
	Stack  []int64 // top snapshot (copy), bottom→top, TOS last
	Regs   [8]int64
	Output string // cumulative output after this step
}

// Top returns the value on top of the stack after this step, if any.
func (s TraceStep) Top() (int64, bool) {
	if len(s.Stack) == 0 {
		return 0, false
	}
	return s.Stack[len(s.Stack)-1], true
}

// ChangedRegs returns a compact list of registers that differ from prev,
// e.g. "R1=5 R3=0". It returns "" when no register changed.
func (s TraceStep) ChangedRegs(prev [8]int64) string {
	out := ""
	for i := range s.Regs {
		if s.Regs[i] != prev[i] {
			if out != "" {
				out += " "
			}
			out += fmt.Sprintf("R%d=%d", i, s.Regs[i])
		}
	}
	return out
}

// snapshot builds the TraceStep for the instruction just executed at pc.
func (v *VM) snapshot(pc int, ins Instr) TraceStep {
	step := TraceStep{
		PC:     pc,
		Op:     ins.Op.String(),
		Arg:    ins.Arg,
		SP:     v.SP,
		Regs:   v.Regs,
		Output: v.Output.String(),
	}
	n := v.SP
	if n > traceStackCap {
		n = traceStackCap
	}
	if n > 0 {
		step.Stack = make([]int64, n)
		copy(step.Stack, v.Stack[v.SP-n:v.SP])
	}
	return step
}

// emitTrace invokes the VM's trace hook if one is installed.
func (v *VM) emitTrace(pc int, ins Instr) {
	if v.Trace == nil {
		return
	}
	v.Trace(v.snapshot(pc, ins))
}

// TraceRun assembles and runs src against root, collecting a TraceStep for
// every executed instruction. maxSteps caps execution when > 0 (it is further
// capped at the global maxSteps ceiling); values <= 0 use the global default.
//
// It returns the trace, the HALT exit value (0 on error), the program output,
// and any assembly/execution error. On success, len(trace) equals the number
// of executed steps and the last step is the HALT instruction.
func TraceRun(root, src string, maxSteps int) ([]TraceStep, int64, string, error) {
	vmHostRoot = root
	prog, err := Assemble(src)
	if err != nil {
		return nil, 0, "", err
	}
	limit := maxSteps
	if limit <= 0 {
		limit = defaultStepLimit()
	}
	vm := NewVM(root)
	vm.StepLimit = limit
	trace := make([]TraceStep, 0, 64)
	vm.Trace = func(s TraceStep) {
		trace = append(trace, s)
	}
	code, err := vm.Run(prog)
	return trace, code, vm.Output.String(), err
}

// defaultStepLimit avoids shadowing the package-level maxSteps constant inside
// TraceRun, whose parameter intentionally carries the name maxSteps.
func defaultStepLimit() int {
	return maxSteps
}
