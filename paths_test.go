package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestChoicePrecedesInterpreterCheck(t *testing.T) {
	in := example()
	in.dirs = append([]string{"/absent"}, in.dirs...)
	all := in.inspect("poetry", true)
	if len(all.entries) != 3 || all.primary().code != 1 {
		t.Fatalf("trace should keep the broken launcher: %+v", all)
	}
	for i, role := range []string{"selected", "skipped", "shadowed"} {
		hit := all.entries[i]
		if hit.position != i+2 || hit.selection != role {
			t.Fatalf("unexpected entry %+v", hit)
		}
	}
	if all.entries[2].code != 0 {
		t.Fatal("alternative should be a viable candidate")
	}
	if one := in.inspect("poetry", false); len(one.entries) != 1 || one.primary().code != 1 {
		t.Fatal("ordinary lookup changed")
	}
	if doc := all.web(true); len(doc.Rows) != 3 || !strings.Contains(doc.Rows[0][2], "python3.12") {
		t.Fatal(doc.Rows)
	}
}

func TestPathOverrideAndSkippedPrefix(t *testing.T) {
	base := t.TempDir()
	dirs := []string{filepath.Join(base, "a"), filepath.Join(base, "b")}
	for i, d := range dirs {
		if err := os.Mkdir(d, 0755); err != nil {
			t.Fatal(err)
		}
		mode := os.FileMode(0644)
		if i == 1 {
			mode = 0755
		}
		if err := os.WriteFile(filepath.Join(d, "tool"), []byte("\x7fELF"), mode); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if rc := run([]string{"--all", "--json", "--path", strings.Join(dirs, ":"), "tool"}, &out, io.Discard); rc != 0 {
		t.Fatal(rc, out.String())
	}
	var doc struct {
		Schema, Status string
		Entries        []struct {
			Position          int
			Selection, Status string
		}
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Schema != "whyexec/v1" || doc.Status != "ok" || len(doc.Entries) != 2 || doc.Entries[0].Status != "broken" || doc.Entries[1].Selection != "selected" || doc.Entries[1].Position != 2 {
		t.Fatal(out.String())
	}
}

func TestExplicitAndMissingNames(t *testing.T) {
	if r := example().inspect("/usr/bin/poetry", true); len(r.entries) != 1 || r.entries[0].selection != "explicit" || r.primary().code != 0 {
		t.Fatal(r)
	}
	if r := example().inspect("not-found", true); len(r.entries) != 1 || r.entries[0].selection != "missing" || r.primary().code != 1 {
		t.Fatal(r)
	}
	for _, args := range [][]string{{"--demo", "--path", "/bin"}, {"--demo", "--json", "--html"}} {
		var out bytes.Buffer
		if run(args, &out, io.Discard) != 2 || out.Len() != 0 {
			t.Fatal(args)
		}
	}
}
