// Command whyexec traces a Unix executable and its interpreters without running it.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
)

const usage = `whyexec — trace a command without executing it

Usage:
  whyexec NAME
  whyexec ./path/to/script
  whyexec --demo

Searches PATH for names and follows symlinks, #! and /usr/bin/env NAME.
Use -- before a name starting with a dash.
Exit: 0 no obvious problem, 1 broken chain, 2 unknown format or input error.
`

// A path read from a script may contain terminal control characters.
func visible(s string) string {
	q := strconv.Quote(s)
	return q[1 : len(q)-1]
}

func run(args []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("whyexec", flag.ContinueOnError)
	fs.SetOutput(errOut)
	fs.Usage = func() { fmt.Fprint(errOut, usage) }
	demo := fs.Bool("demo", false, "show a synthetic broken Python launcher")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if *demo {
		if fs.NArg() != 0 {
			fs.Usage()
			return 2
		}
		fmt.Fprintln(out, "DEMO  ·  after a Python upgrade")
		example().trace("poetry", out)
		return 0
	}
	if fs.NArg() != 1 || fs.Arg(0) == "" {
		fs.Usage()
		return 2
	}
	path, _ := os.LookupEnv("PATH")
	return inspector{dirs: filepath.SplitList(path), probe: probeFile}.trace(fs.Arg(0), out)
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
