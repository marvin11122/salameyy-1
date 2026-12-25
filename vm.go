package main

// SALAMEY VM — a small, fast stack-based virtual machine with its own
// text assembler. Architecture:
//
//   - 256-entry value stack (int64), 64 KiB byte-addressable memory
//   - 8 general registers R0..R7 aliasing stack slots for fast locals
//   - flags: ZF (zero), SF (sign), OF (overflow)
//   - syscalls: print, read_file, scan_count, exit, shell (host hooks)
//   - deterministic: no clocks, no randomness inside the VM
//
// Instruction set (mnemonic, operand):
//   PUSH n | POP | DUP | SWAP
//   ADD SUB MUL DIV MOD AND OR XOR SHL SHR NEG NOT
//   LOAD addr | STORE addr | LDBYTE addr | STBYTE addr
//   JMP label | JZ label | JNZ label | JL label | JGE label
//   CALL label | RET
//   PRINT | READFILE | SCAN | SHELL | HALT
//   SETR r | GETR r          (r = 0..7)
// Labels:  name:
// Comments: ;  or //

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Op int

const (
	OpPush Op = iota
	OpPop
	OpDup
	OpSwap
	OpAdd
	OpSub
	OpMul
	OpDiv
	OpMod
	OpAnd
	OpOr
	OpXor
	OpShl
	OpShr
	OpNeg
	OpNot
	OpLoad
	OpStore
	OpLdByte
	OpStByte
	OpJmp
	OpJz
	OpJnz
	OpJl
	OpJge
	OpCall
	OpRet
	OpPrint
	OpReadFile
	OpScan
	OpShell
	OpHalt
	OpSetR
	OpGetR
)

func (o Op) String() string {
	names := []string{"PUSH", "POP", "DUP", "SWAP", "ADD", "SUB", "MUL", "DIV", "MOD", "AND", "OR", "XOR", "SHL", "SHR", "NEG", "NOT", "LOAD", "STORE", "LDBYTE", "STBYTE", "JMP", "JZ", "JNZ", "JL", "JGE", "CALL", "RET", "PRINT", "READFILE", "SCAN", "SHELL", "HALT", "SETR", "GETR"}
	if int(o) < len(names) {
		return names[o]
	}
	return "?"
}

var opByName = func() map[string]Op {
	m := map[string]Op{}
	for i := 0; i <= int(OpGetR); i++ {
		m[Op(i).String()] = Op(i)
	}
	return m
}()

type Instr struct {
	Op  Op
	Arg int64
	Src string
}

type Program struct {
	Code   []Instr
	Labels map[string]int
	Src    string
}

func Assemble(src string) (*Program, error) {
	p := &Program{Labels: map[string]int{}, Src: src}
	lines := strings.Split(src, "\n")
	for ln, raw := range lines {
		line := raw
		for _, c := range []string{";", "//"} {
			if i := strings.Index(line, c); i >= 0 {
				// keep ';' inside strings? VM strings are numbers only, safe.
				line = line[:i]
			}
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasSuffix(line, ":") && !strings.Contains(line, " ") {
			name := strings.TrimSuffix(line, ":")
			if _, dup := p.Labels[name]; dup {
				return nil, fmt.Errorf("line %d: duplicate label %q", ln+1, name)
			}
			p.Labels[name] = len(p.Code)
			continue
		}
		fields := strings.Fields(line)
		mn := strings.ToUpper(fields[0])
		op, ok := opByName[mn]
		if !ok {
			return nil, fmt.Errorf("line %d: unknown instruction %q", ln+1, fields[0])
		}
		ins := Instr{Op: op, Src: raw}
		switch op {
		case OpPush, OpLoad, OpStore, OpLdByte, OpStByte, OpSetR, OpGetR:
			if len(fields) < 2 {
				return nil, fmt.Errorf("line %d: %s needs an operand", ln+1, mn)
			}
			v, err := strconv.ParseInt(fields[1], 0, 64)
			if err != nil {
				return nil, fmt.Errorf("line %d: bad operand %q", ln+1, fields[1])
			}
			ins.Arg = v
		case OpJmp, OpJz, OpJnz, OpJl, OpJge, OpCall:
			if len(fields) < 2 {
				return nil, fmt.Errorf("line %d: %s needs a label", ln+1, mn)
			}
			ins.Arg = -1 // resolved in pass 2; encode label in Src
			ins.Src = fields[1]
		}
		p.Code = append(p.Code, ins)
	}
	// pass 2: resolve jumps
	for i := range p.Code {
		switch p.Code[i].Op {
		case OpJmp, OpJz, OpJnz, OpJl, OpJge, OpCall:
			target, ok := p.Labels[p.Code[i].Src]
			if !ok {
				return nil, fmt.Errorf("undefined label %q", p.Code[i].Src)
			}
			p.Code[i].Arg = int64(target)
		}
	}
	return p, nil
}

const (
	stackSize = 1024
	memSize   = 64 * 1024
	maxSteps  = 100_000_000
)

type VM struct {
	Stack  []int64
	SP     int
	Call   []int
	Regs   [8]int64
	Mem    []byte
	PC     int
	ZF     bool
	SF     bool
	Root   string
	Output strings.Builder
	Steps  int
	// StepLimit overrides the global maxSteps ceiling for this VM when > 0
	// (values above maxSteps are still capped at maxSteps).
	StepLimit int
	// Trace, when non-nil, is invoked after every executed instruction with a
	// snapshot of the post-instruction machine state. See vm_trace.go.
	Trace func(TraceStep)
}

func NewVM(root string) *VM {
	return &VM{Stack: make([]int64, stackSize), Call: make([]int, 0, 64), Mem: make([]byte, memSize), Root: root}
}

func (v *VM) push(x int64) error {
	if v.SP >= len(v.Stack) {
		return fmt.Errorf("stack overflow at pc=%d", v.PC)
	}
	v.Stack[v.SP] = x
	v.SP++
	return nil
}
func (v *VM) pop() (int64, error) {
	if v.SP <= 0 {
		return 0, fmt.Errorf("stack underflow at pc=%d", v.PC)
	}
	v.SP--
	return v.Stack[v.SP], nil
}
func (v *VM) setFlags(a, b, res int64) {
	v.ZF = res == 0
	v.SF = res < 0
	_ = a
	_ = b
}

func (v *VM) Run(p *Program) (int64, error) {
	lim := v.limit()
	for v.PC >= 0 && v.PC < len(p.Code) {
		if v.Steps >= lim {
			return 0, fmt.Errorf("step limit exceeded (%d) — infinite loop?", lim)
		}
		v.Steps++
		pc := v.PC
		ins := p.Code[v.PC]
		next := v.PC + 1
		halted, code, err := v.step(ins, &next)
		v.emitTrace(pc, ins)
		if err != nil {
			return 0, err
		}
		if halted {
			return code, nil
		}
		v.PC = next
	}
	return 0, fmt.Errorf("program ran off the end without HALT")
}

// limit returns the effective step limit: StepLimit when set (and below the
// hard maxSteps ceiling), otherwise maxSteps.
func (v *VM) limit() int {
	if v.StepLimit > 0 && v.StepLimit < maxSteps {
		return v.StepLimit
	}
	return maxSteps
}

// step executes a single instruction. It writes the successor PC through next,
// and reports whether the instruction halted the VM along with the HALT code.
// It does not advance v.PC or record trace output; Run does both.
func (v *VM) step(ins Instr, next *int) (halted bool, code int64, err error) {
	switch ins.Op {
	case OpPush:
		if err := v.push(ins.Arg); err != nil {
			return false, 0, err
		}
	case OpPop:
		_, err := v.pop()
		if err != nil {
			return false, 0, err
		}
	case OpDup:
		x := v.Stack[v.SP-1]
		if err := v.push(x); err != nil {
			return false, 0, err
		}
	case OpSwap:
		v.Stack[v.SP-1], v.Stack[v.SP-2] = v.Stack[v.SP-2], v.Stack[v.SP-1]
	case OpAdd, OpSub, OpMul, OpDiv, OpMod, OpAnd, OpOr, OpXor, OpShl, OpShr:
		b, err := v.pop()
		if err != nil {
			return false, 0, err
		}
		a, err := v.pop()
		if err != nil {
			return false, 0, err
		}
		var r int64
		switch ins.Op {
		case OpAdd:
			r = a + b
		case OpSub:
			r = a - b
		case OpMul:
			r = a * b
		case OpDiv:
			if b == 0 {
				return false, 0, fmt.Errorf("division by zero at pc=%d", v.PC)
			}
			r = a / b
		case OpMod:
			if b == 0 {
				return false, 0, fmt.Errorf("modulo by zero at pc=%d", v.PC)
			}
			r = a % b
		case OpAnd:
			r = a & b
		case OpOr:
			r = a | b
		case OpXor:
			r = a ^ b
		case OpShl:
			r = a << (b & 63)
		case OpShr:
			r = a >> (b & 63)
		}
		v.setFlags(a, b, r)
		if err := v.push(r); err != nil {
			return false, 0, err
		}
	case OpNeg:
		a, _ := v.pop()
		v.push(-a)
	case OpNot:
		a, _ := v.pop()
		v.push(^a)
	case OpLoad:
		addr := int(ins.Arg)
		if addr < 0 || addr+8 > len(v.Mem) {
			return false, 0, fmt.Errorf("LOAD out of bounds %d", addr)
		}
		var x int64
		for i := 0; i < 8; i++ {
			x |= int64(v.Mem[addr+i]) << (8 * i)
		}
		v.push(x)
	case OpStore:
		x, _ := v.pop()
		addr := int(ins.Arg)
		if addr < 0 || addr+8 > len(v.Mem) {
			return false, 0, fmt.Errorf("STORE out of bounds %d", addr)
		}
		for i := 0; i < 8; i++ {
			v.Mem[addr+i] = byte(x >> (8 * i))
		}
	case OpLdByte:
		addr := int(ins.Arg)
		if addr < 0 || addr >= len(v.Mem) {
			return false, 0, fmt.Errorf("LDBYTE out of bounds %d", addr)
		}
		v.push(int64(v.Mem[addr]))
	case OpStByte:
		x, _ := v.pop()
		addr := int(ins.Arg)
		if addr < 0 || addr >= len(v.Mem) {
			return false, 0, fmt.Errorf("STBYTE out of bounds %d", addr)
		}
		v.Mem[addr] = byte(x)
	case OpJmp:
		*next = int(ins.Arg)
	case OpJz:
		if v.ZF {
			*next = int(ins.Arg)
		}
	case OpJnz:
		if !v.ZF {
			*next = int(ins.Arg)
		}
	case OpJl:
		if v.SF {
			*next = int(ins.Arg)
		}
	case OpJge:
		if !v.SF {
			*next = int(ins.Arg)
		}
	case OpCall:
		v.Call = append(v.Call, *next)
		*next = int(ins.Arg)
	case OpRet:
		if len(v.Call) == 0 {
			return false, 0, fmt.Errorf("RET with empty call stack")
		}
		*next = v.Call[len(v.Call)-1]
		v.Call = v.Call[:len(v.Call)-1]
	case OpGetR:
		if ins.Arg < 0 || ins.Arg > 7 {
			return false, 0, fmt.Errorf("bad register %d", ins.Arg)
		}
		v.push(v.Regs[ins.Arg])
	case OpSetR:
		if ins.Arg < 0 || ins.Arg > 7 {
			return false, 0, fmt.Errorf("bad register %d", ins.Arg)
		}
		x, _ := v.pop()
		v.Regs[ins.Arg] = x
	case OpPrint:
		x, _ := v.pop()
		fmt.Fprintf(&v.Output, "%d\n", x)
	case OpReadFile, OpScan, OpShell:
		// Syscalls delegate to host hooks (injected via globals for CLI/MCP reuse).
		if err := v.syscall(ins.Op); err != nil {
			return false, 0, err
		}
	case OpHalt:
		x, _ := v.pop()
		return true, x, nil
	}
	return false, 0, nil
}

var vmHostRoot = "."

func (v *VM) syscall(op Op) error {
	// convention: address of NUL-terminated string in Mem on stack top
	addr, err := v.pop()
	if err != nil {
		return err
	}
	start := int(addr)
	end := start
	for end < len(v.Mem) && v.Mem[end] != 0 {
		end++
	}
	arg := string(v.Mem[start:end])
	switch op {
	case OpReadFile:
		full := filepath.Join(vmHostRoot, arg)
		b, err := os.ReadFile(full)
		if err != nil {
			return fmt.Errorf("READFILE %s: %w", arg, err)
		}
		outAddr := 4096
		copy(v.Mem[outAddr:], b)
		if outAddr+len(b) < len(v.Mem) {
			v.Mem[outAddr+len(b)] = 0
		}
		return v.push(int64(outAddr))
	case OpScan:
		r, err := scanRepo(vmHostRoot)
		if err != nil {
			return err
		}
		return v.push(int64(r.Health))
	case OpShell:
		out := RunTool(context.Background(), vmHostRoot, "run_shell", map[string]string{"command": arg})
		outAddr := 8192
		copy(v.Mem[outAddr:], out)
		if outAddr+len(out) < len(v.Mem) {
			v.Mem[outAddr+len(out)] = 0
		}
		return v.push(int64(outAddr))
	}
	return nil
}

// RunSource assembles + runs source; returns (exitValue, output, steps, error).
func RunSource(root, src string) (int64, string, int, error) {
	vmHostRoot = root
	prog, err := Assemble(src)
	if err != nil {
		return 0, "", 0, err
	}
	vm := NewVM(root)
	code, err := vm.Run(prog)
	return code, vm.Output.String(), vm.Steps, err
}
