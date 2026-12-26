package main

import (
	"io"
	"os"
)

// Only decorate human-readable output written directly to a terminal.
// Zero values keep redirected text byte-for-byte identical.
type ink struct{ bold, gray, reset string }

func terminalStyle(out io.Writer) ink {
	file, ok := out.(*os.File)
	term := os.Getenv("TERM")
	_, noColor := os.LookupEnv("NO_COLOR")
	if !ok || noColor || term == "" || term == "dumb" || !isTTY(file) {
		return ink{}
	}
	return ink{bold: "\x1b[1;37m", gray: "\x1b[90m", reset: "\x1b[0m"}
}
