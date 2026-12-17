package compare

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/adilalperenciftci/qasmguard/internal/qasm"
)

func testProgram(t *testing.T, n int, s string) *qasm.Circuit {
	t.Helper()
	c, err := qasm.Parse(fmt.Sprintf("OPENQASM 3;\nqubit[%d] q;\nbit[%d] c;\n", n, n) + s)
	if err != nil {
		t.Fatal(err)
	}
	return c
}
func check(t *testing.T, n int, a, b string) Result {
	t.Helper()
	return Compare(testProgram(t, n, a), testProgram(t, n, b), Options{Seed: 42})
}
func TestCommonPhaseAcrossColumns(t *testing.T) {
	for _, tc := range []struct{ a, b, status string }{
		{"", "z q[0];", "different"},
		{"x q[1];", "rx(pi) q[1];", "equivalent"},
		{"", "gphase(.31);", "equivalent"},
		{"h q[1];", "u2(0,pi) q[1];", "equivalent"},
		{"cx q[0],q[1];", "h q[1]; cz q[0],q[1]; h q[1];", "equivalent"},
		{"swap q[0],q[2];", "cx q[2],q[0]; cx q[0],q[2]; cx q[2],q[0];", "equivalent"},
		{"h q[0];cx q[0],q[2];", "h q[1];cx q[1],q[0];", "equivalent"},
		{"c=measure q;", "c[0]=measure q[0];", "different"},
		{"h q[0];c=measure q;", "h q[2];c=measure q;", "different"},
		{"h q[0];c=measure q;", "h q[2];c[0]=measure q[2]; c[1]=measure q[0]; c[2]=measure q[1];", "equivalent"},
		{"h q[1];c[1]=measure q[1];x q[0];", "x q[0];h q[1];c[1]=measure q[1];", "equivalent"},
		{"reset q[1];", "", "uncertain"},
		{"c=measure q; h q[0];", "", "uncertain"},
		{"opaque k a; k q[0];", "", "uncertain"},
		{"if(c[0]) h q[0];", "", "uncertain"},
	} {
		r := check(t, 3, tc.a, tc.b)
		if r.Status != tc.status {
			t.Errorf("%s vs %s got %+v", tc.a, tc.b, r)
		}
	}
}
func TestInsertedGateRange(t *testing.T) {
	r := check(t, 2, "h q[0];\ncx q[0],q[1];\nh q[1];", "h q[0];\ncx q[0],q[1];\nz q[1];\nh q[1];")
	if r.Status != "different" || r.Method != "full unitary" || r.Change == nil || r.Change.First != 3 || r.Change.Last != 3 || r.Change.Line != 6 || !strings.Contains(r.Change.Operation, "z q[1]") {
		t.Fatal(r, r.Change)
	}
}

func TestChangedRangeTrimsEquivalentDecompositions(t *testing.T) {
	a := "h q[0]; cx q[0],q[1]; c=measure q;"
	b := "z q[0];\nry(pi/2) q[0];\nx q[1];\nh q[1];\ncz q[0],q[1];\nh q[1];\nc=measure q;"
	r := check(t, 2, a, b)
	if r.Status != "different" || r.Change == nil || r.Change.First != 3 || r.Change.Last != 3 || r.Change.Line != 6 {
		t.Fatal(r, r.Change)
	}
}

func TestRemovedGateRange(t *testing.T) {
	r := check(t, 2, "x q[0]; h q[1]; cx q[0],q[1]; c=measure q;", "x q[0]; cx q[0],q[1]; c=measure q;")
	if r.Status != "different" || r.Change == nil || r.Change.SourceFirst != 2 || r.Change.SourceLast != 2 || r.Change.Operation != "source gates removed" {
		t.Fatal(r, r.Change)
	}
}
func TestLargeRandomizedAndRenamed(t *testing.T) {
	a := "h q[7]; cx q[7],q[2]; ry(.51) q[0];"
	b := "u2(0,pi) q[1]; h q[4];cz q[1],q[4];h q[4];ry(.51) q[8];gphase(.77);"
	r := check(t, 9, a, b)
	if r.Status != "probably_equivalent" || r.Trials != 16 || r.Seed != 42 || len(r.Mapping) != 9 || r.Mapping[7] != 1 || r.Mapping[2] != 4 || r.Mapping[0] != 8 {
		t.Fatalf("%+v", r)
	}
	if math.Abs(r.Upper95-.17074972298248092) > 1e-10 {
		t.Fatal(r.Upper95)
	}
	r = check(t, 9, a, b+"x q[1];")
	if r.Status != "different" {
		t.Fatalf("%+v", r)
	}
}
func TestPinnedMapPreventsRelabeling(t *testing.T) {
	a := testProgram(t, 2, "x q[0];")
	b := testProgram(t, 2, "x q[1];")
	if r := Compare(a, b, Options{Mapping: []int{0, 1}}); r.Status != "different" {
		t.Fatal(r)
	}
	if r := Compare(a, b, Options{Mapping: []int{1, 0}}); r.Status != "equivalent" || !slices.Equal(r.Mapping, []int{1, 0}) {
		t.Fatal(r)
	}
	if r := Compare(a, b, Options{Mapping: []int{0, 0}}); r.Status != "uncertain" {
		t.Fatal(r)
	}
}
func TestLimits(t *testing.T) {
	if r := check(t, 21, "", ""); r.Status != "uncertain" {
		t.Fatal(r)
	}
	if r := Compare(testProgram(t, 1, ""), testProgram(t, 2, ""), Options{}); r.Status != "different" {
		t.Fatal(r)
	}
}
