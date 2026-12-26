package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShebang(t *testing.T) {
	cases := []struct {
		line, path, program string
		code                int
	}{
		{"#!/bin/sh -eu\necho ok", "/bin/sh", "", 0},
		{"#!  /usr/bin/env\tpython3\n", "/usr/bin/env", "python3", 0},
		{"#!\n", "", "", 1},
		{"#!/bin/bash\r\n", "", "", 1},
		{"#!/usr/bin/env -S node --use-strict\n", "", "", 2},
		{"#!python\n", "", "", 2},
		{"not a script", "", "", 2},
		{"#!/" + strings.Repeat("x", headerLimit), "", "", 2},
	}
	for _, c := range cases {
		s := parseHeader([]byte(c.line))
		if s.code != c.code || s.path != c.path || s.program != c.program {
			t.Errorf("unexpected parse result %+v, want %d %q %q", s, c.code, c.path, c.program)
		}
	}
}

func TestPathSkipsNonExecutableAndFollowsRelativeLink(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "early")
	if err := os.Mkdir(first, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(first, "thing"), []byte("ignored"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "real"), []byte("#!/definitely/missing/python3"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real", filepath.Join(dir, "thing")); err != nil {
		t.Fatal(err)
	}
	in := inspector{dirs: []string{first, dir}, probe: probeFile}
	var out bytes.Buffer
	rc := in.trace("thing", &out)
	if rc != 1 || !strings.Contains(out.String(), "→ real") || !strings.Contains(out.String(), "python3 is missing") {
		t.Fatalf("exit %d: %s", rc, out.String())
	}
}

func TestLoops(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink("./b", filepath.Join(dir, "a")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("./a", filepath.Join(dir, "b")); err != nil {
		t.Fatal(err)
	}
	if rc := (inspector{probe: probeFile}).trace(filepath.Join(dir, "a"), io.Discard); rc != 1 {
		t.Fatalf("loop returned %d", rc)
	}
}

func TestEnvDispatch(t *testing.T) {
	content := map[string]string{
		"/tools/task":   "#!/usr/bin/env runner\n",
		"/usr/bin/env":  "\x7fELF",
		"/tools/runner": "#!/bin/sh\n",
		"/bin/sh":       "\xcf\xfa\xed\xfe",
	}
	in := inspector{dirs: []string{"/tools"}, probe: func(p string) (node, error) {
		data, ok := content[p]
		if !ok {
			return node{}, os.ErrNotExist
		}
		return node{header: func() ([]byte, error) { return []byte(data), nil }}, nil
	}}
	var out bytes.Buffer
	if rc := in.trace("task", &out); rc != 0 || !strings.Contains(out.String(), "/tools/runner") {
		t.Fatalf("exit %d: %s", rc, out.String())
	}
	content["/tools/runner"] = "#!/tools/task"
	if rc := in.trace("task", io.Discard); rc != 1 {
		t.Fatalf("script cycle returned %d", rc)
	}
}

func TestDoesNotExecuteScript(t *testing.T) {
	d := t.TempDir()
	marker := filepath.Join(d, "ran")
	script := filepath.Join(d, "test")
	if err := os.WriteFile(script, []byte("#!/bin/sh\n: > '"+marker+"'\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if rc := run([]string{script}, io.Discard, io.Discard); rc != 0 {
		t.Errorf("script returned %d", rc)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("unexpected marker")
	}
}

func TestDemo(t *testing.T) {
	var buf bytes.Buffer
	if rc := run([]string{"--demo"}, &buf, io.Discard); rc != 0 || !strings.Contains(buf.String(), "Broken interpreter: python3.12 is missing.") {
		t.Fatal(buf.String())
	}
}

func TestReportRetainsBlockingStep(t *testing.T) {
	r := example().explain("poetry")
	report := r.web(true)
	if r.code != 1 || !report.Demo || report.Context != "poetry" {
		t.Fatalf("incorrect trace: %+v", report)
	}
	if len(report.Rows) != 5 || report.Rows[4][0] != "blocked" || !strings.Contains(report.Rows[4][1], "python3.12") {
		t.Fatalf("missing link failure: %v", report.Rows)
	}
	if !strings.Contains(report.Summary, "Broken interpreter") {
		t.Fatal(report.Summary)
	}
}

func TestRedirectedTraceIsPlain(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	var out bytes.Buffer
	rc := run([]string{"--demo"}, &out, io.Discard)
	if rc != 0 || bytes.Contains(out.Bytes(), []byte{0x1b}) {
		t.Errorf("exit %d: %q", rc, out.String())
	}
}
