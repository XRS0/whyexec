package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

type match struct {
	source, selection string
	position          int
	candidate         candidate
}

type entry struct {
	match
	traceResult
}

type inspection struct {
	command string
	all     bool
	index   int
	entries []entry
}

func (in inspector) inspect(name string, all bool) inspection {
	hits, i := in.search(name, all)
	if !all {
		hits = hits[i : i+1]
		i = 0
	}
	result := inspection{command: visible(name), all: all, index: i}
	for _, hit := range hits {
		trace := in.explainCandidate(name, hit.candidate)
		// The snapshot holds only the trace, never an OS file or header reader.
		hit.candidate = candidate{}
		result.entries = append(result.entries, entry{hit, trace})
	}
	return result
}

func (r inspection) primary() traceResult { return r.entries[r.index].traceResult }

func (r traceResult) status() string {
	switch r.code {
	case 0:
		return "ok"
	case 1:
		return "broken"
	default:
		return "unknown"
	}
}

func (e entry) label() string {
	if e.position == 0 {
		return e.selection
	}
	return fmt.Sprintf("#%d · %s", e.position, e.selection)
}

// render keeps line breaks and escape sequences out of file names. The
// positions shown here correspond to PATH entries, not the number of hits.
func (r inspection) render(out io.Writer, demo bool) error {
	style := terminalStyle(out)
	if demo {
		if _, err := fmt.Fprintf(out, "%sDEMO  ·  after a Python upgrade%s\n", style.gray, style.reset); err != nil {
			return err
		}
	}
	if !r.all {
		return r.primary().writeTrace(out, style)
	}
	w := bufio.NewWriter(out)
	fmt.Fprintf(w, "%swhyexec%s  %s  ·  PATH order\n", style.bold, style.reset, r.command)
	for _, e := range r.entries {
		fmt.Fprintf(w, "\n%s%s%s  %s\n", style.bold, e.label(), style.reset, visible(e.source))
		for _, step := range e.steps {
			fmt.Fprintf(w, "  %s%-10s%s %s\n", style.gray, step.kind, style.reset, step.detail)
		}
		fmt.Fprintf(w, "  %s\n", e.summary)
	}
	return w.Flush()
}

func (r inspection) web(demo bool) webReport {
	if !r.all {
		return r.primary().web(demo)
	}
	result := webReport{Tool: "whyexec", Title: "PATH order", Context: r.command, Summary: r.primary().summary, Demo: demo,
		Columns: []string{"Entry", "Path", "Trace"}}
	for _, e := range r.entries {
		var b strings.Builder
		for _, step := range e.steps {
			fmt.Fprintf(&b, "%-10s %s\n", step.kind, step.detail)
		}
		b.WriteString(e.summary)
		result.Rows = append(result.Rows, []string{e.label(), visible(e.source), b.String()})
	}
	return result
}

func (r inspection) json(out io.Writer, demo bool) error {
	type step struct {
		Kind   string `json:"kind"`
		Detail string `json:"detail"`
	}
	type pathEntry struct {
		Position  int    `json:"position,omitempty"`
		Source    string `json:"source"`
		Selection string `json:"selection"`
		Status    string `json:"status"`
		Summary   string `json:"summary"`
		Steps     []step `json:"steps"`
	}
	doc := struct {
		Schema  string      `json:"schema"`
		Demo    bool        `json:"demo"`
		Command string      `json:"command"`
		All     bool        `json:"all"`
		Status  string      `json:"status"`
		Entries []pathEntry `json:"entries"`
	}{Schema: "whyexec/v1", Demo: demo, Command: r.command, All: r.all, Status: r.primary().status()}
	for _, e := range r.entries {
		item := pathEntry{Position: e.position, Source: visible(e.source), Selection: e.selection, Status: e.status(), Summary: e.summary}
		for _, s := range e.steps {
			item.Steps = append(item.Steps, step{s.kind, s.detail})
		}
		doc.Entries = append(doc.Entries, item)
	}
	return json.NewEncoder(out).Encode(doc)
}
