package compare

import (
	"fmt"
	"math"
	"math/bits"
	"math/cmplx"

	"github.com/adilalperenciftci/qasmguard/internal/qasm"
	"github.com/adilalperenciftci/qasmguard/internal/sim"
)

// Permuting the wires leaves each probe unchanged. A difference in the final
// distribution of named output bits therefore rules out every permutation.
func dynamic(a, b *qasm.Circuit, reason string) Result {
	if a.Bits == 0 || a.Bits != b.Bits || a.N > 10 || a.Bits > 64 {
		return unknown(reason)
	}
	for _, p := range []*qasm.Circuit{a, b} {
		measured := false
		for _, o := range p.Ops {
			if o.Opaque {
				return unknown(reason)
			}
			if o.Name == "measure" && o.Bit >= 0 {
				measured = true
			}
		}
		if !measured {
			return unknown(reason)
		}
	}
	dim := 1 << a.N
	for j, name := range []string{"all-zero", "all-one", "all-plus", "symmetric complex"} {
		v := make([]complex128, dim)
		switch j {
		case 0:
			v[0] = 1
		case 1:
			v[dim-1] = 1
		case 2:
			for i := range v {
				v[i] = 1
			}
			normalize(v)
		case 3:
			for i := range v {
				k := float64(bits.OnesCount(uint(i)))
				v[i] = cmplx.Rect(1+k, .71*k*k)
			}
			normalize(v)
		}
		x, err := sim.Distribution(a, v)
		if err != nil {
			return unknown(reason + "; " + err.Error())
		}
		y, err := sim.Distribution(b, v)
		if err != nil {
			return unknown(reason + "; " + err.Error())
		}
		// Include words that occur only in the second circuit.
		for word := range y {
			if _, ok := x[word]; !ok {
				x[word] = 0
			}
		}
		maxGap, key := 0.0, ""
		for word, p := range x {
			delta := math.Abs(p - y[word])
			if delta > maxGap || delta == maxGap && word < key {
				maxGap = delta
				key = word
			}
		}
		if maxGap > 1e-7 {
			detail := fmt.Sprintf("On the %s input, the probability of %s changed from %.8g to %.8g", name, key, x[key], y[key])
			return Result{Status: "different", Method: "classical output witness", Reason: detail, Change: dynamicLocation(a, b)}
		}
	}
	return unknown(reason + ". Four matching readout distributions do not establish equivalence")
}

// Keep branch markers when locating changes. Two equal-looking gates may
// execute on different branches.
func dynamicLocation(a, b *qasm.Circuit) *Change {
	eq := func(g, o qasm.Op) bool {
		return same(g, o, nil) && g.Bit == o.Bit && (g.Cond == o.Cond || g.Cond != nil && o.Cond != nil && *g.Cond == *o.Cond)
	}
	gates := func(ops []qasm.Op) int {
		n := 0
		for _, o := range ops {
			if o.Gate() {
				n++
			}
		}
		return n
	}
	i, x, y := 0, len(a.Ops), len(b.Ops)
	for i < min(x, y) && eq(a.Ops[i], b.Ops[i]) {
		i++
	}
	for i < min(x, y) && eq(a.Ops[x-1], b.Ops[y-1]) {
		x--
		y--
	}
	if i >= y {
		if i < len(b.Ops) {
			o := b.Ops[i]
			return &Change{Line: o.Line, EndLine: o.Line, File: o.File, Operation: "removed operations"}
		}
		return nil
	}
	first, last := b.Ops[i], b.Ops[y-1]
	ch := &Change{Line: first.Line, EndLine: first.Line, File: first.File, Operation: first.String()}
	if first.File == last.File {
		ch.EndLine = max(first.Line, last.Line)
	}
	if n := gates(b.Ops[i:y]); n > 0 && first.Gate() {
		ch.First = gates(b.Ops[:i]) + 1
		ch.Last = ch.First + n - 1
	}
	if n := gates(a.Ops[i:x]); n > 0 {
		ch.SourceFirst = gates(a.Ops[:i]) + 1
		ch.SourceLast = ch.SourceFirst + n - 1
	}
	return ch
}
