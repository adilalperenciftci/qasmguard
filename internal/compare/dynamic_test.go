package compare

import (
	"strings"
	"testing"
)

func TestReadoutWitnessAfterFeedback(t *testing.T) {
	a := "h q[0];c[0]=measure q[0];if(c[0]) x q[1];c[1]=measure q[1];"
	b := "h q[0];c[0]=measure q[0];x q[1];if(c[0]) x q[1];c[1]=measure q[1];"
	r := check(t, 2, a, b)
	if r.Status != "different" || r.Change == nil || r.Change.First != 2 || !strings.Contains(r.Reason, "probability") {
		t.Fatalf("%+v", r)
	}
}
func TestMatchingHistogramsAreInconclusive(t *testing.T) {
	a := "h q[0]; c[0]=measure q[0]; reset q[0]; c[1]=measure q[1];"
	b := "h q[1]; c[0]=measure q[1]; reset q[1]; c[1]=measure q[0];"
	if r := check(t, 2, a, b); r.Status != "uncertain" {
		t.Fatal(r)
	}
	if r := check(t, 2, a, a+"z q[0];"); r.Status != "uncertain" {
		t.Fatal(r)
	}
}
func TestReadoutOverwriteWitness(t *testing.T) {
	a := "c[0]=measure q[0]; reset q[1]; c[0]=measure q[1];"
	b := "c[0]=measure q[0]; reset q[1]; x q[1]; c[0]=measure q[1];"
	if r := check(t, 2, a, b); r.Status != "different" {
		t.Fatal(r)
	}
}
func TestResetWitnessNeedsANonzeroInput(t *testing.T) {
	a := "reset q[0]; c[0]=measure q[0];"
	b := "c[0]=measure q[0];"
	if r := check(t, 1, a, b); r.Status != "different" {
		t.Fatal(r)
	}
}
