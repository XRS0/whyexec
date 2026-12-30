// Command whyexec traces a Unix executable and its interpreters without running it.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"unicode"
)

const usage = `whyexec — trace a command without executing it

Usage:
  whyexec NAME
  whyexec ./path/to/script
  whyexec --demo [--all]
  whyexec --all --json NAME
  whyexec --path /opt/bin:/usr/bin NAME
  whyexec --html NAME > report.html
  whyexec --demo --html > example.html

--all   trace each matching PATH entry, including skipped and shadowed copies
--path  override PATH for this trace and any /usr/bin/env dispatch
--json  write a single structured report (exclusive with --html)
Searches PATH for names and follows symlinks, #! and /usr/bin/env NAME.
Use -- before a name starting with a dash.
Exit: 0 no obvious problem, 1 broken chain, 2 unknown format or input error.
`

// A path read from a script may contain terminal control characters.
func visible(s string) string {
	for _, r := range s {
		if !unicode.IsPrint(r) {
			q := strconv.Quote(s)
			return q[1 : len(q)-1]
		}
	}
	return s
}

func run(args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("whyexec", flag.ContinueOnError)
	fs.SetOutput(errOut)
	fs.Usage = func() { fmt.Fprint(errOut, usage) }
	html := fs.Bool("html", false, "write a standalone HTML report to stdout")
	demo := fs.Bool("demo", false, "show a synthetic broken Python launcher")
	all := fs.Bool("all", false, "trace every matching PATH entry")
	machine := fs.Bool("json", false, "write one structured JSON report")
	path, defined := os.LookupEnv("PATH")
	override := false
	fs.Func("path", "override the search path", func(s string) error { path, defined, override = s, true, true; return nil })
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if (*demo && fs.NArg() != 0) || (!*demo && (fs.NArg() != 1 || fs.Arg(0) == "")) {
		fs.Usage()
		return 2
	}
	fail := func(err error) int { fmt.Fprintln(errOut, "whyexec:", err); return 2 }
	if *machine && *html {
		return fail(errors.New("--json and --html require separate invocations"))
	}
	if *demo && override {
		return fail(errors.New("--demo uses a fixed PATH"))
	}
	name := fs.Arg(0)
	dirs := filepath.SplitList(path)
	if defined && path == "" {
		dirs = []string{"."}
	}
	in := inspector{dirs: dirs, probe: probeFile}
	if *demo {
		in = example()
		name = "poetry"
	}
	report := in.inspect(name, *all)
	var err error
	switch {
	case *machine:
		err = report.json(out, *demo)
	case *html:
		err = writeHTML(out, report.web(*demo))
	default:
		err = report.render(out, *demo)
	}
	if err != nil {
		return fail(err)
	}
	if *demo {
		return 0
	}
	return report.primary().code
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func example() inspector {
	const bin = "/home/demo/.local/bin"
	const venv = "/home/demo/.local/share/uv/tools/poetry/bin"
	files := map[string]node{
		bin + "/poetry":     {link: venv + "/poetry"},
		venv + "/poetry":    {header: func() ([]byte, error) { return []byte("#!" + venv + "/python\n"), nil }},
		venv + "/python":    {link: "/opt/python/3.12/bin/python3.12"},
		"/srv/tools/poetry": {problem: "execute access denied"},
		"/usr/bin/poetry":   {header: func() ([]byte, error) { return []byte("#!/usr/bin/python3\n"), nil }},
		"/usr/bin/python3":  {header: func() ([]byte, error) { return []byte("\x7fELF"), nil }},
	}
	return inspector{dirs: []string{bin, "/srv/tools", "/usr/bin"}, probe: func(path string) (node, error) {
		n, ok := files[path]
		if !ok {
			return node{}, os.ErrNotExist
		}
		return n, nil
	}}
}
