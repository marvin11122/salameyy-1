package main

import "testing"

func TestVMArithmetic(t *testing.T) {
	code, out, _, err := RunSource(".", "PUSH 6\nPUSH 7\nMUL\nPRINT\nPUSH 0\nHALT\n")
	if err != nil || code != 0 || out != "42\n" {
		t.Fatalf("code=%d out=%q err=%v", code, out, err)
	}
}

func TestVMLoopFib(t *testing.T) {
	// fib(10) via registers: R0=a=0 R1=b=1 R2=i=0 ; loop while i<10
	src := `
PUSH 0
SETR 0
PUSH 1
SETR 1
PUSH 0
SETR 2
loop:
GETR 2
PUSH 10
SUB
JZ done
GETR 0
GETR 1
ADD
SETR 0
GETR 1
PUSH 0
SWAP
POP
GETR 0
ADD
`
	// simpler explicit loop program below replaces the sketch above
	src = `
PUSH 0
SETR 0
PUSH 1
SETR 1
PUSH 0
SETR 2
loop:
GETR 2
PUSH 10
SUB
JZ done
GETR 1
SETR 3
GETR 0
GETR 1
ADD
SETR 1
GETR 3
SETR 0
GETR 2
PUSH 1
ADD
SETR 2
JMP loop
done:
GETR 1
PRINT
PUSH 0
HALT
`
	code, out, steps, err := RunSource(".", src)
	if err != nil || code != 0 || out != "89\n" || steps == 0 {
		t.Fatalf("fib10 code=%d out=%q steps=%d err=%v", code, out, steps, err)
	}
}

func TestVMMemoryAndCall(t *testing.T) {
	src := `
PUSH 65
STBYTE 100
LDBYTE 100
CALL inc
PRINT
PUSH 0
HALT
inc:
PUSH 1
ADD
RET
`
	code, out, _, err := RunSource(".", src)
	if err != nil || code != 0 || out != "66\n" {
		t.Fatalf("code=%d out=%q err=%v", code, out, err)
	}
}

func TestVMErrors(t *testing.T) {
	if _, _, _, err := RunSource(".", "PUSH 1\nPUSH 0\nDIV\nHALT\n"); err == nil {
		t.Fatal("div by zero must error")
	}
	if _, err := Assemble("JMP nowhere\n"); err == nil {
		t.Fatal("undefined label must error")
	}
	if _, _, _, err := RunSource(".", "POP\n"); err == nil {
		t.Fatal("stack underflow must error")
	}
}
