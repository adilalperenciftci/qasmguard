package qasm

import "testing"

func TestMeasureInitializerAndBoolean(t *testing.T) {
	c, err := Parse("OPENQASM 3.0; qubit[2] q; h q; bit[2] b = measure q; if(b[1] == true) reset q[0]; if (b[0] != false) x q[0];")
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Ops) != 10 || c.Ops[3].Name != "measure" || c.Ops[3].Bit != 1 {
		t.Fatal(c.Ops)
	}
	if !c.Ops[4].Cond.Holds([]bool{false, true}) || c.Ops[7].Cond.Holds([]bool{false, true}) {
		t.Error("boolean condition")
	}
}
func TestModernClassicalLiterals(t *testing.T) {
	c, err := Parse("OPENQASM 3; bit[4] b; qubit q; if (b==0b1010) x q; if (b==0xA) h q;")
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{0, 3} {
		if !c.Ops[i].Cond.Holds([]bool{false, true, false, true}) {
			t.Error(i)
		}
	}
}
func TestNestedModifiersUseCallerControls(t *testing.T) {
	c, err := Parse("OPENQASM 3; gate pair a,b { inv @ ry(pi/7) b; negctrl @ x a,b; } qubit[3] q; inv @ ctrl @ pair q[0],q[1],q[2];")
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Ops) != 2 || c.Ops[0].Controls != 2 || c.Ops[0].Negative != 2 || !c.Ops[0].Inverse || c.Ops[1].Controls != 1 || c.Ops[1].Inverse {
		t.Fatal(c.Ops)
	}
}
