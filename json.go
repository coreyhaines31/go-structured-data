package structureddata

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// maxJSONDepth bounds how deeply arrays and objects may nest in a block, so a
// hostile page cannot exhaust the stack.
const maxJSONDepth = 1000

// jsonError is a JSON syntax error at a byte offset in the parsed text.
type jsonError struct {
	offset  int
	message string
}

// position returns the 1-based line and column (in characters) of e in s.
func (e *jsonError) position(s string) (line, column int) {
	before := s[:e.offset]
	line = 1 + strings.Count(before, "\n")
	lineStart := strings.LastIndexByte(before, '\n') + 1
	return line, 1 + utf8.RuneCountInString(before[lineStart:])
}

// parseJSON parses one JSON value that fills s, apart from surrounding
// whitespace. Objects become map[string]any, arrays []any, numbers
// json.Number, and the rest string, bool or nil.
func parseJSON(s string) (any, *jsonError) {
	p := jsonParser{s: s}
	v, err := p.value(0)
	if err != nil {
		return nil, err
	}
	p.skipSpace()
	if p.i < len(p.s) {
		return nil, p.expected("the end of the block")
	}
	return v, nil
}

type jsonParser struct {
	s string
	i int
}

func (p *jsonParser) expected(what string) *jsonError {
	return &jsonError{offset: p.i, message: "expected " + what}
}

func (p *jsonParser) skipSpace() {
	for p.i < len(p.s) {
		switch p.s[p.i] {
		case ' ', '\t', '\n', '\r':
			p.i++
		default:
			return
		}
	}
}

// peek skips whitespace and returns the next byte, or 0 at the end.
func (p *jsonParser) peek() byte {
	p.skipSpace()
	if p.i < len(p.s) {
		return p.s[p.i]
	}
	return 0
}

func (p *jsonParser) value(depth int) (any, *jsonError) {
	switch c := p.peek(); {
	case c == '{':
		return p.object(depth + 1)
	case c == '[':
		return p.array(depth + 1)
	case c == '"':
		return p.str()
	case c == '-' || (c >= '0' && c <= '9'):
		return p.number()
	}
	for _, lit := range []struct {
		text  string
		value any
	}{{"true", true}, {"false", false}, {"null", nil}} {
		if strings.HasPrefix(p.s[p.i:], lit.text) {
			p.i += len(lit.text)
			return lit.value, nil
		}
	}
	return nil, p.expected("a value")
}

func (p *jsonParser) object(depth int) (any, *jsonError) {
	if depth > maxJSONDepth {
		return nil, &jsonError{offset: p.i, message: fmt.Sprintf("nesting deeper than %d levels", maxJSONDepth)}
	}
	p.i++ // '{'
	obj := map[string]any{}
	if p.peek() == '}' {
		p.i++
		return obj, nil
	}
	for {
		if p.peek() != '"' {
			return nil, p.expected("a quoted string")
		}
		key, err := p.str()
		if err != nil {
			return nil, err
		}
		if p.peek() != ':' {
			return nil, p.expected(`":"`)
		}
		p.i++
		v, err := p.value(depth)
		if err != nil {
			return nil, err
		}
		obj[key.(string)] = v
		switch p.peek() {
		case ',':
			p.i++
		case '}':
			p.i++
			return obj, nil
		default:
			return nil, p.expected(`"," or "}"`)
		}
	}
}

func (p *jsonParser) array(depth int) (any, *jsonError) {
	if depth > maxJSONDepth {
		return nil, &jsonError{offset: p.i, message: fmt.Sprintf("nesting deeper than %d levels", maxJSONDepth)}
	}
	p.i++ // '['
	arr := []any{}
	if p.peek() == ']' {
		p.i++
		return arr, nil
	}
	for {
		v, err := p.value(depth)
		if err != nil {
			return nil, err
		}
		arr = append(arr, v)
		switch p.peek() {
		case ',':
			p.i++
		case ']':
			p.i++
			return arr, nil
		default:
			return nil, p.expected(`"," or "]"`)
		}
	}
}

func isHex(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

// str reads the string that starts at p.i, on its opening quote.
func (p *jsonParser) str() (any, *jsonError) {
	start := p.i
	p.i++
	escaped := false
	for p.i < len(p.s) {
		c := p.s[p.i]
		switch {
		case c == '"':
			p.i++
			raw := p.s[start:p.i]
			if !escaped {
				return raw[1 : len(raw)-1], nil
			}
			var out string
			// The escapes were checked above, so this cannot fail.
			_ = json.Unmarshal([]byte(raw), &out)
			return out, nil
		case c == '\\':
			escaped = true
			p.i++
			if p.i >= len(p.s) {
				return nil, p.expected("an escape sequence")
			}
			switch p.s[p.i] {
			case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
				p.i++
			case 'u':
				p.i++
				for k := 0; k < 4; k++ {
					if p.i >= len(p.s) || !isHex(p.s[p.i]) {
						return nil, p.expected("a hex digit")
					}
					p.i++
				}
			default:
				return nil, p.expected("an escape sequence")
			}
		case c < 0x20:
			return nil, &jsonError{offset: p.i, message: "control characters in strings must be escaped"}
		default:
			p.i++
		}
	}
	return nil, p.expected("a closing quote")
}

func (p *jsonParser) digits() *jsonError {
	start := p.i
	for p.i < len(p.s) && p.s[p.i] >= '0' && p.s[p.i] <= '9' {
		p.i++
	}
	if p.i == start {
		return p.expected("a digit")
	}
	return nil
}

func (p *jsonParser) number() (any, *jsonError) {
	start := p.i
	if p.s[p.i] == '-' {
		p.i++
	}
	if p.i < len(p.s) && p.s[p.i] == '0' {
		p.i++
	} else if err := p.digits(); err != nil {
		return nil, err
	}
	if p.i < len(p.s) && p.s[p.i] == '.' {
		p.i++
		if err := p.digits(); err != nil {
			return nil, err
		}
	}
	if p.i < len(p.s) && (p.s[p.i] == 'e' || p.s[p.i] == 'E') {
		p.i++
		if p.i < len(p.s) && (p.s[p.i] == '+' || p.s[p.i] == '-') {
			p.i++
		}
		if err := p.digits(); err != nil {
			return nil, err
		}
	}
	return json.Number(p.s[start:p.i]), nil
}

// encodeJSON returns v as compact JSON, without escaping <, > and &.
func encodeJSON(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return fmt.Sprint(v)
	}
	return strings.TrimSuffix(b.String(), "\n")
}
