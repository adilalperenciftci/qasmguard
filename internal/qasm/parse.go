package qasm

import (
	"fmt"
	"io"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type parser struct {
	lexer
	c                           Circuit
	q, b                        map[string]Register
	constants                   map[string]float64
	defs                        map[string]*definition
	root                        *os.Root
	active                      map[string]bool
	bytes, includes, work, refs int
}

// Read resolves local includes under the main source directory. OpenRoot
// also enforces the boundary for symbolic links.
func Read(path string) (*Circuit, error) {
	dir, file := filepath.Split(filepath.Clean(path))
	if dir == "" {
		dir = "."
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	src, err := readSource(root, file, MaxBytes)
	if err != nil {
		return nil, err
	}
	return parse(src, path, root)
}
func readSource(root *os.Root, file string, limit int) (string, error) {
	f, err := root.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", file)
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if len(data) > limit {
		return "", fmt.Errorf("source exceeds %d bytes", MaxBytes)
	}
	return string(data), err
}

// Parse accepts the two bundled library names and never opens files.
func Parse(src string) (*Circuit, error) { return parse(src, "<input>", nil) }
func parse(src, file string, root *os.Root) (c *Circuit, err error) {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(*Error); ok {
				c = nil
				err = e
				return
			}
			panic(r)
		}
	}()
	p := &parser{q: map[string]Register{}, b: map[string]Register{}, defs: map[string]*definition{},
		constants: map[string]float64{"pi": math.Pi, "π": math.Pi, "tau": 2 * math.Pi, "τ": 2 * math.Pi, "euler": math.E},
		root:      root, active: map[string]bool{}, work: 16 << 20, refs: 2 << 20}
	p.source(src, file, "", 0)
	return &p.c, nil
}
func (p *parser) spend(n int, at Position) {
	p.work -= n
	if p.work < 0 {
		fail(at, "expansion budget exceeded")
	}
}
func (p *parser) emit(o Op) {
	o.Modern = p.c.Version == 3
	if o.Cond != nil {
		p.refs -= o.Cond.Size
	}
	p.refs -= len(o.Q) + len(o.Params) + 1
	if len(p.c.Ops) >= MaxOps || p.refs < 0 {
		fail(o.Position, "too many operations or arguments")
	}
	p.c.Ops = append(p.c.Ops, o)
}
func (p *parser) source(src, file, subdir string, depth int) {
	old := p.lexer
	p.lexer = lexer{file: file, line: 1, src: strings.TrimPrefix(src, "\ufeff")}
	p.bytes += len(src)
	if p.bytes > MaxBytes {
		fail(p.location(), "source exceeds %d bytes", MaxBytes)
	}
	p.next()
	if depth == 0 {
		p.expect("OPENQASM")
		switch p.tok.text {
		case "2.0", "2":
			p.c.Version = 2
		case "3", "3.0", "3.1":
			p.c.Version = 3
		default:
			fail(p.tok.Position, "unsupported OpenQASM version")
		}
		p.next()
		p.expect(";")
		if p.c.Version == 2 && p.tok.kind == 0 {
			fail(p.tok.Position, "missing program body")
		}
		if p.c.Version == 2 {
			delete(p.constants, "tau")
			delete(p.constants, "euler")
		}
	}
	for p.tok.kind != 0 {
		if p.c.Version == 2 && p.defs[p.tok.text] != nil {
			p.call()
			continue
		}
		switch p.tok.text {
		case "include":
			p.next()
			t := p.tok
			if t.kind != 's' {
				fail(t.Position, "expected include path")
			}
			name := t.text[1 : len(t.text)-1]
			p.next()
			p.expect(";")
			if name == "qelib1.inc" || name == "stdgates.inc" {
				continue
			}
			p.includes++
			if p.root == nil || depth >= 16 || p.includes > 128 || filepath.IsAbs(name) || filepath.VolumeName(name) != "" {
				fail(t.Position, "invalid or unavailable include %.128q", name)
			}
			local := filepath.Join(subdir, name)
			if !filepath.IsLocal(local) || p.active[local] {
				fail(t.Position, "include escapes the source directory or repeats an active file")
			}
			data, err := readSource(p.root, local, MaxBytes-p.bytes)
			if err != nil {
				fail(t.Position, "include: %v", err)
			}
			p.active[local] = true
			p.source(data, filepath.Join(filepath.Dir(file), name), filepath.Dir(local), depth+1)
			delete(p.active, local)
		case "qreg", "creg", "qubit", "bit":
			p.declare()
		case "gate", "opaque":
			p.define()
		case "const":
			p.modern()
			p.next()
			switch p.id().text {
			case "float", "angle", "int", "uint":
			default:
				fail(p.tok.Position, "unsupported constant type")
			}
			if p.take("[") {
				p.integer()
				p.expect("]")
			}
			name := p.id()
			p.unique(name)
			p.expect("=")
			v := p.constant()
			p.expect(";")
			p.constants[name.text] = v
		default:
			p.statement(0)
		}
	}
	p.lexer = old
}
func (p *parser) modern() {
	if p.c.Version != 3 {
		fail(p.tok.Position, "requires OpenQASM 3")
	}
}
func (p *parser) unique(t token) {
	_, constant := p.constants[t.text]
	if constant || p.q[t.text].Size != 0 || p.b[t.text].Size != 0 || p.defs[t.text] != nil {
		fail(t.Position, "duplicate name %.64q", t.text)
	}
	switch t.text {
	case "U", "CX", "OPENQASM", "gate", "opaque", "include", "qreg", "creg", "measure", "barrier", "reset", "if":
		fail(t.Position, "reserved name %.64q", t.text)
	}
}
func (p *parser) declare() {
	kind := p.tok
	modern := kind.text == "qubit" || kind.text == "bit"
	if modern {
		p.modern()
	}
	p.next()
	var name token
	if !modern {
		name = p.id()
	}
	n := 1
	if !modern || p.tok.text == "[" {
		p.expect("[")
		n = p.integer()
		p.expect("]")
	}
	if modern {
		name = p.id()
	}
	p.unique(name)
	initialize := kind.text == "bit" && p.take("=")
	if !initialize {
		p.expect(";")
	}
	if n < 1 || n > MaxWires || p.c.N+p.c.Bits+n > MaxWires {
		fail(name.Position, "invalid register size or wire budget exceeded")
	}
	if kind.text == "qreg" || kind.text == "qubit" {
		r := Register{name.text, p.c.N, n}
		p.q[name.text] = r
		p.c.Qregs = append(p.c.Qregs, r)
		p.c.N += n
	} else {
		r := Register{name.text, p.c.Bits, n}
		p.b[name.text] = r
		p.c.Cregs = append(p.c.Cregs, r)
		p.c.Bits += n
		if initialize {
			at := p.tok.Position
			p.expect("measure")
			p.measure(at, p.operand(true), operand{r.Start, r.Size, true})
		}
	}
}

type operand struct {
	start, n int
	vector   bool
}

func (p *parser) operand(quantum bool) operand {
	t := p.id()
	r, ok := p.b[t.text]
	if quantum {
		r, ok = p.q[t.text]
		if !ok {
			wrongWire(t.Position, "undeclared quantum register %.64q", t.text)
		}
	} else if !ok {
		fail(t.Position, "undeclared classical register %.64q", t.text)
	}
	if !p.take("[") {
		return operand{r.Start, r.Size, true}
	}
	idx := p.constant()
	p.expect("]")
	if math.Trunc(idx) != idx {
		fail(t.Position, "expected an integer index")
	}
	if idx < 0 || idx >= float64(r.Size) {
		if quantum {
			wrongWire(t.Position, "%s[%.16g] is outside the declared width %d", r.Name, idx, r.Size)
		}
		fail(t.Position, "bit index %.16g exceeds width %d", idx, r.Size)
	}
	return operand{r.Start + int(idx), 1, false}
}
func (p *parser) statement(depth int) {
	if depth >= maxDepth {
		fail(p.tok.Position, "condition nesting limit")
	}
	at := p.tok.Position
	if p.c.Version == 2 && p.defs[p.tok.text] != nil {
		p.call()
		return
	}
	switch p.tok.text {
	case "if":
		p.branch(depth)
	case "barrier", "delay", "reset":
		kind := p.tok.text
		if kind == "delay" {
			p.modern()
		}
		p.next()
		o := Op{Position: at, Name: kind}
		if kind == "delay" {
			p.expect("[")
			v := p.constant()
			if v < 0 {
				fail(at, "negative delay")
			}
			o.Unit = p.id().text
			switch o.Unit {
			case "dt", "ns", "us", "µs", "μs", "ms", "s":
			default:
				fail(at, "invalid delay unit")
			}
			o.Params = []float64{v}
			p.expect("]")
		}
		if p.tok.text == ";" && kind == "barrier" && p.c.Version == 3 {
			for i := 0; i < p.c.N; i++ {
				o.Q = append(o.Q, i)
			}
		} else {
			for {
				r := p.operand(true)
				if len(o.Q)+r.n > MaxWires {
					fail(at, "too many wires")
				}
				for i := 0; i < r.n; i++ {
					o.Q = append(o.Q, r.start+i)
				}
				if kind == "reset" || !p.take(",") {
					break
				}
			}
		}
		p.expect(";")
		if kind == "reset" {
			for _, q := range o.Q {
				p.emit(Op{Position: at, Name: kind, Q: []int{q}})
			}
		} else {
			p.emit(o)
		}
	case "measure":
		p.next()
		q := p.operand(true)
		b := operand{-1, q.n, false}
		if p.take("->") {
			b = p.operand(false)
		} else {
			p.modern()
		}
		p.measure(at, q, b)
	default:
		if p.c.Version == 3 && p.b[p.tok.text].Size != 0 {
			b := p.operand(false)
			p.expect("=")
			p.expect("measure")
			q := p.operand(true)
			p.measure(at, q, b)
			return
		}
		p.call()
	}
}
func (p *parser) measure(at Position, q, b operand) {
	p.expect(";")
	if q.n != b.n {
		fail(at, "measurement widths differ")
	}
	for i := 0; i < q.n; i++ {
		bit := -1
		if b.start >= 0 {
			bit = b.start + i
		}
		p.emit(Op{Position: at, Name: "measure", Q: []int{q.start + i}, Bit: bit})
	}
}
func baseLiteral(s string) bool {
	return len(s) > 1 && s[0] == '0' && strings.ContainsRune("bBoOxX", rune(s[1]))
}
func (p *parser) branch(depth int) {
	at := p.next().Position
	p.expect("(")
	neg := p.take("!")
	if neg {
		p.modern()
	}
	b := p.operand(false)
	val := big.NewInt(1)
	if p.tok.text == "==" || p.tok.text == "!=" {
		if p.tok.text == "!=" {
			p.modern()
			neg = !neg
		}
		p.next()
		t := p.next()
		if t.text == "true" || t.text == "false" {
			p.modern()
			if b.n != 1 {
				fail(t.Position, "a Boolean needs one bit")
			}
			if t.text == "false" {
				val.SetInt64(0)
			}
		} else {
			base := 10
			if baseLiteral(t.text) {
				p.modern()
				base = 0
			}
			if _, ok := val.SetString(t.text, base); t.kind != 'n' || !ok || val.Sign() < 0 {
				fail(t.Position, "invalid condition value")
			}
		}
	} else {
		p.modern()
		if b.n != 1 {
			fail(at, "expected a one-bit condition")
		}
	}
	p.expect(")")
	if val.BitLen() > b.n {
		fail(at, "condition exceeds classical register width")
	}
	v := make([]byte, b.n)
	for i := range v {
		v[i] = '0' + byte(val.Bit(i))
	}
	i := len(p.c.Ops)
	p.emit(Op{Position: at, Name: "if", Cond: &Condition{b.start, b.n, string(v), neg}})
	block := func() {
		if p.take("{") {
			p.modern()
			for !p.take("}") {
				p.statement(depth + 1)
			}
		} else {
			if p.c.Version == 2 && (p.tok.text == "if" || p.tok.text == "barrier") {
				fail(at, "expected quantum operation")
			}
			p.statement(depth + 1)
		}
	}
	block()
	if p.c.Version == 3 && p.take("else") {
		j := len(p.c.Ops)
		p.emit(Op{Position: at, Name: "else"})
		p.c.Ops[i].Jump = j + 1
		block()
		i = j
	}
	p.emit(Op{Position: at, Name: "end"})
	p.c.Ops[i].Jump = len(p.c.Ops)
}

func distinct(q []int, at Position) {
	if len(q) <= 8 {
		for i, v := range q {
			if slices.Contains(q[:i], v) {
				fail(at, "repeated gate operand")
			}
		}
	} else {
		seen := make(map[int]bool, len(q))
		for _, v := range q {
			if seen[v] {
				fail(at, "repeated gate operand")
			}
			seen[v] = true
		}
	}
}
