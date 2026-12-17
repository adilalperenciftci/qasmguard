package test

import (
	"strings"
	"testing"

	"github.com/adilalperenciftci/qasmguard/internal/audit"
	"github.com/adilalperenciftci/qasmguard/internal/qasm"
)

const header = "OPENQASM 3.0;\nqubit[4] q;\nbit[4] c;\n"

func scan(t *testing.T, body, topology string) audit.Report {
	t.Helper()
	circuit, err := qasm.Parse(header + body)
	if err != nil {
		t.Fatal(err)
	}
	var graph audit.Graph
	if topology != "" {
		graph, err = audit.ParseGraph([]byte(topology))
		if err != nil {
			t.Fatal(err)
		}
	}
	r := audit.Scan("case.qasm", circuit, graph)
	for _, f := range r.Findings {
		if f.Line == 0 || f.File == "" || f.Message == "" || f.Publication == "" || f.Confidence == "" || f.Rule == "" || !strings.HasPrefix(f.URL, "https://") {
			t.Fatalf("incomplete evidence %+v", f)
		}
	}
	return r
}
func count(r audit.Report, id string) int {
	n := 0
	for _, f := range r.Findings {
		if f.Rule == id {
			n++
		}
	}
	return n
}

func TestRepeatedSimultaneousNeighbors(t *testing.T) {
	const line = "[[0,1],[1,2],[2,3]]"
	const layer = "cx q[0],q[1]; cx q[2],q[3];\n"
	for _, tc := range []struct {
		name, body, graph string
		want              int
	}{
		{"adjacent", strings.Repeat(layer, 4), line, 1},
		{"short", strings.Repeat(layer, 3), line, 0},
		{"no map", strings.Repeat(layer, 4), "", 0},
		{"no bridge", strings.Repeat(layer, 4), "{\"edges\":[[0,1],[2,3]]}", 0},
		{"missing edge", strings.Repeat(layer, 4), "[[0,1],[1,2]]", 0},
		{"separated", strings.Repeat("cx q[0],q[1];", 4) + "barrier q;" + strings.Repeat("cx q[2],q[3];", 4), line, 0},
		{"shared endpoint", strings.Repeat("cx q[0],q[1];cx q[1],q[2];", 6), line, 0},
		{"opposite branches", "if(c[0]) {" + strings.Repeat("cx q[0],q[1];", 4) + "} else {" + strings.Repeat("cx q[2],q[3];", 4) + "}", line, 0},
	} {
		r := scan(t, tc.body, tc.graph)
		if count(r, "XT001") != tc.want {
			t.Errorf("%s got %+v", tc.name, r)
		}
	}
}
func TestBadGraph(t *testing.T) {
	for _, s := range []string{"[[]]", "[]", "null", "[[0,-1]]", "[[1,1]]", "[[0,1,2]]", "{}", "[[0,2]]xxx", "[[0,null]]"} {
		if _, err := audit.ParseGraph([]byte(s)); err == nil {
			t.Error(s)
		}
	}
}
func TestIdleIsARealGap(t *testing.T) {
	for _, tc := range []struct {
		body string
		want int
	}{
		{"h q[0]; delay[1us] q[0]; h q[0];", 1},
		{"delay[999dt] q[0];", 0},
		{"delay[1000dt] q[1];", 1},
		{"x q[1];" + strings.Repeat("id q[1];", 16) + "x q[1];", 1},
		{"x q[1];" + strings.Repeat("id q[1];", 15) + "x q[1];", 0},
		{"x q[0];barrier q;" + strings.Repeat("h q[1];", 16) + "barrier q; x q[0];", 1},
		{"x q[0];" + strings.Repeat("h q[1];", 16) + "x q[0];", 0},
	} {
		r := scan(t, tc.body, "")
		if count(r, "IDLE001") != tc.want {
			t.Errorf("%s got %+v", tc.body, r.Findings)
		}
	}
}
func TestRedundancyHasUnitaryEvidence(t *testing.T) {
	for _, tc := range []struct {
		body string
		want bool
	}{
		{"x q[0]; x q[0];", true}, {"z q[0]; x q[0]; z q[0]; x q[0];", true},
		{"h q[0];h q[1];h q[0];", true}, {"rx(pi/3) q[1];rx(-pi/3) q[1];", true},
		{"h q[0];cx q[0],q[1];h q[0];", false}, {"z q[0]; s q[0];", false},
		{"x q[0];reset q[0];x q[0];", false}, {"x q[0];barrier q;x q[0];", false},
	} {
		r := scan(t, tc.body, "")
		if (count(r, "RED001") > 0) != tc.want {
			t.Errorf("%s got %+v", tc.body, r.Findings)
		}
	}
}
func TestResidualEvidence(t *testing.T) {
	r := scan(t, "h q[0];\ncx q[0],q[1];", "")
	if count(r, "ENT001") != 2 || count(r, "RES001") != 2 {
		t.Fatal(r)
	}
	for _, f := range r.Findings {
		if f.Line != 5 || f.Confidence != "high" {
			t.Error(f)
		}
	}
	r = scan(t, "h q[0];cx q[0],q[1];cx q[0],q[1];h q[0];", "")
	if count(r, "ENT001") != 0 || count(r, "RES001") != 0 {
		t.Error(r)
	}
	r = scan(t, "opaque device a; device q[1];", "")
	if r.Status != "uncertain" || len(r.Limits) == 0 {
		t.Error(r)
	}
	r = scan(t, "h q[0];cx q[0],q[1];c=measure q;", "")
	if len(r.Findings) != 0 || len(r.Skipped) == 0 {
		t.Error(r)
	}
}
func TestBroadcastRedundancyFindsEachWire(t *testing.T) {
	r := scan(t, "h q; h q;", "")
	if count(r, "RED001") != 4 {
		t.Fatal(r.Findings)
	}
}

func TestLongIdentityWindows(t *testing.T) {
	for _, tc := range []struct {
		body string
		want int
	}{
		{strings.Repeat("t q[0];", 8), 1},
		{strings.Repeat("rx(pi/6) q[1];", 12), 1},
		{strings.Repeat("rx(pi/6) q[1];", 11), 0},
		{strings.Repeat("cp(2*pi/9) q[0],q[1];", 9), 1},
		{strings.Repeat("cp(2*pi/9) q[0],q[1];", 8), 0},
	} {
		if got := count(scan(t, tc.body, ""), "RED001"); got != tc.want {
			t.Errorf("%s got %d, want %d", tc.body, got, tc.want)
		}
	}
}
func TestRegisterDiagnostic(t *testing.T) {
	_, err := qasm.Parse(header + "x q[4];")
	r := audit.Invalid("case.qasm", err)
	if count(r, "REG001") != 1 || r.Findings[0].Line != 4 || r.Status != "findings" {
		t.Fatal(r)
	}
}
