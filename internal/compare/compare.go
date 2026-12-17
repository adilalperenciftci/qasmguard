// Package compare checks a common input and output wire permutation.
// Terminal measurements constrain that permutation by classical destination.
package compare

import (
	"fmt"
	"math"
	"math/bits"
	"math/cmplx"
	"slices"

	"github.com/adilalperenciftci/qasmguard/internal/qasm"
	"github.com/adilalperenciftci/qasmguard/internal/sim"
)

const (
	exactLimit       = 7
	DefaultTolerance = 1e-8
	maxWork          = 1 << 30
)

type Options struct {
	Tolerance float64
	Mapping   []int
	Seed      uint64
}
type Result struct {
	Tolerance float64 `json:"tolerance,omitempty"`
	MaxError  float64 `json:"max_error,omitempty"`
	Status    string  `json:"status"`
	Method    string  `json:"method"`
	Reason    string  `json:"reason"`
	Mapping   []int   `json:"mapping,omitempty"`
	Columns   int     `json:"columns,omitempty"`
	Trials    int     `json:"trials,omitempty"`
	Seed      uint64  `json:"seed,omitempty"`
	Upper95   float64 `json:"upper_95,omitempty"`
	Change    *Change `json:"change,omitempty"`
}
type Change struct {
	First       int    `json:"first_gate"`
	Last        int    `json:"last_gate"`
	SourceFirst int    `json:"source_first_gate,omitempty"`
	SourceLast  int    `json:"source_last_gate,omitempty"`
	Line        int    `json:"line"`
	EndLine     int    `json:"end_line"`
	File        string `json:"file"`
	Operation   string `json:"operation"`
}
type program struct {
	gates        []qasm.Op
	readout      []int
	measurements []qasm.Op
}

func prepare(c *qasm.Circuit) (program, error) {
	p := program{readout: make([]int, c.N)}
	for i := range p.readout {
		p.readout[i] = -2
	}
	written := make([]bool, c.Bits)
	for _, o := range c.Ops {
		if o.Opaque {
			return p, fmt.Errorf("opaque gate %s at line %d", o.Name, o.Line)
		}
		switch o.Name {
		case "barrier", "delay":
			continue
		case "measure":
			q := o.Q[0]
			if p.readout[q] != -2 || o.Bit >= 0 && written[o.Bit] {
				return p, fmt.Errorf("repeated readout at line %d", o.Line)
			}
			if o.Bit >= 0 {
				written[o.Bit] = true
			}
			p.readout[q] = o.Bit
			p.measurements = append(p.measurements, o)
		default:
			if !o.Gate() {
				return p, fmt.Errorf("cannot compare %s as a unitary at line %d", o.Name, o.Line)
			}
			for _, q := range o.Q {
				if p.readout[q] != -2 {
					return p, fmt.Errorf("gate after readout of wire %d at line %d", q, o.Line)
				}
			}
			p.gates = append(p.gates, o)
		}
	}
	return p, nil
}
func (p program) run(s []complex128) error {
	for _, g := range p.gates {
		if err := sim.Apply(s, g); err != nil {
			return err
		}
	}
	if n := sim.Norm(s); math.IsNaN(n) || math.Abs(n-1) > 1e-8 {
		return fmt.Errorf("state norm drifted to %.10g", n)
	}
	return nil
}
func unknown(reason string) Result {
	return Result{Status: "uncertain", Method: "unresolved", Reason: reason}
}

func ValidTolerance(t float64) bool { return t >= 1e-12 && t <= 1e-3 }
func Compare(a, b *qasm.Circuit, opt Options) Result {
	if opt.Tolerance == 0 {
		opt.Tolerance = DefaultTolerance
	}
	if !ValidTolerance(opt.Tolerance) {
		return unknown("tolerance must be between 1e-12 and 1e-3")
	}
	if a.N != b.N {
		return Result{Status: "different", Method: "interface", Reason: fmt.Sprintf("width changed from %d to %d qubits", a.N, b.N)}
	}
	if a.N > sim.MaxQubits {
		return unknown(fmt.Sprintf("comparison needs %d qubits, limit %d", a.N, sim.MaxQubits))
	}
	if opt.Mapping != nil && !ValidMapping(opt.Mapping, a.N) {
		return unknown("mapping must be a permutation of the source wires")
	}
	x, err := prepare(a)
	if err != nil {
		return dynamic(a, b, "source: "+err.Error())
	}
	y, err := prepare(b)
	if err != nil {
		return dynamic(a, b, "compiled: "+err.Error())
	}
	n := a.N
	allowed := make([][]bool, n)
	for i := range allowed {
		allowed[i] = make([]bool, n)
		for j := range allowed[i] {
			allowed[i][j] = x.readout[i] == y.readout[j] && (opt.Mapping == nil || opt.Mapping[i] == j)
		}
	}
	source, dest := slices.Clone(x.readout), slices.Clone(y.readout)
	if opt.Mapping == nil {
		slices.Sort(source)
		slices.Sort(dest)
	} else {
		for i, j := range opt.Mapping {
			dest[i] = y.readout[j]
		}
	}
	if !slices.Equal(source, dest) {
		var op qasm.Op
		if len(y.measurements) > 0 {
			op = y.measurements[0]
		} else if len(y.gates) > 0 {
			op = y.gates[len(y.gates)-1]
		}
		return Result{Status: "different", Method: "interface", Reason: "terminal measurement destinations changed", Change: &Change{Line: max(1, op.Line), EndLine: max(1, op.Line), File: op.File, Operation: "terminal readout"}}
	}
	if n <= exactLimit {
		return exact(x, y, allowed, opt.Tolerance)
	}
	res := sampled(x, y, allowed, opt)
	res.Tolerance = opt.Tolerance
	return res
}
func ValidMapping(m []int, n int) bool {
	if len(m) != n {
		return false
	}
	used := make([]bool, n)
	for _, i := range m {
		if i < 0 || i >= n || used[i] {
			return false
		}
		used[i] = true
	}
	return true
}
func indices(m []int) []int {
	out := make([]int, 1<<len(m))
	for i := 1; i < len(out); i++ {
		k := bits.TrailingZeros(uint(i))
		out[i] = out[i&(i-1)] | 1<<m[k]
	}
	return out
}

// Try the most constrained source wire first. Prefer the diagonal when
// several destinations are possible. A false return means the search stopped.
func mappings(allowed [][]bool, visit func([]int) bool) bool {
	n := len(allowed)
	order, m, counts := make([]int, n), make([]int, n), make([]int, n)
	for i := range order {
		order[i] = i
		for _, yes := range allowed[i] {
			if yes {
				counts[i]++
			}
		}
	}
	slices.SortStableFunc(order, func(a, b int) int { return counts[a] - counts[b] })
	nodes := 0
	var walk func(int, int) bool
	walk = func(k, mask int) bool {
		nodes++
		if nodes > 100000 {
			return false
		}
		if k == n {
			return visit(m)
		}
		i := order[k]
		for t := 0; t < n; t++ {
			j := (i + t) % n
			if !allowed[i][j] || mask&(1<<j) != 0 {
				continue
			}
			m[i] = j
			if !walk(k+1, mask|1<<j) {
				return false
			}
		}
		return true
	}
	return walk(0, 0)
}

func unitary(p program, d int) ([]complex128, error) {
	u := make([]complex128, d*d)
	for col := 0; col < d; col++ {
		v := u[col*d : (col+1)*d]
		v[col] = 1
		if err := p.run(v); err != nil {
			return nil, err
		}
	}
	return u, nil
}
func exact(a, b program, allowed [][]bool, tol float64) Result {
	d := 1 << len(allowed)
	if int64(d*d)*int64(len(a.gates)+len(b.gates)+2) > maxWork {
		return unknown("full unitary work limit exceeded")
	}
	u, err := unitary(a, d)
	if err != nil {
		return unknown(err.Error())
	}
	v, err := unitary(b, d)
	if err != nil {
		return unknown(err.Error())
	}
	r := Result{Status: "different", Method: "full unitary", Columns: d, Reason: "No wire mapping matches all columns up to global phase", Tolerance: tol, MaxError: math.Inf(1)}
	var hint []int
	best := -1
	complete := mappings(allowed, func(m []int) bool {
		order := indices(m)
		// The trace inner product selects the phase that minimizes total
		// squared error. Check the worst column with that same phase.
		var dot complex128
		for j, col := range order {
			for i, row := range order {
				dot += cmplx.Conj(u[j*d+i]) * v[col*d+row]
			}
		}
		g := complex(1, 0)
		if cmplx.Abs(dot) > 1e-14 {
			g = dot / complex(cmplx.Abs(dot), 0)
		}
		worst := 0.0
		for j, col := range order {
			sum := 0.0
			for i, row := range order {
				z := g*u[j*d+i] - v[col*d+row]
				sum += real(z)*real(z) + imag(z)*imag(z)
			}
			worst = max(worst, math.Sqrt(sum))
		}
		if worst <= tol {
			r.Status = "equivalent"
			r.Reason = "All columns agree up to one global phase"
			r.Mapping = slices.Clone(m)
			r.MaxError = worst
			return false
		}
		score := prefix(a.gates, b.gates, m, 256)
		if worst < r.MaxError-1e-12 || math.Abs(worst-r.MaxError) <= 1e-12 && score > best {
			best = score
			hint = slices.Clone(m)
		}
		r.MaxError = min(worst, r.MaxError)
		return true
	})
	if r.Status == "different" {
		if !complete || hint == nil && d > 1 {
			return unknown("wire search incomplete")
		}
		r.Change = localize(a, b, hint)
	}
	return r
}
func same(x, y qasm.Op, m []int) bool {
	if x.Name == "U" && x.Controls != 0 && x.Modern != y.Modern {
		return false
	}
	if x.Name != y.Name || x.Inverse != y.Inverse || x.Controls != y.Controls || x.Negative != y.Negative || len(x.Q) != len(y.Q) || !slices.Equal(x.Params, y.Params) {
		return false
	}
	for i, q := range x.Q {
		if m != nil {
			q = m[q]
		}
		if q != y.Q[i] {
			return false
		}
	}
	return true
}
func prefix(a, b []qasm.Op, m []int, bound int) int {
	i := 0
	for i < min(len(a), len(b), bound) && same(a[i], b[i], m) {
		i++
	}
	return i
}
func localize(a, b program, m []int) *Change {
	x, y := a.gates, b.gates
	startA, start := matchingEnd(x, y, m, false)
	trimA, trimB := matchingEnd(x[startA:], y[start:], m, true)
	endA, endB := len(x)-trimA, len(y)-trimB
	if endA == startA && endB == start {
		startA, start, endA, endB = 0, 0, len(x), len(y)
	}
	change := &Change{Line: 1, EndLine: 1}
	if endA > startA {
		change.SourceFirst = startA + 1
		change.SourceLast = endA
	}
	if endB > start {
		first, last := y[start], y[endB-1]
		change.First = start + 1
		change.Last = endB
		change.Line = first.Line
		change.EndLine = first.Line
		change.File = first.File
		if first.File == last.File {
			change.EndLine = max(first.Line, last.Line)
		}
		change.Operation = first.String()
	} else {
		change.Operation = "source gates removed"
		if len(y) > 0 {
			i := min(start, len(y)-1)
			g := y[i]
			change.First = i + 1
			change.Last = i + 1
			change.File = g.File
			change.Line = g.Line
			change.EndLine = g.Line
		}
	}
	return change
}
