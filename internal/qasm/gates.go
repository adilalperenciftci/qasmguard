package qasm

import "math"

type definition struct {
	signature
	opaque bool
	body   []call
}
type call struct {
	name  string
	args  []*expr
	wires []int
	mods  modifiers
	def   *definition
}
type modifiers struct {
	inverse          bool
	controls, repeat int
	negative         uint64
}

func (p *parser) header(params map[string]int) (call, int) {
	var c call
	c.mods.repeat = 1
	for p.c.Version == 3 {
		at := p.tok.Position
		switch p.tok.text {
		case "ctrl", "negctrl":
			neg := p.next().text == "negctrl"
			n := 1
			if p.take("(") {
				n = p.integer()
				p.expect(")")
			}
			if n < 1 || n+c.mods.controls > 63 {
				fail(at, "invalid control count")
			}
			if neg {
				c.mods.negative |= (1<<n - 1) << c.mods.controls
			}
			c.mods.controls += n
		case "inv":
			p.next()
			c.mods.inverse = !c.mods.inverse
		case "pow":
			p.next()
			p.expect("(")
			v := p.constant()
			p.expect(")")
			if v < 0 {
				v = -v
				c.mods.inverse = !c.mods.inverse
			}
			if v != math.Trunc(v) || v > 1024 || c.mods.repeat*int(v) > 1024 {
				fail(at, "only bounded integer gate powers are supported")
			}
			c.mods.repeat *= int(v)
		default:
			goto name
		}
		p.expect("@")
	}
name:
	t := p.id()
	c.name = t.text
	c.def = p.defs[t.text]
	sig, ok := builtin[t.text]
	if c.def != nil {
		sig = c.def.signature
	} else if !ok {
		fail(t.Position, "unknown gate %.64q", t.text)
	}
	if p.take("(") && !p.take(")") {
		for {
			if len(c.args) >= sig.angles {
				fail(t.Position, "too many parameters for %s", c.name)
			}
			c.args = append(c.args, p.expression(params, 1, 0))
			if !p.take(",") {
				break
			}
		}
		p.expect(")")
	}
	if len(c.args) != sig.angles {
		fail(t.Position, "%s needs %d parameters", c.name, sig.angles)
	}
	return c, sig.wires + c.mods.controls
}

func (p *parser) define() {
	opaque := p.next().text == "opaque"
	name := p.id()
	p.unique(name)
	args, wires := map[string]int{}, map[string]int{}
	add := func(m map[string]int) {
		for {
			t := p.id()
			_, a := args[t.text]
			_, b := wires[t.text]
			if a || b || len(m) >= MaxWires {
				fail(t.Position, "duplicate or excessive gate parameters")
			}
			m[t.text] = len(m)
			if !p.take(",") {
				break
			}
		}
	}
	if p.take("(") && !p.take(")") {
		add(args)
		p.expect(")")
	}
	add(wires)
	d := &definition{signature: signature{len(args), len(wires)}, opaque: opaque}
	if opaque {
		p.expect(";")
	} else {
		p.expect("{")
		for !p.take("}") {
			var c call
			n := -1
			if p.take("barrier") {
				c.name = "barrier"
				c.mods.repeat = 1
			} else {
				c, n = p.header(args)
			}
			if n != 0 {
				for {
					t := p.id()
					i, ok := wires[t.text]
					if !ok {
						fail(t.Position, "unknown formal wire %.64q", t.text)
					}
					c.wires = append(c.wires, i)
					if len(c.wires) > MaxWires {
						fail(t.Position, "too many gate operands")
					}
					if !p.take(",") {
						break
					}
				}
			}
			if n >= 0 && n != len(c.wires) {
				fail(p.tok.Position, "wrong number of operands for %s", c.name)
			}
			distinct(c.wires, p.tok.Position)
			p.expect(";")
			if len(d.body) >= MaxOps {
				fail(name.Position, "gate definition too long")
			}
			d.body = append(d.body, c)
		}
	}
	p.defs[name.text] = d
}

func (p *parser) call() {
	at := p.tok.Position
	c, n := p.header(nil)
	regs := make([]operand, n)
	width := 0
	for i := range regs {
		if i != 0 {
			p.expect(",")
		}
		r := p.operand(true)
		if r.vector {
			if width != 0 && width != r.n {
				fail(at, "incompatible gate register widths")
			}
			width = r.n
		}
		regs[i] = r
	}
	p.expect(";")
	for i := 0; i < max(1, width); i++ {
		p.spend(n+1, at)
		q := make([]int, n)
		for j, r := range regs {
			q[j] = r.start
			if r.vector {
				q[j] += i
			}
		}
		distinct(q, at)
		p.expand(c, nil, q, at, modifiers{}, 0)
	}
}
func (p *parser) expand(c call, env []float64, q []int, at Position, parent modifiers, depth int) {
	if depth >= maxDepth {
		fail(at, "gate nesting limit")
	}
	p.spend(len(q)+1, at)
	m := c.mods
	m.inverse = m.inverse != parent.inverse
	m.negative = parent.negative | m.negative<<parent.controls
	m.controls += parent.controls
	if m.controls > 63 {
		fail(at, "too many controls")
	}
	args := make([]float64, len(c.args))
	for i, a := range c.args {
		args[i] = p.eval(a, env, at)
	}
	for run := 0; run < m.repeat; run++ {
		p.spend(1, at)
		if c.def == nil || c.def.opaque {
			p.emit(Op{Position: at, Name: c.name, Params: args, Q: q, Opaque: c.def != nil, Controls: m.controls, Negative: m.negative, Inverse: m.inverse})
			continue
		}
		body := c.def.body
		for i := range body {
			if m.inverse {
				i = len(body) - 1 - i
			}
			sub := body[i]
			p.spend(len(sub.wires)+m.controls+1, at)
			targets := make([]int, m.controls+len(sub.wires))
			copy(targets, q[:m.controls])
			for j, k := range sub.wires {
				targets[m.controls+j] = q[m.controls+k]
			}
			p.expand(sub, args, targets, at, m, depth+1)
		}
	}
}
