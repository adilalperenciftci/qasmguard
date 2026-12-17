package compare

import (
	"fmt"
	"math"
	"math/bits"
	"math/cmplx"
	"math/rand/v2"
	"slices"

	"github.com/adilalperenciftci/qasmguard/internal/sim"
)

func randomState(rng *rand.Rand, v []complex128) {
	for i := range v {
		v[i] = complex(rng.NormFloat64(), rng.NormFloat64())
	}
	normalize(v)
}
func normalize(v []complex128) {
	n := complex(math.Sqrt(sim.Norm(v)), 0)
	for i := range v {
		v[i] /= n
	}
}

// Permutation-invariant inputs commute with every relabeling. The output
// marginals can therefore rule out candidate wire pairs before random trials.
func constrain(a, b program, allowed [][]bool, x, y []complex128) error {
	n := len(allowed)
	rng := rand.New(rand.NewPCG(9, 13))
	w := make([]complex128, n+1)
	for i := range w {
		w[i] = complex(rng.NormFloat64(), rng.NormFloat64())
	}
	for i := range x {
		x[i] = w[bits.OnesCount(uint(i))]
	}
	normalize(x)
	copy(y, x)
	if err := a.run(x); err != nil {
		return err
	}
	if err := b.run(y); err != nil {
		return err
	}
	p, l := make([]float64, n), make([]float64, n)
	for i := range p {
		p[i], l[i] = sim.Marginal(y, i)
	}
	for i := range allowed {
		prob, purity := sim.Marginal(x, i)
		for j := range allowed[i] {
			if math.Abs(p[j]-prob) > 1e-6 || math.Abs(l[j]-purity) > 1e-6 {
				allowed[i][j] = false
			}
		}
	}
	return nil
}
func positional(a, b program, allowed [][]bool) []int {
	if len(a.gates) != len(b.gates) {
		return nil
	}
	n := len(allowed)
	m := make([]int, n)
	used := make([]bool, n)
	for i := range m {
		m[i] = -1
	}
	for k, g := range a.gates {
		other := b.gates[k]
		if len(g.Q) != len(other.Q) {
			return nil
		}
		for l, i := range g.Q {
			j := other.Q[l]
			if !allowed[i][j] || m[i] >= 0 && m[i] != j || m[i] < 0 && used[j] {
				return nil
			}
			m[i] = j
			used[j] = true
		}
	}
	for i := range m {
		if m[i] != -1 {
			continue
		}
		for j := range m {
			if !used[j] && allowed[i][j] {
				m[i] = j
				used[j] = true
				break
			}
		}
		if m[i] < 0 {
			return nil
		}
	}
	return m
}

func trial(a, b program, order []int, rng *rand.Rand, x, y []complex128, phase *complex128) (bool, error) {
	randomState(rng, x)
	for i, j := range order {
		y[j] = x[i]
	}
	if err := a.run(x); err != nil {
		return false, err
	}
	if err := b.run(y); err != nil {
		return false, err
	}
	if *phase == 0 {
		var dot complex128
		for i, j := range order {
			dot += cmplx.Conj(x[i]) * y[j]
		}
		if cmplx.Abs(dot) < .5 {
			return false, nil
		}
		*phase = dot / complex(cmplx.Abs(dot), 0)
	}
	var distance float64
	for i, j := range order {
		z := x[i]*(*phase) - y[j]
		distance += real(z)*real(z) + imag(z)*imag(z)
	}
	return distance <= tolerance*tolerance, nil
}

func sampled(a, b program, allowed [][]bool, opt Options) Result {
	const trials = 16
	n := len(allowed)
	d := 1 << n
	cost := int64(d) * int64(len(a.gates)+len(b.gates)+2)
	remaining := int64(maxWork) / cost
	if remaining < 1 {
		return unknown("random comparison work limit exceeded")
	}
	x, y := make([]complex128, d), make([]complex128, d)
	var selected, hint []int
	var err error
	tried := 0
	propose := func(m []int) bool {
		if remaining <= 0 || tried >= 64 {
			return false
		}
		tried++
		remaining--
		if hint == nil {
			hint = slices.Clone(m)
		}
		// A fixed pilot vector selects a map. The reported trials use fresh draws.
		var phase complex128
		var ok bool
		ok, err = trial(a, b, indices(m), rand.New(rand.NewPCG(5, 7)), x, y, &phase)
		if ok {
			selected = slices.Clone(m)
		}
		return err == nil && !ok
	}
	candidate := positional(a, b, allowed)
	if candidate != nil {
		propose(candidate)
	}
	if err != nil {
		return unknown(err.Error())
	}
	if selected == nil {
		remaining--
		if remaining < 0 {
			return unknown("wire search work limit exceeded")
		}
		if err := constrain(a, b, allowed, x, y); err != nil {
			return unknown(err.Error())
		}
		complete := mappings(allowed, func(m []int) bool {
			if slices.Equal(m, candidate) {
				return true
			}
			return propose(m)
		})
		if err != nil {
			return unknown(err.Error())
		}
		if selected == nil {
			if !complete {
				return unknown("wire search limit exceeded, supply --map")
			}
			return Result{Status: "different", Method: "state witnesses", Reason: "no allowed mapping passed the state comparisons", Change: localize(a, b, hint)}
		}
	}
	draws := min(trials, int(remaining))
	if draws < 4 {
		return unknown("too few independent trials within the work limit")
	}
	seed := opt.Seed
	if seed == 0 {
		seed = rand.Uint64() | 1
	}
	rng := rand.New(rand.NewPCG(seed, 0xa0761d6478bd642f))
	order := indices(selected)
	var phase complex128
	for i := 0; i < draws; i++ {
		ok, err := trial(a, b, order, rng, x, y, &phase)
		if err != nil {
			return unknown(err.Error())
		}
		if !ok {
			return unknown(fmt.Sprintf("selected mapping failed independent trial %d, seed %d", i+1, seed))
		}
	}
	return Result{Status: "probably_equivalent", Method: "random states", Reason: "all independent inputs agree up to one global phase",
		Trials: draws, Seed: seed, Mapping: selected, Upper95: 1 - math.Pow(.05, 1/float64(draws))}
}
