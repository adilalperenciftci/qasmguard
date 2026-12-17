// Package qasm parses OpenQASM and expands gate calls into an indexed circuit.
package qasm

import (
	"fmt"
	"strings"
)

const (
	MaxBytes = 8 << 20
	MaxOps   = 300000
	MaxWires = 4096
	maxDepth = 96
)

type Position struct {
	File   string
	Line   int
	Column int
}

type Error struct {
	Position
	Message  string
	Register bool
}

func (e *Error) Error() string {
	return fmt.Sprintf("%s:%d:%d: %s", e.File, e.Line, e.Column, e.Message)
}

type Register struct {
	Name        string
	Start, Size int
}
type Circuit struct {
	Version      int
	N, Bits      int
	Qregs, Cregs []Register
	Ops          []Op
}

func (c *Circuit) Label(q int) string {
	for _, r := range c.Qregs {
		if q >= r.Start && q < r.Start+r.Size {
			return fmt.Sprintf("%s[%d]", r.Name, q-r.Start)
		}
	}
	return fmt.Sprintf("q[%d]", q)
}

type Condition struct {
	Start, Size int
	Value       string // Little-endian bits, including leading zeros.
	Not         bool
}

func (c *Condition) Holds(bits []bool) bool {
	for i := 0; i < c.Size; i++ {
		if bits[c.Start+i] != (c.Value[i] == '1') {
			return c.Not
		}
	}
	return !c.Not
}

// If and else ops jump to the next clause or past the block. Conditions are
// read once, even when the block writes its own condition register.
type Op struct {
	Position
	Name            string
	Q               []int
	Params          []float64
	Bit             int
	Cond            *Condition
	Jump            int
	Unit            string
	Opaque, Inverse bool
	Modern          bool // OpenQASM 3 changes the phase convention for U.
	Controls        int
	Negative        uint64
}

func (o Op) Gate() bool {
	switch o.Name {
	case "if", "else", "end", "reset", "measure", "barrier", "delay":
		return false
	}
	return true
}
func (o Op) String() string {
	var b strings.Builder
	if o.Inverse {
		b.WriteString("inv @ ")
	}
	for i := 0; i < o.Controls; i++ {
		if o.Negative&(1<<i) != 0 {
			b.WriteString("negctrl @ ")
		} else {
			b.WriteString("ctrl @ ")
		}
	}
	b.WriteString(o.Name)
	for i, a := range o.Params {
		if i == 0 {
			b.WriteByte('(')
		} else {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%.8g", a)
	}
	if len(o.Params) > 0 {
		b.WriteByte(')')
	}
	for i, q := range o.Q {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, " q[%d]", q)
	}
	return b.String()
}

type signature struct{ angles, wires int }

var builtin = map[string]signature{
	"U": {3, 1}, "u": {3, 1}, "u3": {3, 1}, "u2": {2, 1}, "u1": {1, 1}, "u0": {1, 1},
	"id": {0, 1}, "x": {0, 1}, "y": {0, 1}, "z": {0, 1}, "h": {0, 1}, "s": {0, 1}, "sdg": {0, 1}, "t": {0, 1}, "tdg": {0, 1},
	"sx": {0, 1}, "sxdg": {0, 1}, "p": {1, 1}, "phase": {1, 1}, "rx": {1, 1}, "ry": {1, 1}, "rz": {1, 1}, "r": {2, 1},
	"CX": {0, 2}, "cx": {0, 2}, "cy": {0, 2}, "cz": {0, 2}, "ch": {0, 2}, "csx": {0, 2}, "swap": {0, 2}, "iswap": {0, 2}, "ecr": {0, 2},
	"crx": {1, 2}, "cry": {1, 2}, "crz": {1, 2}, "cu1": {1, 2}, "cp": {1, 2}, "cphase": {1, 2}, "cu3": {3, 2}, "cu": {4, 2},
	"rxx": {1, 2}, "ryy": {1, 2}, "rzz": {1, 2}, "rzx": {1, 2},
	"ccx": {0, 3}, "cswap": {0, 3}, "rccx": {0, 3}, "rc3x": {0, 4}, "c3x": {0, 4}, "c3sqrtx": {0, 4}, "c3sx": {0, 4}, "c4x": {0, 5},
	"gphase": {1, 0},
}
