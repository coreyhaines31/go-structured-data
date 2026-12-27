// Package structureddata checks the JSON-LD structured data on one HTML page.
//
// [Scan] finds a page's JSON-LD blocks, canonical links and Open Graph tags,
// [CheckBlock] checks one JSON-LD block, and [Analyze] does both and returns a
// [Report] that renders as text or JSON. The sdcheck command in cmd/sdcheck
// wraps this package.
package structureddata

import (
	"html"
	"strings"
)

// Script is one <script type="application/ld+json"> block: the page line its
// text starts on, and the text.
type Script struct {
	Line int
	Text string
}

// Meta is one <meta property="og:..." content="..."> tag, or the same with
// name= instead of property=.
type Meta struct {
	Key     string `json:"key"`
	Content string `json:"content"`
}

// Page is what an HTML page holds for sdcheck, in document order.
type Page struct {
	Scripts    []Script
	Canonicals []string
	OG         []Meta
}

type attr struct {
	name, value string
}

type tag struct {
	name  string
	attrs []attr
	// end is the index just past the closing '>', or the end of the input.
	end int
}

func (t tag) attr(name string) (string, bool) {
	for _, a := range t.attrs {
		if a.name == name {
			return a.value, true
		}
	}
	return "", false
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\n' || c == '\t' || c == '\r' || c == '\f'
}

func isNameByte(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == ':' || c == '_'
}

func lowerASCII(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + ('a' - 'A')
	}
	return c
}

// indexFold returns the first index at or after from where h matches the
// lowercase ASCII lit ignoring ASCII case, or len(h).
func indexFold(h, lit string, from int) int {
	for i := from; i+len(lit) <= len(h); i++ {
		match := true
		for j := 0; j < len(lit); j++ {
			if lowerASCII(h[i+j]) != lit[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return len(h)
}

// readTag reads the tag whose name starts at at, just past its '<'.
func readTag(h string, at int) tag {
	n := len(h)
	i := at
	for i < n && isNameByte(h[i]) {
		i++
	}
	t := tag{name: strings.ToLower(h[at:i])}
	for {
		for i < n && (isSpace(h[i]) || h[i] == '/') {
			i++
		}
		if i >= n {
			break
		}
		if h[i] == '>' {
			i++
			break
		}
		nameStart := i
		for i < n && !isSpace(h[i]) && h[i] != '=' && h[i] != '>' && h[i] != '/' {
			i++
		}
		name := strings.ToLower(h[nameStart:i])
		for i < n && isSpace(h[i]) {
			i++
		}
		value := ""
		if i < n && h[i] == '=' {
			i++
			for i < n && isSpace(h[i]) {
				i++
			}
			if i < n && (h[i] == '"' || h[i] == '\'') {
				quote := h[i]
				i++
				valueStart := i
				for i < n && h[i] != quote {
					i++
				}
				value = h[valueStart:i]
				if i < n {
					i++
				}
			} else {
				valueStart := i
				for i < n && !isSpace(h[i]) && h[i] != '>' {
					i++
				}
				value = h[valueStart:i]
			}
		}
		if name == "" {
			// A stray byte such as a lone '='; step over it so the loop always advances.
			if i == nameStart {
				i++
			}
			continue
		}
		t.attrs = append(t.attrs, attr{name: name, value: html.UnescapeString(value)})
	}
	t.end = i
	return t
}

// isJSONLDType reports whether a type attribute names JSON-LD. It may carry
// parameters such as "; charset=utf-8".
func isJSONLDType(value string) bool {
	if cut := strings.IndexByte(value, ';'); cut >= 0 {
		value = value[:cut]
	}
	return strings.EqualFold(strings.TrimSpace(value), "application/ld+json")
}

// hasCanonicalRel reports whether a rel attribute's tokens include canonical.
func hasCanonicalRel(rel string) bool {
	for _, token := range strings.Fields(rel) {
		if strings.EqualFold(token, "canonical") {
			return true
		}
	}
	return false
}

// Scan finds the JSON-LD blocks, canonical links and Open Graph tags in h.
//
// It is a tag scanner, not an HTML parser: it skips comments and the bodies
// of <script> and <style>, and reads attributes in any quoting style.
// Truncated or malformed markup never makes it fail.
func Scan(h string) Page {
	n := len(h)
	var page Page
	line, lineAt := 1, 0
	for i := 0; i < n; {
		if h[i] != '<' {
			i++
			continue
		}
		if strings.HasPrefix(h[i:], "<!--") {
			end := n
			if c := strings.Index(h[i+4:], "-->"); c >= 0 {
				end = i + 4 + c + 3
			}
			i = end
			continue
		}
		if i+1 >= n || !isNameByte(h[i+1]) {
			// "</x>", "<!DOCTYPE>", "<?xml?>" and a bare "<" carry nothing sdcheck reads.
			i++
			continue
		}
		t := readTag(h, i+1)
		i = t.end
		switch t.name {
		case "script", "style":
			end := indexFold(h, "</"+t.name, i)
			if typ, _ := t.attr("type"); t.name == "script" && isJSONLDType(typ) {
				line += strings.Count(h[lineAt:i], "\n")
				lineAt = i
				page.Scripts = append(page.Scripts, Script{Line: line, Text: h[i:end]})
			}
			i = end
		case "link":
			if rel, _ := t.attr("rel"); hasCanonicalRel(rel) {
				href, _ := t.attr("href")
				page.Canonicals = append(page.Canonicals, strings.TrimSpace(href))
			}
		case "meta":
			key, ok := t.attr("property")
			if !ok {
				key, _ = t.attr("name")
			}
			key = strings.ToLower(strings.TrimSpace(key))
			if strings.HasPrefix(key, "og:") {
				content, _ := t.attr("content")
				page.OG = append(page.OG, Meta{Key: key, Content: strings.TrimSpace(content)})
			}
		}
	}
	return page
}
