package qasm

import (
	"errors"
	"strings"
	"testing"
)

func TestInvalidIndexHasRegisterDiagnostic(t *testing.T) {
	for _, index := range []string{"-1", "2147483648", "99999999999999"} {
		_, err := Parse("OPENQASM 2.0; qreg a[2]; x a[" + index + "];")
		var e *Error
		if !errors.As(err, &e) || !e.Register {
			t.Errorf("index %s: %v", index, err)
		}
	}
}
func TestDeclarationsAndExpansionLimits(t *testing.T) {
	for _, src := range []string{
		"OPENQASM 2.0;",
		"OPENQASM 2.0; qreg q[1]; gate foo a { x a; } gate foo b { x b; }",
		"OPENQASM 3; qubit q; pow(1024) @ pow(1024) @ x q;",
		"OPENQASM 2.0; qreg q[4096];" + strings.Repeat("x q;", 74),
	} {
		if _, err := Parse(src); err == nil {
			t.Errorf("accepted %.128s", src)
		}
	}
}
func TestVersionTwoNameCompatibility(t *testing.T) {
	c, err := Parse("OPENQASM 2.0; qreg q[1]; gate delay a { U(pi,0,pi) a; } delay q; gate bit a { delay a; } bit q;")
	if err != nil || len(c.Ops) != 2 {
		t.Fatal(err)
	}
}
func TestConditionReadsFullWidth(t *testing.T) {
	c, err := Parse("OPENQASM 2.0; qreg q[1]; creg c[90]; if(c==18446744073709551616) x q;")
	if err != nil {
		t.Fatal(err)
	}
	in := make([]bool, 90)
	in[64] = true
	if !c.Ops[0].Cond.Holds(in) {
		t.Fatal("high bit lost")
	}
	in[0] = true
	if c.Ops[0].Cond.Holds(in) {
		t.Fatal("low bit ignored")
	}
}
