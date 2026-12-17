package audit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/adilalperenciftci/qasmguard/internal/qasm"
)

type edge struct{ a, b int }

func pair(a, b int) edge {
	if a > b {
		a, b = b, a
	}
	return edge{a, b}
}

type Graph map[edge]bool

func ParseGraph(data []byte) (Graph, error) {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || len(data) > 1<<20 {
		return nil, fmt.Errorf("expected a coupling map of up to 1 MiB")
	}
	if data[0] == '{' {
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(data, &obj); err != nil {
			return nil, err
		}
		data = obj["edges"]
		if data == nil {
			data = obj["coupling_map"]
		}
	}
	var edges [][]*int
	if err := json.Unmarshal(data, &edges); err != nil {
		return nil, fmt.Errorf("expected an array of wire pairs: %w", err)
	}
	if len(edges) == 0 {
		return nil, fmt.Errorf("empty coupling map")
	}
	g := make(Graph)
	for i, e := range edges {
		if len(e) != 2 || e[0] == nil || e[1] == nil {
			return nil, fmt.Errorf("expected two indices at edge %d", i)
		}
		x := pair(*e[0], *e[1])
		if x.a < 0 || x.a == x.b || x.b >= qasm.MaxWires {
			return nil, fmt.Errorf("invalid coupling edge %d", i)
		}
		g[x] = true
	}
	return g, nil
}

type activity struct {
	edge
	layer int
	pos   qasm.Position
}
type idle struct {
	at       qasm.Position
	duration int
	msg      string
}

func schedule(r *Report, c *qasm.Circuit, g Graph) {
	ready := make([]int, c.N)
	last := make([]int, c.N)
	for q := range last {
		last[q] = -1
	}
	waiting := make([]idle, c.N)
	events := make([]activity, 0)
	mark := func(q int, at qasm.Position, gap int, msg string) {
		if gap > waiting[q].duration {
			waiting[q] = idle{at, gap, msg}
		}
	}
	floor, maximum, depth := 0, 0, 0
	for _, o := range c.Ops {
		if o.Opaque {
			floor = maximum + 1
			continue
		}
		// A branch is a scheduling fence. Do not merge its mutually exclusive arms.
		switch o.Name {
		case "if":
			depth++
			floor = maximum + 1
			continue
		case "else":
			floor = maximum + 1
			continue
		case "end":
			depth--
			floor = maximum + 1
			continue
		}
		start := floor
		for _, q := range o.Q {
			start = max(start, ready[q])
		}
		if o.Name == "barrier" {
			for _, q := range o.Q {
				ready[q] = start
			}
			continue
		}
		finish := start + 1
		maximum = max(maximum, finish)
		for _, q := range o.Q {
			prior := ready[q]
			ready[q] = finish
			if o.Name == "delay" {
				scale := map[string]float64{"dt": 1, "ns": 1, "us": 1000, "μs": 1000, "µs": 1000, "ms": 1e6, "s": 1e9}
				if o.Params[0]*scale[o.Unit] >= 1000 {
					mark(q, o.Position, 1<<30, fmt.Sprintf("%s has an explicit delay of %.8g %s.", c.Label(q), o.Params[0], o.Unit))
				}
			}
			if depth > 0 {
				last[q] = -1
				continue
			}
			if o.Name == "id" || o.Name == "delay" || o.Name == "u0" {
				if last[q] < 0 {
					last[q] = prior
				}
				if gap := finish - last[q]; gap >= 16 {
					mark(q, o.Position, gap, fmt.Sprintf("%s waits for %d inferred layers.", c.Label(q), gap))
				}
				continue
			}
			if last[q] >= 0 {
				if gap := start - last[q]; gap >= 16 {
					mark(q, o.Position, gap, fmt.Sprintf("%s waits for %d inferred layers before %s.", c.Label(q), gap, o.Name))
				}
			}
			last[q] = finish
			if o.Name == "measure" || o.Name == "reset" {
				last[q] = -1
			}
		}
		if g != nil && depth == 0 && o.Gate() && !o.Opaque && len(o.Q) == 2 {
			e := pair(o.Q[0], o.Q[1])
			if g[e] {
				events = append(events, activity{e, start, o.Position})
			}
		}
	}
	for _, gap := range waiting {
		if gap.duration > 0 {
			r.add("IDLE001", "uncertain", gap.at, 0, gap.msg)
		}
	}
	if len(events) != 0 {
		neighbors(r, g, events)
	}
}

func neighbors(r *Report, g Graph, events []activity) {
	slices.SortStableFunc(events, func(a, b activity) int { return a.layer - b.layer })
	type key struct{ a, b edge }
	type run struct {
		count int
		start qasm.Position
	}
	prev := map[key]run{}
	prior := -2
	allowance := 4 << 20
	for len(events) > 0 {
		layer := events[0].layer
		if prior+1 != layer {
			prev = nil
		}
		current := map[key]run{}
		n := 0
		for n < len(events) && events[n].layer == layer {
			one := events[n]
			for _, two := range events[:n] {
				allowance--
				if allowance < 0 {
					r.Limits = append(r.Limits, "XT001 uncertain: too many concurrent pairs")
					return
				}
				a, b := one.edge, two.edge
				if a.a > b.a {
					a, b = b, a
				}
				if !(g[pair(a.a, b.a)] || g[pair(a.b, b.a)] || g[pair(a.a, b.b)] || g[pair(a.b, b.b)]) {
					continue
				}
				k := key{a, b}
				span := prev[k]
				if span.count == 0 {
					span.start = two.pos
				}
				span.count++
				if len(current) >= 65536 {
					r.Limits = append(r.Limits, "XT001 uncertain: too many adjacent pairs")
					return
				}
				current[k] = span
				if span.count == 4 {
					end := one.pos.Line
					if one.pos.File != span.start.File {
						end = 0
					}
					r.add("XT001", "uncertain", span.start, end, fmt.Sprintf("Edges (%d,%d) and (%d,%d) overlap in four inferred layers starting at %d. Verify the schedule.", a.a, a.b, b.a, b.b, layer-2))
				}
			}
			n++
		}
		prev = current
		prior = layer
		events = events[n:]
	}
}
