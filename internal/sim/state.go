// Package sim implements an ideal, little-endian state vector.
package sim

import (
	"fmt"
	"math"
	"math/cmplx"

	"github.com/adilalperenciftci/qasmguard/internal/qasm"
)

const MaxQubits = 20

func squared(z complex128) float64 { return real(z)*real(z) + imag(z)*imag(z) }
func Norm(v []complex128) float64 {
	var sum float64
	for _, z := range v {
		sum += squared(z)
	}
	return sum
}

// Marginal returns Pr(1) and Tr(rho^2) after tracing out every other wire.
func Marginal(v []complex128, q int) (float64, float64) {
	p0, p1, cross := reduced(v, q)
	return p1, p0*p0 + p1*p1 + 2*squared(cross)
}
func reduced(v []complex128, q int) (float64, float64, complex128) {
	mask := 1 << q
	var p0, p1 float64
	var cross complex128
	for base := 0; base < len(v); base += mask * 2 {
		for i := base; i < base+mask; i++ {
			a, b := v[i], v[i+mask]
			p0 += squared(a)
			p1 += squared(b)
			cross += a * cmplx.Conj(b)
		}
	}
	return p0, p1, cross
}

type pair [4]complex128

func (m pair) adjoint() pair {
	return pair{cmplx.Conj(m[0]), cmplx.Conj(m[2]), cmplx.Conj(m[1]), cmplx.Conj(m[3])}
}
func phase(a float64) complex128 { return cmplx.Rect(1, a) }
func rotation(t, p, l float64) pair {
	s, c := math.Sincos(t / 2)
	return pair{complex(c, 0), -phase(l) * complex(s, 0), phase(p) * complex(s, 0), phase(p) * phase(l) * complex(c, 0)}
}
func single(name string, a []float64) (pair, error) {
	const k = 1 / math.Sqrt2
	switch name {
	case "id", "u0":
		return pair{1, 0, 0, 1}, nil
	case "x":
		return pair{0, 1, 1, 0}, nil
	case "y":
		return pair{0, -1i, 1i, 0}, nil
	case "z":
		return pair{1, 0, 0, -1}, nil
	case "h":
		return pair{k, k, k, -k}, nil
	case "s":
		return pair{1, 0, 0, 1i}, nil
	case "sdg":
		return pair{1, 0, 0, -1i}, nil
	case "t":
		return pair{1, 0, 0, complex(k, k)}, nil
	case "tdg":
		return pair{1, 0, 0, complex(k, -k)}, nil
	case "sx":
		return pair{.5 + .5i, .5 - .5i, .5 - .5i, .5 + .5i}, nil
	case "sxdg":
		return pair{.5 - .5i, .5 + .5i, .5 + .5i, .5 - .5i}, nil
	case "rx":
		s, c := math.Sincos(a[0] / 2)
		return pair{complex(c, 0), complex(0, -s), complex(0, -s), complex(c, 0)}, nil
	case "ry":
		return rotation(a[0], 0, 0), nil
	case "rz":
		return pair{phase(-a[0] / 2), 0, 0, phase(a[0] / 2)}, nil
	case "p", "u1", "phase":
		return pair{1, 0, 0, phase(a[0])}, nil
	case "u2":
		return rotation(math.Pi/2, a[0], a[1]), nil
	case "U", "u", "u3":
		return rotation(a[0], a[1], a[2]), nil
	case "r":
		return rotation(a[0], a[1]-math.Pi/2, math.Pi/2-a[1]), nil
	case "cu":
		m := rotation(a[0], a[1], a[2])
		g := phase(a[3])
		for i := range m {
			m[i] *= g
		}
		return m, nil
	}
	return pair{}, fmt.Errorf("no matrix for %s", name)
}
func applyPair(v []complex128, bit, mask, want int, m pair) {
	for base := 0; base < len(v); base += 2 * bit {
		for i := base; i < base+bit; i++ {
			if i&mask != want {
				continue
			}
			a, b := v[i], v[i+bit]
			v[i], v[i+bit] = m[0]*a+m[1]*b, m[2]*a+m[3]*b
		}
	}
}

// Apply takes an expanded, validated operation. State index bit q is wire q.
func Apply(v []complex128, o qasm.Op) error {
	if o.Opaque {
		return fmt.Errorf("opaque gate %s has no matrix", o.Name)
	}
	if o.Name == "barrier" || o.Name == "delay" {
		return nil
	}
	if !o.Gate() {
		return fmt.Errorf("%s is not unitary", o.Name)
	}
	if len(v) == 0 || len(v)&(len(v)-1) != 0 || len(v) > 1<<MaxQubits {
		return fmt.Errorf("invalid state vector length")
	}
	mask, want := 0, 0
	for i, q := range o.Q {
		if q < 0 || q >= MaxQubits || 1<<q >= len(v) {
			return fmt.Errorf("qubit %d exceeds state width", q)
		}
		if i < o.Controls {
			mask |= 1 << q
			if o.Negative&(1<<i) == 0 {
				want |= 1 << q
			}
		}
	}
	qs := o.Q[o.Controls:]
	name := o.Name
	if name == "gphase" {
		g := phase(o.Params[0])
		if o.Inverse {
			g = cmplx.Conj(g)
		}
		for i := range v {
			if i&mask == want {
				v[i] *= g
			}
		}
		return nil
	}
	if name == "rccx" || name == "rc3x" {
		a, b, target := 1<<qs[0], 1<<qs[1], 1<<qs[len(qs)-1]
		mask |= a | b
		if name == "rccx" {
			applyPair(v, target, mask, want|a, pair{1, 0, 0, -1})
			applyPair(v, target, mask, want|a|b, pair{0, -1i, 1i, 0})
		} else {
			c := 1 << qs[2]
			d, r := pair{1i, 0, 0, -1i}, pair{0, 1, -1, 0}
			if o.Inverse {
				d = d.adjoint()
				r = r.adjoint()
			}
			applyPair(v, target, mask|c, want|a|b, d)
			applyPair(v, target, mask|c, want|a|b|c, r)
		}
		return nil
	}
	switch name {
	case "cx", "CX", "ccx", "c3x", "c4x":
		name = "x"
	case "c3sqrtx", "c3sx":
		name = "sx"
	case "cy", "cz", "ch", "csx", "crx", "cry", "crz", "cu1", "cu3", "cp", "cphase", "cswap":
		name = name[1:]
	}
	switch name {
	case "swap", "iswap", "rxx", "ryy", "rzz", "rzx", "ecr":
		for _, q := range qs[:len(qs)-2] {
			mask |= 1 << q
			want |= 1 << q
		}
		return two(v, 1<<qs[len(qs)-2], 1<<qs[len(qs)-1], mask, want, name, o)
	}
	for _, q := range qs[:len(qs)-1] {
		mask |= 1 << q
		want |= 1 << q
	}
	m, err := single(name, o.Params)
	if err != nil {
		return err
	}
	// U in OpenQASM 3 differs from the usual U3 parameterization by
	// exp(i theta/2). The 2.0 Euler forms carry exp(-i (phi+lambda)/2).
	// A control turns this phase into a relative phase.
	// The Qiskit extension cu3 is cu(theta, phi, lambda, 0).
	if o.Name == "U" || o.Name == "u3" || o.Name == "u2" {
		a := o.Params
		angle := -a[len(a)-2]/2 - a[len(a)-1]/2
		if name == "U" && o.Modern {
			angle = a[0] / 2
		}
		g := phase(angle)
		for i := range m {
			m[i] *= g
		}
	}
	if o.Inverse {
		m = m.adjoint()
	}
	applyPair(v, 1<<qs[len(qs)-1], mask, want, m)
	return nil
}

func two(v []complex128, a, b, mask, want int, name string, o qasm.Op) error {
	var k, j complex128
	if len(o.Params) > 0 {
		s, c := math.Sincos(o.Params[0] / 2)
		k = complex(c, 0)
		j = complex(0, -s)
		if o.Inverse {
			j = -j
		}
	}
	const f = 1 / math.Sqrt2
	for i := range v {
		if i&(a|b|mask) != want {
			continue
		}
		w, x, y, z := v[i], v[i|a], v[i|b], v[i|a|b]
		switch name {
		case "swap":
			x, y = y, x
		case "iswap":
			g := 1i
			if o.Inverse {
				g = -1i
			}
			x, y = g*y, g*x
		case "rxx":
			w, x, y, z = k*w+j*z, k*x+j*y, k*y+j*x, k*z+j*w
		case "ryy":
			w, x, y, z = k*w-j*z, k*x+j*y, k*y+j*x, k*z-j*w
		case "rzz":
			w, x, y, z = (k+j)*w, (k-j)*x, (k-j)*y, (k+j)*z
		case "rzx":
			w, x, y, z = k*w+j*y, k*x-j*z, k*y+j*w, k*z-j*x
		case "ecr":
			w, x, y, z = (x+1i*z)*f, (w-1i*y)*f, (1i*x+z)*f, (-1i*w+y)*f
		}
		v[i], v[i|a], v[i|b], v[i|a|b] = w, x, y, z
	}
	return nil
}
