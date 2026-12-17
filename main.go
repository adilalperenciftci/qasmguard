package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/adilalperenciftci/qasmguard/internal/audit"
	"github.com/adilalperenciftci/qasmguard/internal/compare"
	"github.com/adilalperenciftci/qasmguard/internal/qasm"
)

const usage = `qasmguard scans local OpenQASM circuits.

  qasmguard scan file.qasm [--coupling map.json]
  qasmguard diff source.qasm compiled.qasm [--map 1,0] [--seed 42] [--atol 1e-8]
  qasmguard explain RULE

Use --format text, json or sarif. Flags can follow file names.
Exit codes: 0 clear or matching, 1 findings, 2 input error, 3 uncertain.
`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

type arguments struct {
	cmd, format, graph string
	files              []string
	opt                compare.Options
}

func parseArgs(args []string) (arguments, error) {
	a := arguments{cmd: args[0], format: "text"}
	for i := 1; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			a.files = append(a.files, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") {
			a.files = append(a.files, arg)
			continue
		}
		key, v, hasValue := strings.Cut(arg, "=")
		if key == "--json" || key == "--sarif" {
			if hasValue {
				return a, fmt.Errorf("unexpected value for %s", key)
			}
			a.format = key[2:]
			continue
		}
		if !hasValue {
			i++
			if i == len(args) {
				return a, fmt.Errorf("missing value for %s", key)
			}
			v = args[i]
		}
		if v == "" {
			return a, fmt.Errorf("empty value for %s", key)
		}
		switch {
		case key == "--format":
			a.format = v
		case key == "--coupling" && a.cmd == "scan":
			a.graph = v
		case key == "--atol" && a.cmd == "diff":
			tol, err := strconv.ParseFloat(v, 64)
			if err != nil || !compare.ValidTolerance(tol) {
				return a, fmt.Errorf("--atol needs a value between 1e-12 and 1e-3")
			}
			a.opt.Tolerance = tol
		case key == "--seed" && a.cmd == "diff":
			seed, err := strconv.ParseUint(v, 10, 64)
			if err != nil || seed == 0 {
				return a, fmt.Errorf("seed must be a positive integer")
			}
			a.opt.Seed = seed
		case key == "--map" && a.cmd == "diff":
			for _, s := range strings.Split(v, ",") {
				i, err := strconv.Atoi(s)
				if err != nil {
					return a, fmt.Errorf("invalid wire index %q", s)
				}
				a.opt.Mapping = append(a.opt.Mapping, i)
			}
		default:
			return a, fmt.Errorf("unknown option %s", key)
		}
	}
	if a.format != "text" && a.format != "json" && a.format != "sarif" {
		return a, fmt.Errorf("unknown format %q", a.format)
	}
	n := map[string]int{"scan": 1, "explain": 1, "diff": 2}[a.cmd]
	if n == 0 || len(a.files) != n {
		return a, fmt.Errorf("invalid command or argument count")
	}
	return a, nil
}
func readGraph(path string) (audit.Graph, error) {
	if path == "" {
		return nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 1<<20 {
		return nil, fmt.Errorf("coupling map exceeds 1 MiB")
	}
	return audit.ParseGraph(data)
}

func run(args []string, out, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	if args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		fmt.Fprint(out, usage)
		return 0
	}
	a, err := parseArgs(args)
	if err != nil {
		fmt.Fprintln(stderr, err)
		fmt.Fprint(stderr, usage)
		return 2
	}
	file := a.files[0]
	if a.cmd == "explain" {
		rule, ok := audit.Lookup(file)
		if !ok {
			fmt.Fprintf(stderr, "unknown rule %q\n", file)
			return 2
		}
		if err := explain(out, a.format, rule); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		return 0
	}
	graph, err := readGraph(a.graph)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	var report audit.Report
	src, err := qasm.Read(file)
	if err != nil {
		report = audit.Invalid(file, err)
		report.Command = a.cmd
	} else if a.cmd == "scan" {
		report = audit.Scan(file, src, graph)
	} else {
		if a.opt.Mapping != nil && !compare.ValidMapping(a.opt.Mapping, src.N) {
			fmt.Fprintln(stderr, "--map must list each destination wire once")
			return 2
		}
		dst, err := qasm.Read(a.files[1])
		if err != nil {
			report = audit.Invalid(a.files[1], err)
			report.Command = "diff"
			report.Source = file
		} else {
			report = audit.Diff(file, a.files[1], src, dst, a.opt)
		}
	}
	if err := render(out, a.format, report); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	switch report.Status {
	case "error":
		return 2
	case "uncertain":
		return 3
	case "different", "findings":
		return 1
	default:
		return 0
	}
}
