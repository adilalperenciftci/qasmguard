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
}

// Final follows measurement and reset outcomes separately. Mixing the states
// before testing purity would confuse a classical mixture with entanglement.
func Final(c *qasm.Circuit) ([]Wire, error) {
	return evolve(c, nil, nil)
}

// Distribution sums the probabilities of final classical words. The leftmost
// character is the most significant bit. Equal histograms alone prove nothing
// about the action on unobserved wires.
func Distribution(c *qasm.Circuit, input []complex128) (map[string]float64, error) {
	if c.N > 10 || c.Bits > 64 {
		return nil, fmt.Errorf("readout witnesses require at most 10 qubits and 64 bits")
	}
	hist := map[string]float64{}
	if _, err := evolve(c, input, hist); err != nil {
		return nil, err
	}
	return hist, nil
}

func evolve(c *qasm.Circuit, input []complex128, hist map[string]float64) ([]Wire, error) {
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
	if input != nil {
		if len(input) != size || math.Abs(Norm(input)-1) > 1e-8 {
			return nil, fmt.Errorf("invalid initial state")
		}
		copy(first.v, input)
	}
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
	if hist != nil || slices.Contains(seen, false) {
		tail = len(c.Ops)
	}
	pending := []branch{first}
	work, branches := maxWork, 1
	if hist != nil {
		work = 32 << 20
	}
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
				// Sum both subspaces. Subtracting from one can turn roundoff
				// on a deterministic outcome into an empty second branch.
				p0, p1, _ := reduced(b.v, q)
				norm := p0 + p1
				if math.IsNaN(norm) || math.Abs(norm-1) > 1e-8 {
					return nil, fmt.Errorf("state norm drifted to %.10g before line %d", norm, o.Line)
				}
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
					alt.weight *= p1 / norm
					b.weight *= p0 / norm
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
		if hist != nil {
			word := make([]byte, len(b.bits))
			for i, set := range b.bits {
				z := byte('0')
				if set {
					z = '1'
				}
				word[len(word)-1-i] = z
			}
			hist[string(word)] += b.weight
			continue
		}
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
