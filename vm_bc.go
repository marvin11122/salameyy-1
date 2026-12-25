package main

// Bytecode format v1 (little-endian):
//   magic "SVM1" | u32 instrCount | per instr: u8 op, i64 arg
//   u32 numLabels | per label: u8 nameLen, name, u32 index

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
)

func (p *Program) MarshalBinary() []byte {
	var buf bytes.Buffer
	buf.WriteString("SVM1")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(len(p.Code)))
	for _, in := range p.Code {
		buf.WriteByte(byte(in.Op))
		_ = binary.Write(&buf, binary.LittleEndian, in.Arg)
	}
	_ = binary.Write(&buf, binary.LittleEndian, uint32(len(p.Labels)))
	names := make([]string, 0, len(p.Labels))
	for n := range p.Labels {
		names = append(names, n)
	}
	for i := 0; i < len(names); i++ {
		for j := i + 1; j < len(names); j++ {
			if names[j] < names[i] {
				names[i], names[j] = names[j], names[i]
			}
		}
	}
	for _, n := range names {
		buf.WriteByte(byte(len(n)))
		buf.WriteString(n)
		_ = binary.Write(&buf, binary.LittleEndian, uint32(p.Labels[n]))
	}
	return buf.Bytes()
}

func UnmarshalProgram(data []byte) (*Program, error) {
	if len(data) < 8 || string(data[:4]) != "SVM1" {
		return nil, fmt.Errorf("bad SVM bytecode magic")
	}
	r := bytes.NewReader(data[4:])
	var n uint32
	if err := binary.Read(r, binary.LittleEndian, &n); err != nil {
		return nil, err
	}
	p := &Program{Labels: map[string]int{}}
	for i := uint32(0); i < n; i++ {
		opb, err := r.ReadByte()
		if err != nil {
			return nil, err
		}
		var arg int64
		if err := binary.Read(r, binary.LittleEndian, &arg); err != nil {
			return nil, err
		}
		if Op(opb) > OpGetR {
			return nil, fmt.Errorf("bad opcode %d", opb)
		}
		p.Code = append(p.Code, Instr{Op: Op(opb), Arg: arg})
	}
	var nl uint32
	if err := binary.Read(r, binary.LittleEndian, &nl); err != nil {
		return nil, err
	}
	inv := map[int]string{}
	for i := uint32(0); i < nl; i++ {
		lb, err := r.ReadByte()
		if err != nil {
			return nil, err
		}
		name := make([]byte, int(lb))
		if _, err := r.Read(name); err != nil {
			return nil, err
		}
		var idx uint32
		if err := binary.Read(r, binary.LittleEndian, &idx); err != nil {
			return nil, err
		}
		p.Labels[string(name)] = int(idx)
		inv[int(idx)] = string(name)
	}
	_ = inv
	return p, nil
}

func Disassemble(p *Program) string {
	inv := map[int]string{}
	for name, idx := range p.Labels {
		inv[idx] = name
	}
	var sb strings.Builder
	for i, in := range p.Code {
		if name, ok := inv[i]; ok {
			fmt.Fprintf(&sb, "%s:\n", name)
		}
		switch in.Op {
		case OpPush, OpLoad, OpStore, OpLdByte, OpStByte, OpSetR, OpGetR:
			fmt.Fprintf(&sb, "  %-8s %d\n", in.Op, in.Arg)
		case OpJmp, OpJz, OpJnz, OpJl, OpJge, OpCall:
			target := "?"
			if n, ok := inv[int(in.Arg)]; ok {
				target = n
			}
			fmt.Fprintf(&sb, "  %-8s %s\n", in.Op, target)
		default:
			fmt.Fprintf(&sb, "  %s\n", in.Op)
		}
	}
	return sb.String()
}
