package sim

import (
	"fmt"
	"math"
	"slices"

	"github.com/adilalperenciftci/qasmguard/internal/qasm"
)

type Wire struct {
	One       float64
	Entangled float64
	MinPurity float64
	Last      int
}

type branch struct {
	pc     int
	v      []complex128
	bits   []bool
	last   []int
	weight float64
}

const (
	maxBranches = 2048
	maxSpace    = 128 << 20
	maxWork     = 512 << 20
)

func (b *branch) project(o qasm.Op, one bool, prob float64) {
	mask := 1 << o.Q[0]
	norm := complex(1/math.Sqrt(prob), 0)
	for i, z := range b.v {
		if (i&mask != 0) == one {
			b.v[i] = z * norm
		} else {
			b.v[i] = 0
		}
	}
	if o.Name == "reset" {
		if one {
			applyPair(b.v, mask, 0, 0, pair{0, 1, 1, 0})
		}
	} else if o.Bit >= 0 {
		b.bits[o.Bit] = one
	}
	b.last[o.Q[0]] = -1
	b.weight *= prob
}

// Final follows measurement and reset outcomes separately. Mixing the states
// before testing purity would confuse a classical mixture with entanglement.
func Final(c *qasm.Circuit) ([]Wire, error) {
	if c.N > MaxQubits {
		return nil, fmt.Errorf("%d qubits exceed the simulation limit of %d", c.N, MaxQubits)
	}
	for _, op := range c.Ops {
		if op.Opaque {
			return nil, fmt.Errorf("line %d: opaque gate %s has no matrix", op.Line, op.Name)
		}
	}
	size := 1 << c.N
	first := branch{v: make([]complex128, size), bits: make([]bool, c.Bits), last: make([]int, c.N), weight: 1}
	first.v[0] = 1
	result := make([]Wire, c.N)
	for i := range result {
		first.last[i] = -1
		result[i] = Wire{MinPurity: 1, Last: -1}
	}
	// A full terminal readout leaves no unobserved outputs. Skip its branching.
	tail := len(c.Ops)
	seen := make([]bool, c.N)
	for tail > 0 {
		o := c.Ops[tail-1]
		if o.Name == "measure" || o.Name == "reset" {
			seen[o.Q[0]] = true
		} else if o.Name != "barrier" && o.Name != "delay" {
			break
		}
		tail--
	}
	if slices.Contains(seen, false) {
		tail = len(c.Ops)
	}
	pending := []branch{first}
	work, branches := maxWork, 1
	total := 0.0
	for len(pending) > 0 {
		last := len(pending) - 1
		b := pending[last]
		pending[last] = branch{}
		pending = pending[:last]
		for b.pc < tail {
			pc := b.pc
			o := c.Ops[pc]
			b.pc++
			work -= 1 + len(o.Q)
			if o.Gate() || o.Name == "measure" || o.Name == "reset" {
				work -= size
			}
			if work < 0 {
				return nil, fmt.Errorf("simulation work limit at line %d", o.Line)
			}
			switch o.Name {
			case "barrier", "delay", "end":
				continue
			case "if":
				if !o.Cond.Holds(b.bits) {
					b.pc = o.Jump
				}
			case "else":
				b.pc = o.Jump
			case "measure", "reset":
				q := o.Q[0]
				p1, _ := Marginal(b.v, q)
				p1 = max(0, min(1, p1))
				p0 := 1 - p1
				switch {
				case p1 < 1e-14:
					b.project(o, false, p0)
				case p0 < 1e-14:
					b.project(o, true, p1)
				default:
					branches++
					if branches > maxBranches || (len(pending)+2)*size*16 > maxSpace {
						return nil, fmt.Errorf("branch budget exceeded at line %d", o.Line)
					}
					alt := branch{b.pc, slices.Clone(b.v), slices.Clone(b.bits), slices.Clone(b.last), b.weight}
					alt.project(o, true, p1)
					pending = append(pending, alt)
					b.project(o, false, p0)
				}
			default:
				if err := Apply(b.v, o); err != nil {
					return nil, fmt.Errorf("line %d: %w", o.Line, err)
				}
				for _, q := range o.Q {
					b.last[q] = pc
				}
			}
		}
		if norm := Norm(b.v); math.IsNaN(norm) || math.Abs(norm-1) > 1e-8 {
			return nil, fmt.Errorf("state norm drifted to %.10g", norm)
		}
		total += b.weight
		if tail != len(c.Ops) {
			continue
		}
		for q, pc := range b.last {
			if pc < 0 {
				continue
			}
			work -= size
			if work < 0 {
				return nil, fmt.Errorf("marginal work limit")
			}
			p, purity := Marginal(b.v, q)
			r := &result[q]
			r.One += b.weight * p
			if p > 1e-12 {
				r.Last = max(r.Last, pc)
			}
			r.MinPurity = min(purity, r.MinPurity)
			if purity < 1-1e-9 {
				r.Entangled += b.weight
			}
		}
	}
	if math.Abs(total-1) > 1e-8 {
		return nil, fmt.Errorf("incomplete branch probability %.10g", total)
	}
	return result, nil
}
