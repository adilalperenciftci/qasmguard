// Package audit collects evidence for local circuit review.
package audit

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/adilalperenciftci/qasmguard/internal/compare"
	"github.com/adilalperenciftci/qasmguard/internal/qasm"
	"github.com/adilalperenciftci/qasmguard/internal/sim"
)

type Rule struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Level       string `json:"level"`
	Description string `json:"description"`
	Publication string `json:"publication"`
	URL         string `json:"url"`
}

var Rules = []Rule{
	{"EQ001", "Circuit mismatch", "error", "Compare unitary action under one common phase and a wire permutation. Check terminal readout destinations. Review the changed interval against the source. Intent is unknown.", "Burgholzer and Wille, Advanced Equivalence Checking for Quantum Circuits (2020)", "https://arxiv.org/abs/2004.08420"},
	{"RES001", "Residual state", "warning", "An unmeasured wire has final P(1) above 1e-9 from the all-zero input. Confirm that it is an intended output or uncompute it before disposal.", "Rand et al., ReQWIRE (2018)", "https://arxiv.org/abs/1901.10118"},
	{"ENT001", "Entangled output", "warning", "The one-wire reduced state has purity below 1 - 1e-9 on a pure branch. Check any wire used as scratch space before discarding it.", "Rand et al., ReQWIRE (2018)", "https://arxiv.org/abs/1901.10118"},
	{"XT001", "Repeated neighboring pairs", "warning", "Two disjoint coupling edges linked by a third edge carry two-qubit gates in at least four successive inferred layers. Check placement and timing. A coupling map is required.", "Harper et al., Crosstalk Attacks and Defence in a Shared Quantum Computing Environment (2024)", "https://arxiv.org/abs/2402.02753"},
	{"REG001", "Wire outside allocation", "error", "A quantum register is undeclared or an index is outside its declared width. Correct the declaration or operand before analysis.", "Cross et al., Open Quantum Assembly Language (2017)", "https://arxiv.org/abs/1707.03429"},
	{"IDLE001", "Long idle interval", "note", "Review a gap of at least 16 inferred layers, 16 identity slots, or an explicit delay of at least 1 us or 1000 dt. Hardware time per layer is unknown.", "Smith et al., Error Mitigation in Quantum Computers through Instruction Scheduling (2021)", "https://arxiv.org/abs/2105.01760"},
	{"RED001", "Canceling gates", "note", "A short sequence on one or two wires is the identity up to phase. Check for deliberate echoes, padding or compiler artifacts.", "Nam et al., Automated optimization of large quantum circuits with continuous parameters (2018)", "https://www.nature.com/articles/s41534-018-0072-4"},
}

func Lookup(id string) (Rule, bool) {
	for _, r := range Rules {
		if r.ID == strings.ToUpper(id) {
			return r, true
		}
	}
	return Rule{}, false
}

type Finding struct {
	Rule        string `json:"rule"`
	Level       string `json:"level"`
	File        string `json:"file"`
	Line        int    `json:"line"`
	EndLine     int    `json:"end_line,omitempty"`
	Message     string `json:"message"`
	Publication string `json:"publication"`
	URL         string `json:"url"`
	Confidence  string `json:"confidence"`
}
type Report struct {
	Command    string          `json:"command"`
	File       string          `json:"file"`
	Source     string          `json:"source,omitempty"`
	Status     string          `json:"status"`
	Qubits     int             `json:"qubits"`
	Findings   []Finding       `json:"findings"`
	Skipped    []string        `json:"skipped,omitempty"`
	Limits     []string        `json:"limits,omitempty"`
	Comparison *compare.Result `json:"comparison,omitempty"`
}

func base(cmd, file string, n int) Report {
	return Report{Command: cmd, File: file, Qubits: n, Status: "no_findings", Findings: []Finding{}}
}
func (r *Report) add(id, confidence string, at qasm.Position, end int, msg string) {
	rule, _ := Lookup(id)
	if at.File == "" || at.File == "<input>" {
		at.File = r.File
	}
	if end <= at.Line {
		end = 0
	}
	r.Findings = append(r.Findings, Finding{id, rule.Level, at.File, max(1, at.Line), end, msg, rule.Publication, rule.URL, confidence})
	r.Status = "findings"
}
func Invalid(file string, err error) Report {
	r := base("scan", file, 0)
	var e *qasm.Error
	if errors.As(err, &e) && e.Register {
		r.add("REG001", "high", e.Position, 0, e.Message)
		r.Skipped = []string{"analysis stopped at the invalid operand"}
	} else {
		r.Status = "error"
		r.Limits = []string{err.Error()}
	}
	return r
}
func Scan(file string, c *qasm.Circuit, g Graph) Report {
	r := base("scan", file, c.N)
	if g == nil {
		r.Skipped = append(r.Skipped, "XT001 needs --coupling")
	}
	schedule(&r, c, g)
	redundant(&r, c)
	wires, err := sim.Final(c)
	if err != nil {
		r.Limits = append(r.Limits, "RES001 and ENT001 uncertain: "+err.Error())
	} else {
		for i, w := range wires {
			if w.Last < 0 {
				continue
			}
			at := c.Ops[w.Last].Position
			name := c.Label(i)
			if w.One > 1e-9 {
				r.add("RES001", "high", at, 0, fmt.Sprintf("%s remains unmeasured with P(1) = %.8g. Check whether it is an output.", name, min(1, w.One)))
			}
			if w.Entangled > 1e-9 {
				r.add("ENT001", "high", at, 0, fmt.Sprintf("%s is entangled in pure branches of total weight %.8g. Minimum purity %.8g.", name, min(1, w.Entangled), w.MinPurity))
			}
		}
	}
	if len(r.Limits) > 0 {
		r.Status = "uncertain"
	}
	slices.SortStableFunc(r.Findings, func(a, b Finding) int {
		if a.File != b.File {
			return strings.Compare(a.File, b.File)
		}
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		return strings.Compare(a.Rule, b.Rule)
	})
	return r
}
func Diff(src, dst string, a, b *qasm.Circuit, opt compare.Options) Report {
	r := base("diff", dst, b.N)
	r.Source = src
	cmp := compare.Compare(a, b, opt)
	r.Comparison = &cmp
	r.Status = cmp.Status
	if cmp.Status == "different" {
		at := qasm.Position{File: dst, Line: 1}
		end := 0
		msg := cmp.Reason + "."
		if ch := cmp.Change; ch != nil {
			at.Line = ch.Line
			end = ch.EndLine
			if ch.File != "" {
				at.File = ch.File
			}
			if ch.First > 0 {
				if ch.Operation == "source gates removed" {
					msg += fmt.Sprintf(" Source gates %d-%d were removed near compiled gate %d.", ch.SourceFirst, ch.SourceLast, ch.First)
				} else if ch.First == ch.Last {
					msg += fmt.Sprintf(" Review compiled gate %d (%s).", ch.First, ch.Operation)
				} else {
					msg += fmt.Sprintf(" Review compiled gates %d-%d, starting with %s.", ch.First, ch.Last, ch.Operation)
				}
			} else if ch.Operation == "source gates removed" {
				msg += fmt.Sprintf(" Source gates %d-%d were removed.", ch.SourceFirst, ch.SourceLast)
			}
		}
		r.add("EQ001", "high", at, end, msg)
		r.Status = "different"
	} else if cmp.Status == "uncertain" {
		r.Limits = []string{cmp.Reason}
	}
	return r
}
