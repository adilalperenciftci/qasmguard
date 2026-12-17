package sim

import (
	"fmt"
	"math"
	"math/cmplx"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/adilalperenciftci/qasmguard/internal/qasm"
)

func circuit(t *testing.T, n int, body string) *qasm.Circuit {
	t.Helper()
	c, err := qasm.Parse(fmt.Sprintf("OPENQASM 3.0; qubit[%d] q; bit[%d] c; ", n, n) + body)
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func run(t *testing.T, n int, body string, init int) []complex128 {
	t.Helper()
	c := circuit(t, n, body)
	s := make([]complex128, 1<<n)
	s[init] = 1
	for _, op := range c.Ops {
		if err := Apply(s, op); err != nil {
			t.Fatal(err)
		}
		if math.Abs(Norm(s)-1) > 1e-10 {
			t.Fatalf("norm after %v: %g", op, Norm(s))
		}
	}
	return s
}
func TestBellGHZ(t *testing.T) {
	for _, n := range []int{2, 3, 20} {
		body := "h q[0];"
		for i := 1; i < n; i++ {
			body += fmt.Sprintf("cx q[0],q[%d];", i)
		}
		s := run(t, n, body, 0)
		if cmplx.Abs(s[0]-1/math.Sqrt2) > 1e-12 || cmplx.Abs(s[len(s)-1]-1/math.Sqrt2) > 1e-12 {
			t.Fatal(n)
		}
		p, purity := Marginal(s, n-1)
		if math.Abs(p-.5) > 1e-12 || math.Abs(purity-.5) > 1e-12 {
			t.Fatal(n, p, purity)
		}
	}
}
func TestQFTAllColumns(t *testing.T) {
	const body = "h q[2]; cp(pi/2) q[1],q[2]; cp(pi/4) q[0],q[2]; h q[1]; cp(pi/2) q[0],q[1]; h q[0]; swap q[0],q[2];"
	for x := 0; x < 8; x++ {
		for y, v := range run(t, 3, body, x) {
			want := cmplx.Rect(1/math.Sqrt(8), math.Pi*float64(x*y)/4)
			if cmplx.Abs(v-want) > 1e-12 {
				t.Fatal(x, y, v, want)
			}
		}
	}
}
func TestGroverMarked11(t *testing.T) {
	s := run(t, 2, "h q; cz q[0],q[1]; h q; x q; cz q[0],q[1]; x q; h q;", 0)
	if cmplx.Abs(s[3]+1) > 1e-12 {
		t.Fatal(s)
	}
}
func TestBasisPhases(t *testing.T) {
	for _, tc := range []struct {
		op       string
		from, to int
		phase    complex128
	}{
		{"y q[0];", 0, 1, 1i}, {"negctrl @ x q[2],q[0];", 0, 1, 1}, {"ctrl @ gphase(pi/2) q[2];", 4, 4, 1i},
		{"ccx q[0],q[1],q[2];", 3, 7, 1}, {"rccx q[0],q[1],q[2];", 3, 7, 1i},
		{"rccx q[0],q[1],q[2];", 5, 5, -1}, {"cswap q[0],q[1],q[2];", 3, 5, 1},
		{"rc3x q[0],q[1],q[2],q[3];", 3, 3, 1i}, {"rc3x q[0],q[1],q[2],q[3];", 7, 15, -1},
		{"cu(pi,0,0,pi/2) q[1],q[0];", 2, 3, 1i}, {"rzx(pi) q[0],q[1];", 1, 3, 1i},
		{"rxx(pi) q[0],q[1];", 0, 3, -1i}, {"ryy(pi) q[0],q[1];", 0, 3, 1i},
		{"rzz(pi) q[0],q[1];", 0, 0, -1i}, {"cry(pi) q[1],q[0];", 0, 0, 1},
		{"gphase(pi/2);", 0, 0, 1i}, {"ctrl @ inv @ sx q[0],q[1]; csx q[0],q[1];", 1, 1, 1},
	} {
		s := run(t, 4, tc.op, tc.from)
		if cmplx.Abs(s[tc.to]-tc.phase) > 1e-12 {
			t.Error(tc, s)
		}
	}
}
func TestGateAndAdjointOnComplexState(t *testing.T) {
	rng := rand.New(rand.NewPCG(555, 888))
	v := make([]complex128, 32)
	for i := range v {
		v[i] = complex(rng.NormFloat64(), rng.NormFloat64())
	}
	n := complex(math.Sqrt(Norm(v)), 0)
	for i := range v {
		v[i] /= n
	}
	examples := []string{"x", "y", "z", "h", "s", "sdg", "t", "tdg", "sx", "sxdg", "rx(.31)", "ry(-.71)", "rz(1.9)", "phase(.4)", "r(2,1)", "u1(2)", "u2(1,2)", "U(1,2,3)", "u3(3,2,1)", "id"}
	multi := []string{"cx", "cy", "cz", "ch", "crx(1)", "cry(2)", "crz(3)", "cu(1,2,3,4)", "cu3(.3,.7,.9)", "cu1(.4)", "rxx(.21)", "ryy(.2)", "rzz(.68)", "rzx(.4)", "swap", "iswap", "ecr", "csx"}
	var all []string
	for _, op := range examples {
		all = append(all, op+" q[2];")
	}
	for _, op := range multi {
		all = append(all, op+" q[3],q[1];")
	}
	all = append(all, "ccx q[0],q[1],q[4];", "rccx q[1],q[3],q[2];", "cswap q[3],q[4],q[0];", "rc3x q[0],q[1],q[2],q[3];", "c3sqrtx q[0],q[1],q[2],q[3];", "c4x q[0],q[1],q[2],q[3],q[4];")
	for _, op := range all {
		s := slices.Clone(v)
		for _, o := range circuit(t, 5, op+"inv @ "+op).Ops {
			if err := Apply(s, o); err != nil {
				t.Fatal(err)
			}
			if math.Abs(Norm(s)-1) > 1e-12 {
				t.Fatal(op, "norm")
			}
		}
		for i, z := range s {
			if cmplx.Abs(z-v[i]) > 1e-12 {
				t.Fatal(op, i, z, v[i])
			}
		}
	}
}
