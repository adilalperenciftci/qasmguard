package compare

import (
	"math/cmplx"

	"github.com/adilalperenciftci/qasmguard/internal/qasm"
)

// For localization only, recognize a single gate rewritten as up to six
// operations on at most four wires. The verdict never uses this shortcut.
func sameBlock(a, b []qasm.Op, m []int) bool {
	wires := map[int]int{}
	compact := func(ops []qasm.Op, rename []int) (program, bool) {
		var p program
		for _, o := range ops {
			if len(o.Q) > 4 {
				return p, false
			}
			q := make([]int, len(o.Q))
			for i, k := range o.Q {
				if rename != nil {
					k = rename[k]
				}
				if _, ok := wires[k]; !ok {
					wires[k] = len(wires)
				}
				if len(wires) > 4 {
					return p, false
				}
				q[i] = wires[k]
			}
			o.Q = q
			p.gates = append(p.gates, o)
		}
		return p, true
	}
	x, ok := compact(a, m)
	if !ok {
		return false
	}
	y, ok := compact(b, nil)
	if !ok {
		return false
	}
	d := 1 << len(wires)
	u, err := unitary(x, d)
	if err != nil {
		return false
	}
	v, err := unitary(y, d)
	if err != nil {
		return false
	}
	var dot complex128
	for i, z := range u {
		dot += cmplx.Conj(z) * v[i]
	}
	if cmplx.Abs(dot) < .5 {
		return false
	}
	g := dot / complex(cmplx.Abs(dot), 0)
	for i, z := range u {
		if cmplx.Abs(g*z-v[i]) > 1e-13 {
			return false
		}
	}
	return true
}

func matchingEnd(x, y []qasm.Op, m []int, back bool) (int, int) {
	slice := func(a []qasm.Op, start, n int) []qasm.Op {
		if back {
			start = len(a) - start - n
		}
		return a[start : start+n]
	}
	i, j, budget := 0, 0, 128
	for i < len(x) && j < len(y) {
		a, b := slice(x, i, 1), slice(y, j, 1)
		if same(a[0], b[0], m) {
			i++
			j++
			continue
		}
		matched := false
		for k := 1; k <= 6 && budget > 0; k++ {
			budget--
			if j+k <= len(y) && sameBlock(a, slice(y, j, k), m) {
				i++
				j += k
				matched = true
				break
			}
			if k > 1 && i+k <= len(x) && sameBlock(slice(x, i, k), b, m) {
				i += k
				j++
				matched = true
				break
			}
		}
		if !matched {
			break
		}
	}
	return i, j
}
