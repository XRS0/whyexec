package main

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	maxHops     = 32
	headerLimit = 4096
)

type node struct {
	link    string
	problem string
	// Defer reading until PATH selection has succeeded.
	header func() ([]byte, error)
}

type inspector struct {
	dirs  []string
	probe func(string) (node, error)
}

func probeFile(path string) (node, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return node{}, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(path)
		return node{link: target}, err
	}
	if !info.Mode().IsRegular() {
		return node{problem: "not a regular file"}, nil
	}
	if err := syscall.Access(path, 1); err != nil {
		return node{problem: "execute access denied"}, nil
	}
	return node{header: func() ([]byte, error) {
		// Never wait on a FIFO or follow a replaced final symlink.
		fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
		if err != nil {
			return nil, err
		}
		f := os.NewFile(uintptr(fd), path)
		defer f.Close()
		now, err := f.Stat()
		if err != nil {
			return nil, err
		}
		if !now.Mode().IsRegular() || !os.SameFile(now, info) {
			return nil, errors.New("file changed during inspection")
		}
		return io.ReadAll(io.LimitReader(f, headerLimit+1))
	}}, nil
}

type hop struct{ from, to string }
type candidate struct {
	path    string
	links   []hop
	file    node
	problem string
	absent  bool
}

func (in inspector) follow(path string) candidate {
	c := candidate{path: path}
	seen := make(map[string]bool)
	for {
		if seen[c.path] {
			c.problem = "symlink loop"
			return c
		}
		seen[c.path] = true
		n, err := in.probe(c.path)
		if err != nil {
			switch {
			case errors.Is(err, os.ErrNotExist), errors.Is(err, syscall.ENOTDIR):
				c.problem = "missing"
				c.absent = true
			case errors.Is(err, os.ErrPermission):
				c.problem = "access denied"
			case errors.Is(err, syscall.ELOOP):
				c.problem = "symlink loop"
			default:
				c.problem = visible(err.Error())
			}
			return c
		}
		if n.link == "" {
			c.file = n
			c.problem = n.problem
			return c
		}
		if len(c.links) >= maxHops {
			c.problem = "symlink limit exceeded"
			return c
		}
		c.links = append(c.links, hop{c.path, n.link})
		if filepath.IsAbs(n.link) {
			c.path = n.link
		} else {
			// Do not clean "..": an earlier component may itself be a symlink.
			target := n.link
			for len(target) > 2 && strings.HasPrefix(target, "./") {
				target = target[2:]
			}
			c.path = c.path[:strings.LastIndexByte(c.path, '/')+1] + target
		}
	}
}

// search retains meaningful rejections so a broken link or non-executable
// can be diagnosed. An ordinary absent entry contributes no evidence.
func (in inspector) search(name string, all bool) ([]match, int) {
	if strings.ContainsRune(name, '/') {
		return []match{{source: name, candidate: in.follow(name), selection: "explicit"}}, 0
	}
	var hits []match
	chosen := -1
	for i, dir := range in.dirs {
		if dir == "" {
			dir = "."
		}
		path := strings.TrimSuffix(dir, "/") + "/" + name
		c := in.follow(path)
		if c.absent && len(c.links) == 0 {
			continue
		}
		hit := match{source: path, position: i + 1, candidate: c, selection: "skipped"}
		if c.problem == "" {
			hit.selection = "shadowed"
			if chosen < 0 {
				chosen = len(hits)
				hit.selection = "selected"
			}
		}
		hits = append(hits, hit)
		if !all && chosen >= 0 {
			break
		}
	}
	if len(hits) == 0 {
		return []match{{source: name, candidate: candidate{path: name, absent: true, problem: "not found on PATH"}, selection: "missing"}}, 0
	}
	// The first rejection explains the command failure if no entry won.
	if chosen < 0 {
		chosen = 0
	}
	return hits, chosen
}

func (in inspector) find(name string) candidate {
	matches, i := in.search(name, false)
	return matches[i].candidate
}

type traceStep struct {
	kind, detail string
}

type traceResult struct {
	name    string
	steps   []traceStep
	summary string
	code    int
}

func (in inspector) trace(name string, out io.Writer) int {
	r := in.explain(name)
	if r.writeTrace(out, terminalStyle(out)) != nil {
		return 2
	}
	return r.code
}

func (r traceResult) writeTrace(dest io.Writer, style ink) error {
	out := bufio.NewWriter(dest)
	fmt.Fprintf(out, "%swhyexec%s  %s\n", style.bold, style.reset, r.name)
	for depth, step := range r.steps {
		tone := style.gray
		if step.kind == "blocked" {
			tone = style.bold
		}
		fmt.Fprintf(out, "  %s%s↳ %-10s%s %s\n", strings.Repeat("  ", depth), tone, step.kind, style.reset, step.detail)
	}
	fmt.Fprintf(out, "\n%s%s%s\n", style.bold, r.summary, style.reset)
	return out.Flush()
}

func (r traceResult) web(demo bool) webReport {
	report := webReport{
		Tool: "whyexec", Title: "Command trace", Context: r.name, Summary: r.summary, Demo: demo,
		Columns: []string{"Step", "Path or target"},
	}
	for _, s := range r.steps {
		report.Rows = append(report.Rows, []string{s.kind, s.detail})
	}
	return report
}

// The environment launcher is a side branch: check the launcher itself
// before looking for the program it would dispatch to.
func (in inspector) explain(name string) traceResult {
	return in.explainCandidate(name, in.find(name))
}

// Start with the object selected during lookup. Interpreter dispatches get
// their own normal first-match lookup, even in --all mode.
func (in inspector) explainCandidate(name string, c candidate) traceResult {
	result := traceResult{name: visible(name)}
	line := func(kind, detail string) { result.steps = append(result.steps, traceStep{kind, detail}) }
	finish := func(code int, msg string) traceResult {
		result.code = code
		result.summary = msg
		return result
	}
	scripts := make(map[string]bool)
	remaining := maxHops
	interpreter := false
	envProgram := ""
	for {
		for _, link := range c.links {
			remaining--
			if remaining < 0 {
				return finish(2, "Unknown: more than 32 transitions.")
			}
			line("symlink", visible(link.from)+" → "+visible(link.to))
		}
		if c.problem != "" {
			line("blocked", visible(c.path)+"  ·  "+c.problem)
			label := "Broken command"
			if interpreter {
				label = "Broken interpreter"
			}
			if c.absent {
				return finish(1, label+": "+visible(filepath.Base(c.path))+" is missing.")
			}
			if c.problem == "symlink limit exceeded" {
				return finish(2, "Unknown: more than 32 transitions.")
			}
			return finish(1, label+": "+c.problem+".")
		}
		line("executable", visible(c.path))
		b, err := c.file.header()
		if err != nil {
			return finish(2, "Cannot inspect header: "+visible(err.Error()))
		}
		if bin := binaryFormat(b); bin != "" {
			line("format", bin)
			if envProgram == "" {
				return finish(0, "No obvious path or interpreter problem.")
			}
			name = envProgram
			envProgram = ""
			line("PATH", visible(name))
			remaining--
			if remaining < 0 {
				return finish(2, "Unknown: more than 32 transitions.")
			}
			continue
		}
		if envProgram != "" {
			return finish(2, "Unknown: env itself is not a recognized executable binary.")
		}
		if scripts[c.path] {
			return finish(1, "Broken interpreter: script cycle.")
		}
		scripts[c.path] = true
		s := parseHeader(b)
		if s.problem != "" {
			return finish(s.code, s.problem)
		}
		line("shebang", visible(s.path))
		remaining--
		if remaining < 0 {
			return finish(2, "Unknown: more than 32 transitions.")
		}
		name, envProgram = s.path, s.program
		interpreter = true
		c = in.find(name)
	}
}

func binaryFormat(b []byte) string {
	if len(b) < 4 {
		return ""
	}
	switch string(b[:4]) {
	case "\x7fELF":
		return "ELF"
	case "\xfe\xed\xfa\xce", "\xce\xfa\xed\xfe", "\xfe\xed\xfa\xcf", "\xcf\xfa\xed\xfe",
		"\xca\xfe\xba\xbe", "\xbe\xba\xfe\xca", "\xca\xfe\xba\xbf", "\xbf\xba\xfe\xca":
		return "Mach-O or fat binary"
	}
	return ""
}

type shebang struct {
	path, program, problem string
	code                   int
}

func parseHeader(b []byte) shebang {
	if !bytes.HasPrefix(b, []byte("#!")) {
		return shebang{code: 2, problem: "Unknown format: expected ELF, Mach-O or a #! line."}
	}
	first, _, _ := bytes.Cut(b, []byte{'\n'})
	if len(first) > headerLimit {
		return shebang{code: 2, problem: "Unknown: shebang exceeds 4 KiB."}
	}
	if bytes.HasSuffix(first, []byte{'\r'}) {
		return shebang{code: 1, problem: "CRLF in shebang: the interpreter name may end in \\r. Use LF."}
	}
	if bytes.IndexByte(first, 0) >= 0 {
		return shebang{code: 2, problem: "Unknown: NUL byte in shebang."}
	}
	raw := strings.Trim(string(first[2:]), " \t")
	if raw == "" {
		return shebang{code: 1, problem: "Broken interpreter: empty shebang."}
	}
	cmd, args := raw, ""
	if n := strings.IndexAny(raw, " \t"); n >= 0 {
		cmd, args = raw[:n], strings.Trim(raw[n:], " \t")
	}
	if !filepath.IsAbs(cmd) {
		return shebang{code: 2, problem: "Unknown: interpreter path must be absolute."}
	}
	if cmd != "/usr/bin/env" {
		return shebang{path: cmd}
	}
	if args == "" || strings.HasPrefix(args, "-") || strings.ContainsAny(args, " \t=/") {
		return shebang{code: 2, problem: "Unsupported env shebang: expected /usr/bin/env NAME."}
	}
	return shebang{path: cmd, program: args}
}
