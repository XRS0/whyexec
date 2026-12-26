package main

import (
	_ "embed"
	"encoding/base64"
	"html/template"
	"io"
)

// Bundle the report and its fonts so file:// works offline.
//
//go:embed report.html
var reportTemplate string

//go:embed assets/jakarta.woff2
var sansFont []byte

//go:embed assets/mono.woff2
var monoFont []byte

//go:embed assets/FONTS.txt
var fontLicenses string

type webReport struct {
	Tool, Title, Context, Summary, Sample string
	Demo                                  bool
	Columns                               []string
	Rows                                  [][]string
}

// The two font sources are embedded, trusted binaries. All report values
// remain ordinary strings and are escaped by html/template.
func writeHTML(w io.Writer, report webReport) error {
	fontURL := func(f []byte) template.URL {
		return template.URL("data:font/woff2;base64," + base64.StdEncoding.EncodeToString(f))
	}
	view, err := template.New("report").Parse(reportTemplate)
	if err != nil {
		return err
	}
	return view.Execute(w, struct {
		webReport
		Sans, Mono template.URL
		Licenses   string
	}{report, fontURL(sansFont), fontURL(monoFont), fontLicenses})
}
