package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func cli(t *testing.T, want int, args ...string) string {
	t.Helper()
	var out, stderr bytes.Buffer
	status := run(args, &out, &stderr)
	if status != want {
		t.Fatalf("%v: exit %d, wanted %d\n%s\n%s", args, status, want, out.String(), stderr.String())
	}
	return out.String()
}
func TestCommands(t *testing.T) {
	s := cli(t, 1, "scan", "examples/residual.qasm")
	for _, part := range []string{"RES001", ":7", "anc[0]", "0.5", "ReQWIRE", "high"} {
		if !strings.Contains(s, part) {
			t.Error(s, part)
		}
	}
	cli(t, 0, "scan", "examples/bell.qasm", "--coupling", "examples/line.json")
	cli(t, 0, "diff", "examples/bell.qasm", "examples/bell.qasm")
	s = cli(t, 1, "diff", "examples/bell.qasm", "test/testdata/diff/compiled.qasm")
	if !strings.Contains(s, "EQ001") || !strings.Contains(s, "x q[1]") || !strings.Contains(s, ":6") {
		t.Error(s)
	}
	s = cli(t, 0, "explain", "XT001")
	if !strings.Contains(s, "Harper") || !strings.Contains(s, "--coupling") {
		t.Error(s)
	}
	cli(t, 2, "explain", "unknown")
	cli(t, 2, "scan", "absent.qasm")
	cli(t, 2, "scan", "--bad")
	cli(t, 2, "scan", "examples/bell.qasm", "--coupling", "examples/bell.qasm")
	cli(t, 2, "diff", "examples/bell.qasm", "examples/bell.qasm", "--map", "0,0")
	cli(t, 2, "scan", "--format", "xml", "examples/bell.qasm")
	cli(t, 2, "diff", "examples/bell.qasm", "examples/bell.qasm", "--atol", "NaN")
	cli(t, 0, "diff", "examples/bell.qasm", "examples/bell.qasm", "--atol", "1e-5")
	cli(t, 0, "--help")
}
func TestJSONAndSARIF(t *testing.T) {
	var result struct {
		Status   string
		Findings []struct {
			Rule, File, URL, Confidence string
			Line                        int
		}
	}
	s := cli(t, 1, "scan", "--format=json", "examples/residual.qasm")
	if err := json.Unmarshal([]byte(s), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Findings) != 1 || result.Findings[0].Rule != "RES001" || result.Findings[0].Line != 7 {
		t.Fatal(s)
	}
	s = cli(t, 1, "diff", "examples/bell.qasm", "test/testdata/diff/compiled.qasm", "--format", "sarif")
	var sarif struct {
		Version string
		Runs    []struct {
			Tool struct {
				Driver struct {
					Name  string
					Rules []struct{ ID string }
				}
			}
			Results []struct {
				RuleID     string
				Properties struct{ Confidence, Publication string }
				Locations  []struct {
					PhysicalLocation struct {
						Region           struct{ StartLine int }
						ArtifactLocation struct{ URI string }
					}
				}
			}
		}
	}
	if err := json.Unmarshal([]byte(s), &sarif); err != nil {
		t.Fatal(err)
	}
	if sarif.Version != "2.1.0" || len(sarif.Runs) != 1 || sarif.Runs[0].Tool.Driver.Name != "qasmguard" || len(sarif.Runs[0].Results) != 1 {
		t.Fatal(s)
	}
	f := sarif.Runs[0].Results[0]
	if f.RuleID != "EQ001" || f.Properties.Confidence == "" || f.Properties.Publication == "" || len(f.Locations) != 1 || f.Locations[0].PhysicalLocation.Region.StartLine != 6 || f.Locations[0].PhysicalLocation.ArtifactLocation.URI != "test/testdata/diff/compiled.qasm" {
		t.Fatal(s)
	}
}
func TestUnknownAndInvalid(t *testing.T) {
	file := filepath.Join(t.TempDir(), "input with space.qasm")
	for _, ex := range []struct {
		src, part string
		status    int
	}{
		{"OPENQASM 3; qubit[21] q; h q;", "uncertain", 3},
		{"OPENQASM 2.0; qreg q[1]; x q[1];", "REG001", 1},
		{"OPENQASM 2.0; qreg q[;", "error", 2},
	} {
		if err := os.WriteFile(file, []byte(ex.src), 0600); err != nil {
			t.Fatal(err)
		}
		s := cli(t, ex.status, "scan", file, "--json")
		if !json.Valid([]byte(s)) || !strings.Contains(s, ex.part) {
			t.Fatal(s)
		}
	}
}
