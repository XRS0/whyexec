// Command whyexec traces a Unix executable and its interpreters without running it.
package main

import (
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
  whyexec --demo
  whyexec --html NAME > report.html
  whyexec --demo --html > example.html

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
	name := fs.Arg(0)
	in := inspector{dirs: filepath.SplitList(os.Getenv("PATH")), probe: probeFile}
	if *demo {
		in = example()
		name = "poetry"
	}
	if *html {
		result := in.explain(name)
		if err := writeHTML(out, result.web(*demo)); err != nil {
			fmt.Fprintln(errOut, "whyexec:", err)
			return 2
		}
		if *demo {
			return 0
		}
		return result.code
	}
	if *demo {
		style := terminalStyle(out)
		fmt.Fprintf(out, "%sDEMO  ·  after a Python upgrade%s\n", style.gray, style.reset)
		in.trace(name, out)
		return 0
	}
	return in.trace(name, out)
}

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func example() inspector {
	const bin = "/home/demo/.local/bin"
	const venv = "/home/demo/.local/share/uv/tools/poetry/bin"
	files := map[string]node{
		bin + "/poetry":  {link: venv + "/poetry"},
		venv + "/poetry": {header: func() ([]byte, error) { return []byte("#!" + venv + "/python\n"), nil }},
		venv + "/python": {link: "/opt/python/3.12/bin/python3.12"},
	}
	return inspector{dirs: []string{bin}, probe: func(path string) (node, error) {
		n, ok := files[path]
		if !ok {
			return node{}, os.ErrNotExist
		}
		return n, nil
	}}
}
