package compare

import (
	"math"
	"testing"
)

func TestPhaseAlignedTolerance(t *testing.T) {
	for _, n := range []int{2, 8} {
		a := testProgram(t, n, "h q[0]; c=measure q;")
		b := testProgram(t, n, "h q[0]; rz(.000001) q[0]; gphase(1.43); c=measure q;")
		strict := Compare(a, b, Options{Seed: 42})
		if strict.Status != "different" || strict.Tolerance != 1e-8 {
			t.Errorf("strict: %+v", strict)
		}
		loose := Compare(a, b, Options{Seed: 42, Tolerance: 1e-5})
		if (loose.Status != "equivalent" && loose.Status != "probably_equivalent") || loose.Tolerance != 1e-5 || loose.MaxError <= 1e-8 || loose.MaxError > 1e-5 {
			t.Errorf("loose: %+v", loose)
		}
		if n == 2 && math.Abs(loose.MaxError-5e-7) > 1e-12 {
			t.Errorf("wrong column distance %+v", loose)
		}
	}
}
func TestBadTolerance(t *testing.T) {
	c := testProgram(t, 1, "x q;")
	for _, bad := range []float64{1, -1, 1e-16, math.NaN(), math.Inf(1)} {
		if r := Compare(c, c, Options{Tolerance: bad}); r.Status != "uncertain" {
			t.Fatalf("%v: %+v", bad, r)
		}
	}
}
