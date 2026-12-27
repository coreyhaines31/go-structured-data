package structureddata

import (
	"fmt"
	"strings"
)

// Finding levels.
const (
	Error   = "error"
	Warning = "warning"
	Info    = "info"
)

// Finding is one problem or note.
type Finding struct {
	Level   string `json:"level"`
	Message string `json:"message"`
}

// Entity is one top-level entity in a block: the block's root object, an item
// of a root array, or an item of @graph. Path locates it inside the block,
// such as "@graph[1]", and is empty for the root.
type Entity struct {
	Path     string    `json:"path"`
	Types    []string  `json:"types"`
	Findings []Finding `json:"findings"`
}

// Block is one JSON-LD block and what was found in it.
type Block struct {
	Index     int       `json:"index"`
	Line      int       `json:"line"`
	ValidJSON bool      `json:"valid_json"`
	Findings  []Finding `json:"findings"`
	Entities  []Entity  `json:"entities"`
}

// CheckedTypes are the types sdcheck has field rules for.
var CheckedTypes = []string{"Article", "BlogPosting", "Product", "Organization", "WebSite", "FAQPage", "BreadcrumbList", "LocalBusiness"}

// rule is the fields checked on one type. Each entry names one field, or
// alternatives joined by "|", any one of which is enough.
type rule struct {
	required, recommended []string
}

var rules = map[string]rule{
	"Article":        {required: []string{"headline"}, recommended: []string{"image", "author", "datePublished", "dateModified", "publisher"}},
	"BlogPosting":    {required: []string{"headline"}, recommended: []string{"image", "author", "datePublished", "dateModified", "publisher"}},
	"Product":        {required: []string{"name", "offers|review|aggregateRating"}, recommended: []string{"image", "description", "brand", "sku|gtin|gtin8|gtin12|gtin13|gtin14|mpn"}},
	"Organization":   {required: []string{"name"}, recommended: []string{"url", "logo", "sameAs"}},
	"WebSite":        {required: []string{"name", "url"}},
	"FAQPage":        {required: []string{"mainEntity"}},
	"BreadcrumbList": {required: []string{"itemListElement"}},
	"LocalBusiness":  {required: []string{"name", "address"}, recommended: []string{"telephone", "url", "image", "geo", "openingHoursSpecification|openingHours", "priceRange"}},
}

// findings collects findings, dropping exact repeats.
type findings []Finding

func (fs *findings) add(level, message string) {
	for _, f := range *fs {
		if f.Level == level && f.Message == message {
			return
		}
	}
	*fs = append(*fs, Finding{Level: level, Message: message})
}

// isFilled reports whether v holds a usable value: not null, and not an
// empty string, list or object.
func isFilled(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case string:
		return strings.TrimSpace(x) != ""
	case []any:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	default:
		return true
	}
}

// field returns node's field name, if node is an object that has it.
func field(node any, name string) (any, bool) {
	obj, ok := node.(map[string]any)
	if !ok {
		return nil, false
	}
	v, ok := obj[name]
	return v, ok
}

func hasField(node any, name string) bool {
	v, ok := field(node, name)
	return ok && isFilled(v)
}

// hasAny reports whether node has spec: one field name, or alternatives
// joined by "|".
func hasAny(node any, spec string) bool {
	for _, name := range strings.Split(spec, "|") {
		if hasField(node, name) {
			return true
		}
	}
	return false
}

func describe(spec string) string {
	names := strings.Split(spec, "|")
	if len(names) == 1 {
		return `"` + spec + `"`
	}
	for i, name := range names {
		names[i] = `"` + name + `"`
	}
	return "one of " + strings.Join(names, ", ")
}

func need(node any, spec, what, level string, out *findings) {
	if hasAny(node, spec) {
		return
	}
	kind := "recommended"
	if level == Error {
		kind = "required"
	}
	out.add(level, fmt.Sprintf("%s: missing %s %s", what, kind, describe(spec)))
}

// shortType removes a schema.org prefix: "https://schema.org/Product" is "Product".
func shortType(t string) string {
	s := strings.TrimSpace(t)
	for _, prefix := range []string{"https://schema.org/", "http://schema.org/", "schema:"} {
		if strings.HasPrefix(s, prefix) {
			return s[len(prefix):]
		}
	}
	return s
}

// typesOf returns the @type names of node, and false when @type is not a
// string or a list of strings.
func typesOf(node any) ([]string, bool) {
	t, ok := field(node, "@type")
	if !ok {
		return []string{}, true
	}
	switch x := t.(type) {
	case string:
		if strings.TrimSpace(x) == "" {
			return []string{}, true
		}
		return []string{shortType(x)}, true
	case []any:
		names := []string{}
		for _, item := range x {
			s, ok := item.(string)
			if !ok {
				return nil, false
			}
			if strings.TrimSpace(s) != "" {
				names = append(names, shortType(s))
			}
		}
		return names, true
	default:
		return nil, false
	}
}

func hasType(node any, want string) bool {
	types, _ := typesOf(node)
	for _, t := range types {
		if t == want {
			return true
		}
	}
	return false
}

// itemsOf returns the items of a field that may be one value or a list.
func itemsOf(node any, name string) []any {
	v, ok := field(node, name)
	if !ok {
		return nil
	}
	if list, ok := v.([]any); ok {
		return list
	}
	return []any{v}
}

func isObject(v any) bool {
	_, ok := v.(map[string]any)
	return ok
}

func checkOffers(node any, out *findings) {
	for i, offer := range itemsOf(node, "offers") {
		what := fmt.Sprintf("Product offers[%d]", i)
		if !isObject(offer) {
			out.add(Error, what+": expected an Offer object")
			continue
		}
		need(offer, "price|lowPrice|priceSpecification", what, Error, out)
		need(offer, "priceCurrency|priceSpecification", what, Error, out)
		need(offer, "availability", what, Warning, out)
	}
}

func checkFAQ(node any, out *findings) {
	for i, q := range itemsOf(node, "mainEntity") {
		what := fmt.Sprintf("FAQPage mainEntity[%d]", i)
		if !isObject(q) || !hasType(q, "Question") {
			out.add(Error, what+`: expected an object with "@type": "Question"`)
			continue
		}
		need(q, "name", what, Error, out)
		need(q, "acceptedAnswer", what, Error, out)
		for _, answer := range itemsOf(q, "acceptedAnswer") {
			if isObject(answer) {
				need(answer, "text", what+" acceptedAnswer", Error, out)
			} else {
				out.add(Error, what+`: acceptedAnswer should be an Answer object with "text"`)
			}
		}
	}
}

func checkBreadcrumbs(node any, out *findings) {
	items := itemsOf(node, "itemListElement")
	for i, it := range items {
		what := fmt.Sprintf("BreadcrumbList itemListElement[%d]", i)
		if !isObject(it) {
			out.add(Error, what+": expected a ListItem object")
			continue
		}
		need(it, "position", what, Error, out)
		target, _ := field(it, "item")
		if !hasField(it, "name") && !hasField(target, "name") {
			out.add(Error, what+`: missing required "name"`)
		}
		// The last crumb may leave out "item": it is the current page.
		if i+1 < len(items) {
			need(it, "item", what, Error, out)
		}
	}
}

// checkFields checks the fields of an entity of type t, and reports false
// when sdcheck has no rules for t.
func checkFields(node any, t string, out *findings) bool {
	r, ok := rules[t]
	if !ok {
		return false
	}
	for _, spec := range r.required {
		need(node, spec, t, Error, out)
	}
	for _, spec := range r.recommended {
		need(node, spec, t, Warning, out)
	}
	switch t {
	case "Product":
		checkOffers(node, out)
	case "FAQPage":
		checkFAQ(node, out)
	case "BreadcrumbList":
		checkBreadcrumbs(node, out)
	}
	return true
}

// contextProblem returns what is wrong with ctx, or "" when it names schema.org.
func contextProblem(ctx any) string {
	switch x := ctx.(type) {
	case string:
		s := strings.TrimSpace(x)
		bare := strings.TrimSuffix(strings.ToLower(s), "/")
		if bare == "https://schema.org" || bare == "http://schema.org" {
			return ""
		}
		return fmt.Sprintf(`unexpected @context "%s": expected "https://schema.org"`, s)
	case []any:
		for _, item := range x {
			if contextProblem(item) == "" {
				return ""
			}
		}
		return `unexpected @context: none of its entries is "https://schema.org"`
	case map[string]any:
		if vocab, ok := x["@vocab"]; ok && contextProblem(vocab) == "" {
			return ""
		}
		return `unexpected @context object: expected "@vocab": "https://schema.org"`
	default:
		return fmt.Sprintf(`unexpected @context %s: expected "https://schema.org"`, encodeJSON(ctx))
	}
}

func prefixFor(path string) string {
	if path == "" {
		return ""
	}
	return path + ": "
}

func checkEntity(node any, path string) Entity {
	var out findings
	where := prefixFor(path)
	types := []string{}
	if !isObject(node) {
		out.add(Error, where+"expected a JSON object")
	} else if names, ok := typesOf(node); !ok {
		out.add(Error, where+"@type must be a string or a list of strings")
	} else {
		types = names
		if len(types) == 0 {
			out.add(Error, where+"missing @type")
		}
		for _, t := range types {
			if !checkFields(node, t, &out) {
				out.add(Info, t+" is not a type sdcheck has field rules for; only @context and @type were checked")
			}
		}
	}
	if out == nil {
		out = findings{}
	}
	return Entity{Path: path, Types: types, Findings: out}
}

// checkTop checks one top-level object: a node, or a @graph container.
// inherited says whether an enclosing object already set @context.
func checkTop(node any, path string, inherited bool, block *Block, out *findings) {
	obj, ok := node.(map[string]any)
	if !ok {
		block.Entities = append(block.Entities, checkEntity(node, path))
		return
	}
	where := prefixFor(path)
	if ctx, ok := obj["@context"]; ok {
		if problem := contextProblem(ctx); problem != "" {
			out.add(Error, where+problem)
		}
	} else if !inherited {
		out.add(Error, where+"missing @context")
	}
	graph, ok := obj["@graph"]
	if !ok {
		block.Entities = append(block.Entities, checkEntity(node, path))
		return
	}
	prefix := "@graph"
	if path != "" {
		prefix = path + ".@graph"
	}
	if items, ok := graph.([]any); ok {
		if len(items) == 0 {
			out.add(Error, prefix+" is empty")
		}
		for i, item := range items {
			checkTop(item, fmt.Sprintf("%s[%d]", prefix, i), true, block, out)
		}
	} else {
		checkTop(graph, prefix, true, block, out)
	}
	// A @graph container may also describe a node of its own.
	if _, ok := obj["@type"]; ok {
		block.Entities = append(block.Entities, checkEntity(node, path))
	}
}

// CheckBlock checks one JSON-LD block. index counts blocks from 1, and line
// is the page line the block's text starts on, so JSON syntax errors can name
// a page line.
func CheckBlock(index, line int, text string) Block {
	block := Block{Index: index, Line: line, Findings: []Finding{}, Entities: []Entity{}}
	out := (*findings)(&block.Findings)
	if strings.TrimSpace(text) == "" {
		out.add(Error, "empty JSON-LD block")
		return block
	}
	root, err := parseJSON(text)
	if err != nil {
		l, c := err.position(text)
		out.add(Error, fmt.Sprintf("invalid JSON at line %d, column %d: %s", line+l-1, c, err.message))
		return block
	}
	block.ValidJSON = true
	switch x := root.(type) {
	case []any:
		if len(x) == 0 {
			out.add(Error, "JSON-LD block is an empty list")
		}
		for i, item := range x {
			checkTop(item, fmt.Sprintf("[%d]", i), false, &block, out)
		}
	case map[string]any:
		checkTop(x, "", false, &block, out)
	default:
		out.add(Error, "JSON-LD block must be an object or a list of objects")
	}
	return block
}
