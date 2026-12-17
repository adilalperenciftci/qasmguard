package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/adilalperenciftci/qasmguard/internal/audit"
)

func encode(out io.Writer, value any) error {
	e := json.NewEncoder(out)
	e.SetIndent("", "  ")
	e.SetEscapeHTML(false)
	return e.Encode(value)
}
func explain(out io.Writer, format string, rule audit.Rule) error {
	switch format {
	case "json":
		return encode(out, rule)
	case "sarif":
		return sarif(out, audit.Report{Command: "explain", Status: "explained"}, []audit.Rule{rule})
	}
	_, err := fmt.Fprintf(out, "%s  %s\n%s\n", rule.ID, rule.Title, rule.Description)
	if rule.ID == "XT001" {
		fmt.Fprintln(out, "Use --coupling map.json with zero-based undirected edges.")
	}
	fmt.Fprintf(out, "%s\n%s\n", rule.Publication, rule.URL)
	return err
}
func render(out io.Writer, format string, r audit.Report) error {
	switch format {
	case "json":
		return encode(out, r)
	case "sarif":
		return sarif(out, r, audit.Rules)
	}
	var s strings.Builder
	label := strings.ReplaceAll(r.Status, "_", " ")
	fmt.Fprintf(&s, "qasmguard %s  |  %s", r.Command, label)
	if r.Qubits > 0 {
		fmt.Fprintf(&s, "  |  %d qubits", r.Qubits)
	}
	s.WriteByte('\n')
	if r.Source != "" {
		fmt.Fprintf(&s, "Source    %s\nCompiled  %s\n", r.Source, r.File)
	} else {
		fmt.Fprintf(&s, "File  %s\n", r.File)
	}
	if cmp := r.Comparison; cmp != nil {
		fmt.Fprintf(&s, "Method    %s", cmp.Method)
		if cmp.Columns > 0 {
			fmt.Fprintf(&s, "  |  %d columns", cmp.Columns)
		}
		if cmp.Trials > 0 {
			fmt.Fprintf(&s, "  |  %d trials  |  seed %d\n95%% upper bound on random-input mismatch probability: %.2f%%", cmp.Trials, cmp.Seed, 100*cmp.Upper95)
		}
		s.WriteByte('\n')
		if cmp.Tolerance != 0 {
			if cmp.MaxError > 0 || cmp.Columns > 0 || cmp.Trials > 0 {
				metric := "Max L2"
				if cmp.Method == "state witnesses" {
					metric = "Pilot L2"
				}
				fmt.Fprintf(&s, "%-10s%.4g  |  tolerance %.4g\n", metric, cmp.MaxError, cmp.Tolerance)
			} else {
				fmt.Fprintf(&s, "Tolerance %.4g\n", cmp.Tolerance)
			}
		}
		if cmp.Mapping != nil {
			fmt.Fprintf(&s, "Map       %v  (source to compiled)\n", cmp.Mapping)
		}
		if len(r.Findings) == 0 && len(r.Limits) == 0 {
			fmt.Fprintf(&s, "%s.\n", cmp.Reason)
		}
	}
	for _, f := range r.Findings {
		rule, _ := audit.Lookup(f.Rule)
		fmt.Fprintf(&s, "\n%s:%d", f.File, f.Line)
		if f.EndLine > f.Line {
			fmt.Fprintf(&s, "-%d", f.EndLine)
		}
		fmt.Fprintf(&s, "  %s  %s  [%s]\n  %s\n  %s\n", f.Rule, rule.Title, f.Confidence, f.Message, f.Publication)
	}
	for _, v := range r.Skipped {
		fmt.Fprintf(&s, "\nSkipped  %s\n", v)
	}
	for _, v := range r.Limits {
		fmt.Fprintf(&s, "\n%s  %s\n", label, v)
	}
	_, err := io.WriteString(out, s.String())
	return err
}

type object = map[string]any

func artifact(file string) string {
	path := filepath.ToSlash(file)
	u := url.URL{Path: path}
	if filepath.IsAbs(file) {
		u.Scheme = "file"
		if !strings.HasPrefix(path, "/") {
			u.Path = "/" + path
		}
	}
	return u.String()
}
func sarif(out io.Writer, r audit.Report, rules []audit.Rule) error {
	desc, results, notes := []object{}, []object{}, []object{}
	for _, rule := range rules {
		desc = append(desc, object{"id": rule.ID, "shortDescription": object{"text": rule.Title},
			"fullDescription": object{"text": rule.Description}, "helpUri": rule.URL,
			"help":                 object{"text": rule.Description + " " + rule.Publication},
			"defaultConfiguration": object{"level": rule.Level}})
	}
	for _, f := range r.Findings {
		region := object{"startLine": f.Line}
		if f.EndLine > 0 {
			region["endLine"] = f.EndLine
		}
		location := object{"artifactLocation": object{"uri": artifact(f.File)}, "region": region}
		results = append(results, object{"ruleId": f.Rule, "level": f.Level, "message": object{"text": f.Message},
			"locations":  []object{{"physicalLocation": location}},
			"properties": object{"confidence": f.Confidence, "publication": f.Publication, "url": f.URL}})
	}
	for _, s := range r.Skipped {
		notes = append(notes, object{"level": "note", "message": object{"text": s}})
	}
	for _, s := range r.Limits {
		notes = append(notes, object{"level": "warning", "message": object{"text": s}})
	}
	run := object{"tool": object{"driver": object{"name": "qasmguard", "rules": desc}},
		"results": results, "properties": object{"status": r.Status, "comparison": r.Comparison},
		"invocations": []object{{"executionSuccessful": r.Status != "error" && r.Status != "uncertain", "toolExecutionNotifications": notes}}}
	return encode(out, object{"version": "2.1.0", "$schema": "https://json.schemastore.org/sarif-2.1.0.json", "runs": []object{run}})
}
