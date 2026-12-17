package sim

import (
	"github.com/adilalperenciftci/qasmguard/internal/qasm"
	"math/cmplx"
	"testing"
)

func TestControlledGlobalPhase(t *testing.T) {
	for _, tc := range []struct {
		src  string
		want complex128
	}{
		{"ctrl @ U(pi,0,pi) q[0],q[1];", 1i},
		{"ctrl @ u3(pi,0,pi) q[0],q[1];", -1i},
		{"gate flip b { U(pi,0,pi) b; gphase(-pi/2); } ctrl @ flip q[0],q[1];", 1},
		{"inv @ ctrl @ U(pi,0,pi) q[0],q[1];", -1i},
	} {
		v := run(t, 2, tc.src, 1)
		if cmplx.Abs(v[3]-tc.want) > 1e-12 {
			t.Errorf("%s got %v, want %v", tc.src, v[3], tc.want)
		}
	}
}
func TestOpaqueNamesDoNotBecomeBranchMarkers(t *testing.T) {
	c, err := qasm.Parse("OPENQASM 2.0; opaque end a; qreg q[1]; end q;")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Final(c); err == nil {
		t.Fatal("opaque action ignored")
	}
}

func TestCU3HasZeroExtraControlPhase(t *testing.T) {
	for i := 0; i < 4; i++ {
		a := run(t, 2, "cu3(.7,.9,.4) q[0],q[1];", i)
		b := run(t, 2, "cu(.7,.9,.4,0) q[0],q[1];", i)
		for j := range a {
			if cmplx.Abs(a[j]-b[j]) > 1e-12 {
				t.Fatalf("input %d: %v vs %v", i, a, b)
			}
		}
	}
}
