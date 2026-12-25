package main

import (
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
)

func runVMCLI(args []string) {
	if len(args) > 0 && (args[0] == "dis" || args[0] == "compile" || args[0] == "runbc") {
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "usage: salamey vm "+args[0]+" FILE [OUT]")
			os.Exit(1)
		}
		switch args[0] {
		case "dis":
			b, err := os.ReadFile(args[1])
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			var p *Program
			if len(b) >= 4 && string(b[:4]) == "SVM1" {
				p, err = UnmarshalProgram(b)
			} else {
				p, err = Assemble(string(b))
			}
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			fmt.Print(Disassemble(p))
		case "compile":
			b, err := os.ReadFile(args[1])
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			p, err := Assemble(string(b))
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			out := args[1] + ".bc"
			if len(args) > 2 {
				out = args[2]
			}
			if err := os.WriteFile(out, p.MarshalBinary(), 0o644); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			fmt.Fprintf(os.Stderr, "[vm] compiled %s (%d instr)\n", out, len(p.Code))
		case "runbc":
			b, err := os.ReadFile(args[1])
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			p, err := UnmarshalProgram(b)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			root := "."
			if len(args) > 2 {
				root = args[2]
			}
			vmHostRoot = root
			vm := NewVM(root)
			code, err := vm.Run(p)
			fmt.Print(vm.Output.String())
			fmt.Fprintf(os.Stderr, "[vm] exit=%d steps=%d\n", code, vm.Steps)
			if err != nil {
				fmt.Fprintln(os.Stderr, "vm error:", err)
				os.Exit(1)
			}
		}
		return
	}
	if len(args) > 0 && args[0] == "trace" {
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "usage: salamey vm trace FILE.svm [root]")
			os.Exit(1)
		}
		b, err := os.ReadFile(args[1])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		root := "."
		if len(args) > 2 {
			root = args[2]
		}
		trace, code, _, err := TraceRun(root, string(b), 0)
		printTraceTable(os.Stdout, trace)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[vm trace] exit=%d steps=%d error=%v\n", code, len(trace), err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "[vm trace] exit=%d steps=%d\n", code, len(trace))
		if code != 0 {
			os.Exit(int(code))
		}
		return
	}
	if len(args) == 0 || args[0] == "asm" {
		fmt.Println("SALAMEY VM — stack machine, 64KiB memory, 8 registers, syscalls")
		fmt.Println("PUSH n POP DUP SWAP ADD SUB MUL DIV MOD AND OR XOR SHL SHR NEG NOT")
		fmt.Println("LOAD a STORE a LDBYTE a STBYTE a  JMP/JZ/JNZ/JL/JGE label  CALL label RET")
		fmt.Println("SETR r GETR r  PRINT  READFILE(strAddr) SCAN SHELL(strAddr) HALT")
		fmt.Println("labels: name:   comments: ;  exit = value on stack at HALT")
		fmt.Println("vm dis FILE.svm|FILE.bc | vm compile FILE.svm [OUT.bc] | vm runbc FILE.bc [root] | vm trace FILE.svm [root]")
		if len(args) == 0 {
			fmt.Println("usage: salamey vm run FILE.svm [root] | vm trace FILE.svm [root]")
		}
		return
	}
	if args[0] != "run" || len(args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: salamey vm run FILE.svm [root] | vm trace FILE.svm [root]")
		os.Exit(1)
	}
	b, err := os.ReadFile(args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	root := "."
	if len(args) > 2 {
		root = args[2]
	}
	code, out, steps, err := RunSource(root, string(b))
	fmt.Print(out)
	fmt.Fprintf(os.Stderr, "[vm] exit=%d steps=%d\n", code, steps)
	if err != nil {
		fmt.Fprintln(os.Stderr, "vm error:", err)
		os.Exit(1)
	}
	if code != 0 {
		os.Exit(int(code))
	}
}

// printTraceTable renders a compact, aligned execution trace.
func printTraceTable(w io.Writer, trace []TraceStep) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "STEP\tPC\tOP\tARG\tSP\tTOP\tREGS\tOUTPUT")
	var prev [8]int64
	for i, s := range trace {
		arg := "-"
		if opTakesArg(s.Op) {
			arg = fmt.Sprintf("%d", s.Arg)
		}
		top := "-"
		if v, ok := s.Top(); ok {
			top = fmt.Sprintf("%d", v)
		}
		regs := s.ChangedRegs(prev)
		if regs == "" {
			regs = "-"
		}
		fmt.Fprintf(tw, "%d\t%d\t%s\t%s\t%d\t%s\t%s\t%s\n",
			i+1, s.PC, s.Op, arg, s.SP, top, regs, compactTraceOutput(s.Output))
		prev = s.Regs
	}
	tw.Flush()
}

// opTakesArg reports whether an instruction mnemonic carries an operand.
func opTakesArg(op string) bool {
	switch op {
	case "PUSH", "LOAD", "STORE", "LDBYTE", "STBYTE",
		"JMP", "JZ", "JNZ", "JL", "JGE", "CALL", "SETR", "GETR":
		return true
	}
	return false
}

// compactTraceOutput flattens cumulative output for the table's OUTPUT column:
// trailing newlines are dropped, embedded newlines become "\n", and long
// output is truncated with an ellipsis.
func compactTraceOutput(out string) string {
	s := strings.TrimRight(out, "\n")
	if s == "" {
		return "-"
	}
	s = strings.ReplaceAll(s, "\n", `\n`)
	if r := []rune(s); len(r) > 48 {
		s = string(r[:45]) + "..."
	}
	return s
}
