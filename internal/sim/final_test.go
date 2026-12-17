package sim

import (
	"math"
	"testing"
)

func TestFinalUsesBranches(t *testing.T) {
	for _, tc := range []struct {
		body     string
		q        int
		one, ent float64
	}{
		{"h q[0]; cx q[0],q[1];", 1, .5, 1},
		{"h q[0]; cx q[0],q[1]; cx q[0],q[1];", 1, 0, 0},
		{"h q[0]; cx q[0],q[1]; c[0]=measure q[0];", 1, .5, 0},
		{"h q[0]; cx q[0],q[1]; reset q[0];", 1, .5, 0},
		{"h q[0]; cx q[0],q[1]; c[0] = measure q[0]; if (c[0]) x q[1];", 1, 0, 0},
		{"h q[0]; c[0] = measure q[0]; if(c[0]==1) {x q[1];} else {h q[1];}", 1, .75, 0},
		{"h q[0]; c[0] = measure q[0]; if(c[0]) {h q[1]; cx q[1],q[2];}", 1, .25, .5},
		{"x q[1]; c[0]=measure q[1]; reset q[1]; if(c[0]) {c[0]=measure q[2];x q[1];}", 1, 1, 0},
		{"x q[0]; c[0]=measure q[0];", 0, 0, 0},
		{"x q[0]; c[0]=measure q[0]; h q[0];", 0, .5, 0},
		{"x q[0]; reset q[0];", 0, 0, 0},
		{"h q[1];", 1, .5, 0},
	} {
		got, err := Final(circuit(t, 3, tc.body))
		if err != nil {
			t.Fatal(err)
		}
		r := got[tc.q]
		if math.Abs(r.One-tc.one) > 1e-10 || math.Abs(r.Entangled-tc.ent) > 1e-10 {
			t.Errorf("%s got %+v", tc.body, r)
		}
	}
}
func TestUnresolvedStates(t *testing.T) {
	for _, c := range []struct {
		n   int
		src string
	}{{21, "h q;"}, {1, "opaque box a; box q;"}} {
		if _, err := Final(circuit(t, c.n, c.src)); err == nil {
			t.Error(c)
		}
	}
}
func TestTerminalReadoutAvoidsExponentialBranches(t *testing.T) {
	w, err := Final(circuit(t, 20, "h q; c=measure q;"))
	if err != nil || len(w) != 20 {
		t.Fatal(err)
	}
	for _, v := range w {
		if v.One != 0 || v.Entangled != 0 {
			t.Fatal(v)
		}
	}
}
