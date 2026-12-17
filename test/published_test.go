package test

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/adilalperenciftci/qasmguard/internal/compare"
	"github.com/adilalperenciftci/qasmguard/internal/qasm"
)

// These pairs are supplied by the benchmark. We have no independent label
// for their exact equivalence. Keep them separate from known rewrites.
func TestPublishedPairs(t *testing.T) {
	const root = "testdata/qasmbench"
	files, err := filepath.Glob(root + "/compiled/*_transpiled.qasm")
	if err != nil || len(files) != 38 {
		t.Fatal(len(files), err)
	}
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	writer.Write([]string{"circuit", "default_1e-8", "relaxed_1e-5"})
	byStatus := [2]map[string]int{{}, {}}
	for _, p := range files {
		id := strings.TrimSuffix(filepath.Base(p), "_transpiled.qasm")
		dir := id
		if id == "basis_test_n4" {
			dir = "basis_trotter_n4"
		}
		src, err := qasm.Read(filepath.Join(root, "small", dir, id+".qasm"))
		if err != nil {
			t.Fatal(err)
		}
		dst, err := qasm.Read(p)
		if err != nil {
			t.Fatal(err)
		}
		row := []string{id}
		for i, tol := range []float64{compare.DefaultTolerance, 1e-5} {
			result := compare.Compare(src, dst, compare.Options{Seed: seed, Tolerance: tol})
			byStatus[i][result.Status]++
			row = append(row, result.Status)
			if result.Status == "different" || i == 1 && result.MaxError > 1e-8 {
				t.Logf("%-23s %.0e  %-22s  %-18s L2 %.6g", id, tol, result.Status, result.Method, result.MaxError)
			}
		}
		if err := writer.Write(row); err != nil {
			t.Fatal(err)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		t.Fatal(err)
	}
	for i, m := range byStatus {
		t.Log(fmt.Sprintf("comparison %d: %v", i+1, m))
	}
	const file = "../docs/published-pairs.csv"
	if os.Getenv("QASMGUARD_UPDATE") == "1" {
		if err := os.WriteFile(file, buf.Bytes(), 0644); err != nil {
			t.Fatal(err)
		}
	}
	golden, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(buf.Bytes(), golden) {
		t.Fatalf("published results differ from %s: %v", file, err)
	}
}
