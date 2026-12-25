package main

import (
	"fmt"
	"os"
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
	if len(args) == 0 || args[0] == "asm" {
		fmt.Println("SALAMEY VM — stack machine, 64KiB memory, 8 registers, syscalls")
		fmt.Println("PUSH n POP DUP SWAP ADD SUB MUL DIV MOD AND OR XOR SHL SHR NEG NOT")
		fmt.Println("LOAD a STORE a LDBYTE a STBYTE a  JMP/JZ/JNZ/JL/JGE label  CALL label RET")
		fmt.Println("SETR r GETR r  PRINT  READFILE(strAddr) SCAN SHELL(strAddr) HALT")
		fmt.Println("labels: name:   comments: ;  exit = value on stack at HALT")
		fmt.Println("vm dis FILE.svm|FILE.bc | vm compile FILE.svm [OUT.bc] | vm runbc FILE.bc [root]")
		if len(args) == 0 {
			fmt.Println("usage: salamey vm run FILE.svm [root]")
		}
		return
	}
	if args[0] != "run" || len(args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: salamey vm run FILE.svm [root]")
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
