package structureddata

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// BasicOpenGraph are the Open Graph properties expected on a page that has
// any Open Graph tags.
var BasicOpenGraph = []string{"og:title", "og:type", "og:image", "og:url"}

// Report is everything sdcheck found on one page.
type Report struct {
	// Source is the file path or URL that was checked.
	Source string `json:"source"`
	// OK is true when the page has JSON-LD and no errors.
	OK       bool    `json:"ok"`
	Errors   int     `json:"errors"`
	Warnings int     `json:"warnings"`
	Blocks   []Block `json:"blocks"`
	// Page holds findings about the page as a whole: missing JSON-LD,
	// canonical links and Open Graph.
	Page      []Finding `json:"page"`
	Canonical []string  `json:"canonical"`
	OpenGraph []Meta    `json:"open_graph"`
}

func count(fs []Finding, level string) int {
	n := 0
	for _, f := range fs {
		if f.Level == level {
			n++
		}
	}
	return n
}

func pageFindings(page Page) []Finding {
	out := []Finding{}
	if len(page.Scripts) == 0 {
		out = append(out, Finding{Error, `no JSON-LD found: the page has no <script type="application/ld+json"> block`})
	}
	switch n := len(page.Canonicals); {
	case n == 0:
		out = append(out, Finding{Info, "no canonical link"})
	case n > 1:
		out = append(out, Finding{Warning, fmt.Sprintf("%d canonical links; a page should have one", n)})
	}
	for _, c := range page.Canonicals {
		if c == "" {
			out = append(out, Finding{Warning, "a canonical link has an empty href"})
		}
	}
	if len(page.OG) == 0 {
		return append(out, Finding{Info, "no Open Graph tags"})
	}
	var missing []string
	for _, key := range BasicOpenGraph {
		found := false
		for _, m := range page.OG {
			if m.Key == key && m.Content != "" {
				found = true
			}
		}
		if !found {
			missing = append(missing, key)
		}
	}
	if len(missing) > 0 {
		out = append(out, Finding{Info, "Open Graph is missing " + strings.Join(missing, ", ")})
	}
	return out
}

// Analyze checks the HTML page h, read from source.
func Analyze(source, h string) Report {
	page := Scan(h)
	r := Report{
		Source:    source,
		Blocks:    []Block{},
		Page:      pageFindings(page),
		Canonical: append([]string{}, page.Canonicals...),
		OpenGraph: append([]Meta{}, page.OG...),
	}
	r.Errors = count(r.Page, Error)
	r.Warnings = count(r.Page, Warning)
	for i, s := range page.Scripts {
		b := CheckBlock(i+1, s.Line, s.Text)
		r.Errors += count(b.Findings, Error)
		r.Warnings += count(b.Findings, Warning)
		for _, e := range b.Entities {
			r.Errors += count(e.Findings, Error)
			r.Warnings += count(e.Findings, Warning)
		}
		r.Blocks = append(r.Blocks, b)
	}
	r.OK = r.Errors == 0 && len(r.Blocks) > 0
	return r
}

// ExitCode is the process exit status for r: 0 when it passed, 1 when
// structured data is missing or invalid.
func (r Report) ExitCode() int {
	if r.OK {
		return 0
	}
	return 1
}

func writeFindings(b *strings.Builder, fs []Finding, indent string) {
	for _, f := range fs {
		label := "info   "
		switch f.Level {
		case Error:
			label = "error  "
		case Warning:
			label = "warning"
		}
		fmt.Fprintf(b, "%s%s  %s\n", indent, label, f.Message)
	}
}

// pad returns s followed by spaces up to width bytes, and at least one space.
func pad(s string, width int) string {
	return s + strings.Repeat(" ", max(width-len(s), 1))
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// Text renders r as a readable report.
func (r Report) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "sdcheck: %s\n", r.Source)
	entities := 0
	for _, blk := range r.Blocks {
		fmt.Fprintf(&b, "\nJSON-LD block %d (line %d)\n", blk.Index, blk.Line)
		writeFindings(&b, blk.Findings, "  ")
		for _, e := range blk.Entities {
			entities++
			types := "(no @type)"
			if len(e.Types) > 0 {
				types = strings.Join(e.Types, ", ")
			}
			at, status := "", ""
			if e.Path != "" {
				at = " at " + e.Path
			}
			if len(e.Findings) == 0 {
				status = ": ok"
			}
			fmt.Fprintf(&b, "  %s%s%s\n", types, at, status)
			writeFindings(&b, e.Findings, "    ")
		}
	}
	b.WriteString("\nPage\n")
	for _, c := range r.Canonical {
		fmt.Fprintf(&b, "  %s%s\n", pad("canonical", 16), c)
	}
	for _, m := range r.OpenGraph {
		fmt.Fprintf(&b, "  %s%s\n", pad(m.Key, 16), m.Content)
	}
	writeFindings(&b, r.Page, "  ")
	verdict := "FAIL"
	if r.OK {
		verdict = "PASS"
	}
	fmt.Fprintf(&b, "\n%s: %s, %s, %s, %s\n", verdict,
		plural(len(r.Blocks), "JSON-LD block", "JSON-LD blocks"),
		plural(entities, "entity", "entities"),
		plural(r.Errors, "error", "errors"),
		plural(r.Warnings, "warning", "warnings"))
	return b.String()
}

// JSON renders r as indented JSON, ending in a newline.
func (r Report) JSON() string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(r); err != nil {
		// Report holds only strings, numbers, booleans and slices of them.
		panic(err)
	}
	return b.String()
}
