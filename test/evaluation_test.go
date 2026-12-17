package test

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/adilalperenciftci/qasmguard/internal/audit"
	"github.com/adilalperenciftci/qasmguard/internal/compare"
	"github.com/adilalperenciftci/qasmguard/internal/qasm"
)

const seed = 20261217

type outcome struct {
	insertion, method                        string
	name                                     string
	clean                                    []string
	rawInvalid                               bool
	base, inserted, split, renamed, combined string
	caught                                   map[string]bool
	reason                                   map[string]string
}

func parseFixture(t *testing.T, src string) *qasm.Circuit {
	t.Helper()
	c, err := qasm.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func lineGraph(t *testing.T, n int) audit.Graph {
	t.Helper()
	var edges []string
	for i := 1; i < n; i++ {
		edges = append(edges, fmt.Sprintf("[%d,%d]", i-1, i))
	}
	g, err := audit.ParseGraph([]byte("[" + strings.Join(edges, ",") + "]"))
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// Insert a single X near the middle of a top-level instruction stream.
// Keep the original source and every QASMBench file unchanged on disk.
func insertX(t *testing.T, src string, c *qasm.Circuit) (string, string) {
	t.Helper()
	var candidates []qasm.Op
	depth := 0
	for _, op := range c.Ops {
		if op.Name == "if" {
			depth++
		}
		if op.Name == "end" {
			depth--
		}
		if depth == 0 && op.Gate() && len(op.Q) > 0 {
			candidates = append(candidates, op)
		}
	}
	if len(candidates) == 0 {
		t.Fatal("no insertion point")
	}
	op := candidates[len(candidates)/2]
	start := 0
	for i := 1; i < op.Line; i++ {
		start += strings.IndexByte(src[start:], '\n') + 1
	}
	start += op.Column - 1
	return src[:start] + "x " + c.Label(op.Q[0]) + ";\n" + src[start:], fmt.Sprintf("X on %s before line %d", c.Label(op.Q[0]), op.Line)
}

// Rewrite a unitary input and its readout into fresh OpenQASM text. Each
// rewrite must survive both parsing and comparison against the original.
func rewritten(t *testing.T, c *qasm.Circuit, decompose, remap bool) string {
	t.Helper()
	var buf strings.Builder
	fmt.Fprintf(&buf, "OPENQASM 3;\ninclude \"stdgates.inc\";\nqubit[%d] q;\n", c.N)
	if c.Bits > 0 {
		fmt.Fprintf(&buf, "bit[%d] c;\n", c.Bits)
	}
	done := false
	for _, g := range c.Ops {
		var wires, params []string
		for _, q := range g.Q {
			if remap {
				q = (q + 1) % c.N
			}
			wires = append(wires, fmt.Sprintf("q[%d]", q))
		}
		for _, a := range g.Params {
			params = append(params, strconv.FormatFloat(a, 'g', -1, 64))
		}
		if g.Name == "measure" {
			fmt.Fprintf(&buf, "c[%d] = measure %s;\n", g.Bit, wires[0])
			continue
		}
		if g.Name == "barrier" || g.Name == "delay" {
			continue
		}
		if !g.Gate() || g.Controls != 0 || g.Inverse || g.Opaque {
			t.Fatalf("cannot rewrite %s", g)
		}
		if decompose && !done {
			w := wires[0]
			s := ""
			switch g.Name {
			case "h":
				s = "z " + w + "; ry(pi/2) " + w + ";"
			case "x":
				s = "h " + w + "; z " + w + "; h " + w + ";"
			case "z":
				s = "h " + w + "; x " + w + "; h " + w + ";"
			case "cx", "CX":
				s = fmt.Sprintf("h %s; cz %s,%s; h %s;", wires[1], w, wires[1], wires[1])
			case "rx":
				s = fmt.Sprintf("h %s; rz(%s) %s; h %s;", w, params[0], w, w)
			case "rz":
				s = fmt.Sprintf("h %s; rx(%s) %s; h %s;", w, params[0], w, w)
			case "ry":
				s = fmt.Sprintf("rz(-pi/2) %s; rx(%s) %s; rz(pi/2) %s;", w, params[0], w, w)
			case "u3", "u", "U":
				s = fmt.Sprintf("rz(%s) %s; ry(%s) %s; rz(%s) %s;", params[2], w, params[0], w, params[1], w)
			}
			if s != "" {
				done = true
				fmt.Fprintln(&buf, s)
				continue
			}
		}
		name := g.Name
		if len(params) > 0 {
			name += "(" + strings.Join(params, ",") + ")"
		}
		fmt.Fprintln(&buf, name+" "+strings.Join(wires, ",")+";")
	}
	if decompose && !done {
		t.Fatal("no decomposable gate")
	}
	return buf.String()
}

func evaluate(t *testing.T, path string, index int) outcome {
	t.Helper()
	id := strings.TrimSuffix(filepath.Base(path), ".qasm")
	if strings.Contains(filepath.ToSlash(path), "examples/") {
		id = "standard_" + id
	}
	o := outcome{name: id, caught: map[string]bool{}, reason: map[string]string{}}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	src := string(data)
	c, err := qasm.Parse(src)
	if err != nil {
		bad := audit.Invalid(path, err)
		if count(bad, "REG001") != 1 {
			t.Fatal(path, err)
		}
		o.clean = []string{"REG001"}
		o.rawInvalid = true
		return o
	}
	graph := lineGraph(t, c.N+4)
	orig := audit.Scan(path, c, graph)
	if len(orig.Limits) > 0 {
		t.Fatal(path, orig.Limits)
	}
	for _, rule := range audit.Rules {
		if count(orig, rule.ID) > 0 {
			o.clean = append(o.clean, rule.ID)
		}
	}
	cmp := func(other *qasm.Circuit) string {
		return audit.Diff(path, "variant.qasm", c, other, compare.Options{Seed: seed}).Status
	}
	o.base = cmp(c)
	if o.base == "different" {
		o.clean = append(o.clean, "EQ001")
	}
	change, where := insertX(t, src, c)
	mod := audit.Diff(path, "variant.qasm", c, parseFixture(t, change), compare.Options{Seed: seed})
	o.inserted = mod.Status
	o.insertion = where
	o.method = mod.Comparison.Method
	o.caught["EQ001"] = o.inserted == "different"
	if !o.caught["EQ001"] {
		if o.inserted == "uncertain" {
			o.reason["EQ001"] = mod.Comparison.Reason
		} else {
			o.reason["EQ001"] = "no mismatch under relabeling"
		}
	}
	if o.base != "uncertain" {
		rewrite := func(split, rename bool) string { return cmp(parseFixture(t, rewritten(t, c, split, rename))) }
		o.split = rewrite(true, false)
		o.renamed = rewrite(false, true)
		o.combined = rewrite(true, true)
		for _, status := range []string{o.split, o.renamed, o.combined} {
			if status != "equivalent" && status != "probably_equivalent" {
				t.Errorf("%s rejected rewrite: %+v", path, o)
			}
		}
	}
	// Credit only evidence on the appended block. Existing clean findings do
	// not count toward detection.
	suffix := func(extra string) audit.Report {
		modified := parseFixture(t, src+"\n"+extra)
		r := audit.Scan(path, modified, graph)
		if len(r.Limits) > 0 {
			t.Fatal(path, r.Limits)
		}
		cutoff := strings.Count(src, "\n") + 2
		r.Findings = slices.DeleteFunc(r.Findings, func(f audit.Finding) bool { return f.Line < cutoff })
		return r
	}
	const work = "qreg qa_aux[2];\nbarrier qa_aux;\nh qa_aux[0];\ncx qa_aux[0],qa_aux[1];\ns qa_aux[1];\n"
	const finish = "sdg qa_aux[0];\nh qa_aux[0];\n"
	control := suffix(work + "cx qa_aux[0],qa_aux[1];\n" + finish)
	if count(control, "RES001")+count(control, "ENT001") != 0 {
		t.Fatal("control did not restore both wires", path)
	}
	missing := suffix(work + finish)
	for _, f := range missing.Findings {
		if (f.Rule == "RES001" || f.Rule == "ENT001") && strings.Contains(f.Message, "qa_aux[1]") {
			o.caught[f.Rule] = true
		}
	}
	_, err = qasm.Parse(src + fmt.Sprintf("\nx %s[%d];\n", c.Qregs[0].Name, c.Qregs[0].Size))
	o.caught["REG001"] = err != nil && count(audit.Invalid(path, err), "REG001") == 1
	// These isolated, zero-initialized dummy wires use a synthetic line graph.
	// They do not interact with the original circuit.
	rounds := []int{3, 4, 6, 8}[index%4]
	event := "qreg qa_edge[4];\nbarrier qa_edge;\n" + strings.Repeat("cx qa_edge[0],qa_edge[1]; cz qa_edge[2],qa_edge[3];\n", rounds)
	o.caught["XT001"] = count(suffix(event), "XT001") > 0
	if !o.caught["XT001"] {
		o.reason["XT001"] = fmt.Sprintf("%d overlapping layers", rounds)
	}
	gap := []int{12, 16, 20, 32}[index%4]
	idle := "qreg qa_idle[2];\nh qa_idle[0];\nbarrier qa_idle;\n" + strings.Repeat("t qa_idle[1];\n", gap) + "barrier qa_idle;\nh qa_idle[0];\n"
	o.caught["IDLE001"] = count(suffix(idle), "IDLE001") > 0
	if !o.caught["IDLE001"] {
		o.reason["IDLE001"] = fmt.Sprintf("%d idle layers", gap)
	}
	seq := []string{"rx(pi/7) tmp[0]; rx(-pi/7) tmp[0];", "h tmp[0]; h tmp[0];", "s tmp[0]; sdg tmp[0];", strings.Repeat("t tmp[0]; ", 8)}[index%4]
	red := suffix("qreg tmp[1];\nbarrier tmp;\n" + seq + "\n")
	o.caught["RED001"] = count(red, "RED001") > 0
	if !o.caught["RED001"] {
		switch {
		case index%4 == 3:
			o.reason["RED001"] = "eight T gates"
		case len(red.Skipped) > 0:
			o.reason["RED001"] = "20-result cap"
		default:
			o.reason["RED001"] = "no reported match"
		}
	}
	return o
}

func TestEvaluation(t *testing.T) {
	paths, err := filepath.Glob("testdata/qasmbench/small/*/*.qasm")
	if err != nil || len(paths) != 43 {
		t.Fatal(err, len(paths))
	}
	for _, name := range []string{"bell", "ghz", "qft", "grover"} {
		paths = append(paths, "../examples/"+name+".qasm")
	}
	var cases []outcome
	valid := 0
	for _, path := range paths {
		tc := evaluate(t, path, valid)
		if !tc.rawInvalid {
			valid++
		}
		cases = append(cases, tc)
	}
	if valid != 43 {
		t.Fatal("unexpected valid input count", valid)
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	ids := []string{"EQ001", "RES001", "ENT001", "XT001", "REG001", "IDLE001", "RED001"}
	w.Write(append([]string{"circuit", "input", "clean_alerts", "self_diff", "split", "rename", "both", "insertion", "insert_status", "method"}, ids...))
	for _, o := range cases {
		valid := "valid"
		if o.rawInvalid {
			valid = "malformed"
		}
		row := []string{o.name, valid, strings.Join(o.clean, " "), o.base, o.split, o.renamed, o.combined, o.insertion, o.inserted, o.method}
		for _, id := range ids {
			cell := "hit"
			if o.rawInvalid {
				cell = ""
			} else if !o.caught[id] {
				cell = "miss: " + o.reason[id]
			}
			row = append(row, cell)
		}
		w.Write(row)
	}
	w.Flush()
	if w.Error() != nil {
		t.Fatal(w.Error())
	}
	for _, id := range ids {
		clean, hit := 0, 0
		var misses []string
		for _, o := range cases {
			if o.rawInvalid {
				continue
			}
			if slices.Contains(o.clean, id) {
				clean++
			}
			if o.caught[id] {
				hit++
			} else {
				misses = append(misses, o.name+" ("+o.reason[id]+")")
			}
		}
		t.Logf("%s clean %d/%d, caught %d/%d, misses %s", id, clean, valid, hit, valid, strings.Join(misses, ", "))
	}
	const logFile = "../docs/evaluation.csv"
	if os.Getenv("QASMGUARD_UPDATE") == "1" {
		if err := os.WriteFile(logFile, buf.Bytes(), 0644); err != nil {
			t.Fatal(err)
		}
	}
	expected, err := os.ReadFile(logFile)
	if err != nil || !bytes.Equal(expected, buf.Bytes()) {
		t.Fatalf("evaluation differs from %s: %v", logFile, err)
	}
}
