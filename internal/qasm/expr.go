package qasm

import (
	"math"
	"strconv"
)

// An expression is kept only while reading a call or in a gate definition.
type expr struct {
	op           string
	x, y         *expr
	index, depth int
	value        float64
}

var functions = map[string]func(float64) float64{
	"sin": math.Sin, "cos": math.Cos, "tan": math.Tan, "exp": math.Exp, "ln": math.Log, "log": math.Log, "sqrt": math.Sqrt,
	"acos": math.Acos, "asin": math.Asin, "atan": math.Atan,
}
var precedence = map[string]int{"+": 1, "-": 1, "*": 2, "/": 2, "^": 4, "**": 4}

func (p *parser) expression(vars map[string]int, minPrec, depth int) *expr {
	t := p.tok
	if depth >= maxDepth {
		fail(t.Position, "expression too deep")
	}
	p.next()
	a := &expr{}
	switch {
	case t.text == "(":
		a = p.expression(vars, 1, depth+1)
		p.expect(")")
	case t.text == "-" || t.text == "+":
		a.x = p.expression(vars, 3, depth+1)
		a.op = "u" + t.text
		a.depth = a.x.depth + 1
	case t.kind == 'n':
		if baseLiteral(t.text) {
			p.modern()
			v, err := strconv.ParseUint(t.text, 0, 53)
			if err != nil {
				fail(t.Position, "invalid integer %.64q", t.text)
			}
			a.value = float64(v)
			break
		}
		v, err := strconv.ParseFloat(t.text, 64)
		if err != nil {
			fail(t.Position, "invalid number %.64q", t.text)
		}
		a.value = v
	case functions[t.text] != nil && p.take("("):
		a.op = t.text
		a.x = p.expression(vars, 1, depth+1)
		a.depth = a.x.depth + 1
		p.expect(")")
	case t.kind == 'i':
		if i, ok := vars[t.text]; ok {
			a.op = "var"
			a.index = i
		} else if v, ok := p.constants[t.text]; ok {
			a.value = v
		} else {
			fail(t.Position, "unknown parameter %.64q", t.text)
		}
	default:
		fail(t.Position, "expected an expression")
	}
	for precedence[p.tok.text] >= minPrec {
		op := p.next().text
		next := precedence[op] + 1
		if op == "^" || op == "**" {
			next--
		}
		b := p.expression(vars, next, depth+1)
		a = &expr{op: op, x: a, y: b, depth: max(a.depth, b.depth) + 1}
		if a.depth > maxDepth {
			fail(t.Position, "expression too deep")
		}
	}
	return a
}
func (p *parser) eval(e *expr, args []float64, at Position) (v float64) {
	p.spend(1, at)
	switch e.op {
	case "":
		return e.value
	case "var":
		return args[e.index]
	case "u+":
		return p.eval(e.x, args, at)
	case "u-":
		return -p.eval(e.x, args, at)
	}
	x := p.eval(e.x, args, at)
	if f := functions[e.op]; f != nil {
		v = f(x)
	} else {
		y := p.eval(e.y, args, at)
		switch e.op {
		case "+":
			v = x + y
		case "-":
			v = x - y
		case "*":
			v = x * y
		case "/":
			v = x / y
		case "^", "**":
			v = math.Pow(x, y)
		}
	}
	if math.IsInf(v, 0) || math.IsNaN(v) {
		fail(at, "non-finite parameter")
	}
	return v
}
func (p *parser) constant() float64 {
	at := p.tok.Position
	return p.eval(p.expression(nil, 1, 0), nil, at)
}
func (p *parser) integer() int {
	at := p.tok.Position
	v := p.constant()
	if v < 0 || v > 1<<30 || v != math.Trunc(v) {
		fail(at, "expected a non-negative integer")
	}
	return int(v)
}
