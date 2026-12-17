package audit

import (
	"fmt"
	"math/cmplx"

	"github.com/adilalperenciftci/qasmguard/internal/qasm"
	"github.com/adilalperenciftci/qasmguard/internal/sim"
)

const identityWindow = 12

// identity checks every column on a support of at most two wires. A single
// phase must fit the whole operation, including superposition inputs.
func identity(seq []qasm.Op) bool {
	var wires [2]int
	var local [identityWindow]qasm.Op
	var targets [identityWindow][2]int
	n := 0
	for i, o := range seq {
		local[i] = o
		for j, q := range o.Q {
			k := 0
			for k < n && wires[k] != q {
				k++
			}
			if k == n {
				if n == 2 {
					return false
				}
				wires[n] = q
				n++
			}
			targets[i][j] = k
		}
		local[i].Q = targets[i][:len(o.Q)]
	}
	d := 1 << n
	var phase complex128
	for col := 0; col < d; col++ {
		var s [4]complex128
		s[col] = 1
		for _, o := range local[:len(seq)] {
			if sim.Apply(s[:d], o) != nil {
				return false
			}
		}
		if col == 0 {
			phase = s[0]
			if cmplx.Abs(phase) < 1-1e-10 {
				return false
			}
		}
		for i, z := range s[:d] {
			if i == col {
				z -= phase
			}
			if cmplx.Abs(z) > 1e-10 {
				return false
			}
		}
	}
	return true
}
func redundant(r *Report, c *qasm.Circuit) {
	prev := make([]int, c.N)
	start, fence := 0, 0
	found := 0
	for i, o := range c.Ops {
		if !o.Gate() || o.Opaque || len(o.Q) == 0 || len(o.Q) > 2 || o.Name == "id" || o.Name == "u0" {
			start = i + 1
			fence = start
			continue
		}
		match := -1
		// In addition to contiguous windows, consider pairs separated only by
		// gates on unrelated wires, including register-wide broadcasts.
		prior := prev[o.Q[0]] - 1
		for _, q := range o.Q {
			if prev[q]-1 != prior {
				prior = -1
			}
			prev[q] = i + 1
		}
		if prior >= fence && prior < i-1 {
			old := c.Ops[prior]
			shared := len(old.Q) == len(o.Q)
			for _, q := range old.Q {
				shared = shared && prev[q] == i+1
			}
			if shared && identity([]qasm.Op{old, o}) {
				match = prior
			}
		}
		for j := i - 1; match < 0 && j >= max(start, i-identityWindow+1); j-- {
			if identity(c.Ops[j : i+1]) {
				match = j
			}
		}
		if match < 0 {
			continue
		}
		found++
		if found <= 20 {
			first := c.Ops[match]
			end := o.Line
			if first.File != o.File {
				end = 0
			}
			r.add("RED001", "high", first.Position, end, fmt.Sprintf("Gates %d through %d contain a canceling sequence on at most two wires.", match+1, i+1))
		}
		// Keep unrelated pairs eligible while suppressing overlapping windows.
		for _, q := range o.Q {
			prev[q] = 0
		}
		start = i + 1
	}
	if found > 20 {
		r.Skipped = append(r.Skipped, fmt.Sprintf("RED001 shows 20 of %d canceling sequences", found))
	}
}
