package qasm

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const sample2 = `OPENQASM 2.0;
include "qelib1.inc";
gate rot(t) a { U(2*t,0,0) a; }
gate echo(s) a,b { rot(s/2) a; CX a,b; barrier a,b; }
opaque blackbox(theta) a;
qreg q[2]; qreg r[2]; creg c[2];
echo(pi) q,r;
measure r -> c;
if(c==3) reset q;
blackbox(sin(pi/2)+cos(0)+tan(0)+exp(0)+ln(1)+sqrt(4)+2^3) r[0];
`
const sample3 = `OPENQASM 3.0;
include "stdgates.inc";
qubit[2] a;
bit[2] c;
const float theta = π/2;
ctrl @ inv @ rx(theta) a[0], a[1];
delay[100ns] a[1];
c = measure a;
if (c[0]) { x a[1]; } else { reset a; }
`

func TestExpansionAndPosition(t *testing.T) {
	c, err := Parse(sample2)
	if err != nil {
		t.Fatal(err)
	}
	if c.N != 4 || c.Bits != 2 || len(c.Ops) < 10 {
		t.Fatalf("wrong sizes: %+v", c)
	}
	if c.Ops[0].Line != 7 || math.Abs(c.Ops[0].Params[0]-math.Pi) > 1e-13 || !slices.Equal(c.Ops[4].Q, []int{1, 3}) {
		t.Fatal(c.Ops)
	}
	last := c.Ops[len(c.Ops)-1]
	if !last.Opaque || last.Params[0] != 13 || last.Line != 10 {
		t.Fatal(last)
	}
}
func TestModernSyntax(t *testing.T) {
	c, err := Parse(sample3)
	if err != nil {
		t.Fatal(err)
	}
	if c.N != 2 || c.Bits != 2 || len(c.Ops) < 7 || !c.Ops[0].Inverse || c.Ops[0].Controls != 1 || c.Ops[1].Unit != "ns" || c.Ops[3].Bit != 1 {
		t.Fatal(c)
	}
}
func TestRegisterBoundary(t *testing.T) {
	for _, op := range []string{"x q[2];", "x ghost;", "reset q[17];", "barrier q[4];", "measure q[2] -> c;", "cx q[0],q[4];"} {
		_, err := Parse("OPENQASM 2.0;\nqreg q[2]; creg c[1];\n" + op)
		var e *Error
		if !errors.As(err, &e) || !e.Register || e.Line != 3 {
			t.Errorf("%s got %v", op, err)
		}
	}
}
func TestRejectMalformed(t *testing.T) {
	for _, s := range []string{"qreg q[0];", "qreg x[9999999999999999];", "qreg q[2]; x q[-1];", "qreg q[2]; cx q[1],q[1];", "gate zzz a { zzz a; }", "gate foo a { x b; }", "qreg q[2]; creg c[1]; measure q -> c;", "qreg q[1]; rz(1/0) q;", "qreg q[1]; rz(1e999) q;", "qreg q[2]; u2(pi) q;", "/*", "qreg q[2]; x q", "qreg q[2]; if(q==0) reset q;", "qreg q[2]; qreg q[1];", "unknown q;", "qreg q[2]; h " + strings.Repeat("(", 2000), "qreg q[1]; rz(" + strings.Repeat("-", 2000) + "1) q;", "gate foo a { measure a; }"} {
		if _, err := Parse("OPENQASM 2.0; " + s); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
}
func TestLocalIncludes(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"outer.qasm":  "OPENQASM 2.0;\ninclude \"lib.inc\";\nqreg a[1]; foo a;",
		"lib.inc":     "include \"g.inc\"; gate foo a { bar a; }",
		"g.inc":       "gate bar b { U(pi,0,pi) b; }",
		"cycle.qasm":  "OPENQASM 2.0; include \"self.inc\";",
		"self.inc":    "include \"self.inc\";",
		"escape.qasm": "OPENQASM 2.0; include \"../escape.inc\";",
	}
	for name, src := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	c, err := Read(filepath.Join(root, "outer.qasm"))
	if err != nil || len(c.Ops) != 1 || c.Ops[0].Line != 3 {
		t.Fatal(c, err)
	}
	for _, name := range []string{"cycle.qasm", "escape.qasm"} {
		if _, err := Read(filepath.Join(root, name)); err == nil {
			t.Fatal(name)
		}
	}
}
func TestBenchmarkSyntax(t *testing.T) {
	paths, err := filepath.Glob("../../test/testdata/qasmbench/small/*/*.qasm")
	if err != nil || len(paths) != 43 {
		t.Fatal(err, len(paths))
	}
	// The upstream files below refer to an undeclared q in their readout.
	badReadout := map[string]int{"hhl_n10.qasm": 186801, "vqe_uccsd_n4.qasm": 225, "vqe_uccsd_n6.qasm": 2286, "vqe_uccsd_n8.qasm": 10813}
	for _, p := range paths {
		c, err := Read(p)
		if line, ok := badReadout[filepath.Base(p)]; ok {
			var e *Error
			if !errors.As(err, &e) || !e.Register || e.Line != line {
				t.Errorf("%s expected a register diagnostic at line %d, got %v", p, line, err)
			}
			continue
		}
		if err != nil {
			t.Error(p, err)
			continue
		}
		if len(c.Ops) == 0 || c.N < 2 || c.N > 10 {
			t.Fatal(p, c.N, len(c.Ops))
		}
	}
}
func FuzzParse(f *testing.F) {
	for _, src := range []string{"", sample2, sample3, "OPENQASM 2.0; qreg q[1]; h q;", "OPENQASM 2.0; gate r a { r a; }", "OPENQASM 3; qubit q; reset q;", "\xff\x00"} {
		f.Add(src)
	}
	f.Fuzz(func(t *testing.T, src string) {
		// Exercise statement-level mutations even after damage to a header.
		if len(src) < 65536 && !strings.Contains(src, "OPENQASM") {
			_, _ = Parse("OPENQASM 2.0; qreg q[2]; creg c[2]; " + src)
			_, _ = Parse("OPENQASM 3; qubit[2] q; bit[2] c; " + src)
		}
		c, err := Parse(src)
		if err != nil {
			return
		}
		for _, op := range c.Ops {
			if op.Line < 1 {
				t.Fatal(op)
			}
			for _, i := range op.Q {
				if i < 0 || i >= c.N {
					t.Fatal(op)
				}
			}
			for _, a := range op.Params {
				if math.IsNaN(a) || math.IsInf(a, 0) {
					t.Fatal(op)
				}
			}
		}
	})
}
