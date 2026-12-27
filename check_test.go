package structureddata

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// allMessages returns a block's findings, then its entities' findings, as
// "level: message".
func allMessages(b Block) []string {
	out := []string{}
	for _, f := range b.Findings {
		out = append(out, f.Level+": "+f.Message)
	}
	for _, e := range b.Entities {
		for _, f := range e.Findings {
			out = append(out, f.Level+": "+f.Message)
		}
	}
	return out
}

func messages(fs []Finding, level string) []string {
	out := []string{}
	for _, f := range fs {
		if f.Level == level {
			out = append(out, f.Message)
		}
	}
	return out
}

func wantMessages(t *testing.T, b Block, want ...string) {
	t.Helper()
	if want == nil {
		want = []string{}
	}
	if got := allMessages(b); !reflect.DeepEqual(got, want) {
		t.Errorf("findings:\n  got  %q\n  want %q", got, want)
	}
}

func TestCompleteOrganizationHasNoFindings(t *testing.T) {
	b := CheckBlock(1, 1, `{"@context": "https://schema.org", "@type": "Organization", "name": "Acme", "url": "https://acme.test", "logo": "https://acme.test/l.png", "sameAs": ["https://x.test/acme"]}`)
	if !b.ValidJSON || len(b.Findings) != 0 || len(b.Entities) != 1 {
		t.Fatalf("block = %#v", b)
	}
	if e := b.Entities[0]; !reflect.DeepEqual(e.Types, []string{"Organization"}) || len(e.Findings) != 0 {
		t.Errorf("entity = %#v", e)
	}
}

func TestInvalidJSONNamesThePageLineAndColumn(t *testing.T) {
	b := CheckBlock(1, 10, "{\n  \"@type\": \"Thing\",,\n}")
	if b.ValidJSON || len(b.Entities) != 0 {
		t.Fatalf("block = %#v", b)
	}
	wantMessages(t, b, "error: invalid JSON at line 11, column 20: expected a quoted string")
}

func TestInvalidJSONMessages(t *testing.T) {
	for _, tc := range []struct{ text, want string }{
		{`{"a" 1}`, `line 1, column 6: expected ":"`},
		{`{"a": 1 "b": 2}`, `line 1, column 9: expected "," or "}"`},
		{`[1 2]`, `line 1, column 4: expected "," or "]"`},
		{`[1,]`, `line 1, column 4: expected a value`},
		{`{"a": tru}`, `line 1, column 7: expected a value`},
		{`{"a": -}`, `line 1, column 8: expected a digit`},
		{`{"a": 1.}`, `line 1, column 9: expected a digit`},
		{`{"a": "\x"}`, `line 1, column 9: expected an escape sequence`},
		{`{"a": "\u12"}`, `line 1, column 12: expected a hex digit`},
		{"{\"a\": \"x\ty\"}", `line 1, column 9: control characters in strings must be escaped`},
		{`{"é": "never closed}`, `line 1, column 21: expected a closing quote`},
		{`{} {}`, `line 1, column 4: expected the end of the block`},
		{strings.Repeat("[", 1001), `line 1, column 1001: nesting deeper than 1000 levels`},
	} {
		got := allMessages(CheckBlock(1, 1, tc.text))
		want := []string{"error: invalid JSON at " + tc.want}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("CheckBlock(%.40q):\n  got  %q\n  want %q", tc.text, got, want)
		}
	}
}

func TestJSONStringsAndNumbersDecode(t *testing.T) {
	v, err := parseJSON(`{"a": "é\n\"", "b": -1.5e+3, "c": [true, false, null], "d": {}}`)
	if err != nil {
		t.Fatal(err.message)
	}
	want := map[string]any{"a": "é\n\"", "b": json.Number("-1.5e+3"), "c": []any{true, false, nil}, "d": map[string]any{}}
	if !reflect.DeepEqual(v, want) {
		t.Errorf("parseJSON = %#v, want %#v", v, want)
	}
}

func TestEmptyBlocksAndNonObjectRootsAreErrors(t *testing.T) {
	wantMessages(t, CheckBlock(1, 1, "  \n "), "error: empty JSON-LD block")
	wantMessages(t, CheckBlock(1, 1, `"hi"`), "error: JSON-LD block must be an object or a list of objects")
	wantMessages(t, CheckBlock(1, 1, "[]"), "error: JSON-LD block is an empty list")
}

func TestContextMustNameSchemaOrg(t *testing.T) {
	org := `"@type": "Organization", "name": "A", "url": "u", "logo": "l", "sameAs": "s"`
	wantMessages(t, CheckBlock(1, 1, "{"+org+"}"), "error: missing @context")
	wantMessages(t, CheckBlock(1, 1, `{"@context": "https://example.com/", `+org+"}"), `error: unexpected @context "https://example.com/": expected "https://schema.org"`)
	wantMessages(t, CheckBlock(1, 1, `{"@context": "http://Schema.org/", `+org+"}"))
	wantMessages(t, CheckBlock(1, 1, `{"@context": ["https://schema.org", {"x": "y"}], `+org+"}"))
	wantMessages(t, CheckBlock(1, 1, `{"@context": {"@vocab": "https://schema.org/"}, `+org+"}"))
	wantMessages(t, CheckBlock(1, 1, `{"@context": 5, `+org+"}"), `error: unexpected @context 5: expected "https://schema.org"`)
	wantMessages(t, CheckBlock(1, 1, `{"@context": ["https://example.com"], `+org+"}"), `error: unexpected @context: none of its entries is "https://schema.org"`)
	wantMessages(t, CheckBlock(1, 1, `{"@context": {"@vocab": "https://example.com"}, `+org+"}"), `error: unexpected @context object: expected "@vocab": "https://schema.org"`)
}

func TestTypeMustBePresentAndBeText(t *testing.T) {
	ctx := `"@context": "https://schema.org"`
	wantMessages(t, CheckBlock(1, 1, "{"+ctx+`, "name": "A"}`), "error: missing @type")
	wantMessages(t, CheckBlock(1, 1, "{"+ctx+`, "@type": ""}`), "error: missing @type")
	wantMessages(t, CheckBlock(1, 1, "{"+ctx+`, "@type": 3}`), "error: @type must be a string or a list of strings")
	wantMessages(t, CheckBlock(1, 1, "{"+ctx+`, "@type": ["Thing", 3]}`), "error: @type must be a string or a list of strings")
}

func TestGraphItemsInheritContextAndAreCheckedOneByOne(t *testing.T) {
	b := CheckBlock(1, 1, `{"@context": "https://schema.org", "@graph": [
		{"@type": "WebSite", "name": "Acme", "url": "https://acme.test"},
		{"@id": "urn:x:nothing"},
		{"@type": "Product", "name": "Kettle"}
	]}`)
	if len(b.Findings) != 0 || len(b.Entities) != 3 {
		t.Fatalf("block = %#v", b)
	}
	if e := b.Entities[0]; e.Path != "@graph[0]" || len(e.Findings) != 0 {
		t.Errorf("entity 0 = %#v", e)
	}
	if got := messages(b.Entities[1].Findings, Error); !reflect.DeepEqual(got, []string{"@graph[1]: missing @type"}) {
		t.Errorf("entity 1 errors = %q", got)
	}
	if b.Entities[2].Path != "@graph[2]" {
		t.Errorf("entity 2 path = %q", b.Entities[2].Path)
	}
	if got := messages(b.Entities[2].Findings, Error); !reflect.DeepEqual(got, []string{`Product: missing required one of "offers", "review", "aggregateRating"`}) {
		t.Errorf("entity 2 errors = %q", got)
	}
}

func TestGraphEdgeCases(t *testing.T) {
	wantMessages(t, CheckBlock(1, 1, `{"@context": "https://schema.org", "@graph": []}`), "error: @graph is empty")
	wantMessages(t, CheckBlock(1, 1, `{"@context": "https://schema.org", "@graph": "x"}`), "error: @graph: expected a JSON object")
	// A container with its own @type is an entity too, after its @graph items.
	b := CheckBlock(1, 1, `{"@context": "https://schema.org", "@type": "WebSite", "name": "A", "url": "u", "@graph": {"@type": "Person"}}`)
	if len(b.Entities) != 2 || b.Entities[0].Path != "@graph" || b.Entities[1].Path != "" {
		t.Errorf("entities = %#v", b.Entities)
	}
}

func TestRootListNeedsContextOnEveryItem(t *testing.T) {
	b := CheckBlock(1, 1, `[
		{"@context": "https://schema.org", "@type": "WebSite", "name": "A", "url": "u"},
		{"@type": "WebSite", "name": "B", "url": "v"}
	]`)
	wantMessages(t, b, "error: [1]: missing @context")
	if b.Entities[1].Path != "[1]" {
		t.Errorf("path = %q", b.Entities[1].Path)
	}
}

func TestProductOffersNeedAPriceAndACurrency(t *testing.T) {
	b := CheckBlock(1, 1, `{"@context": "https://schema.org", "@type": "Product", "name": "Kettle", "image": "k.png",
		"description": "Boils water", "brand": {"@type": "Brand", "name": "Acme"}, "gtin13": "0123456789012",
		"offers": [{"@type": "Offer", "price": "20.00", "priceCurrency": "USD", "availability": "https://schema.org/InStock"},
		           {"@type": "Offer", "price": 0}, "free"]}`)
	wantMessages(t, b,
		`error: Product offers[1]: missing required one of "priceCurrency", "priceSpecification"`,
		`warning: Product offers[1]: missing recommended "availability"`,
		`error: Product offers[2]: expected an Offer object`,
	)
}

func TestProductWithOnlyAReviewNeedsNoOffers(t *testing.T) {
	b := CheckBlock(1, 1, `{"@context": "https://schema.org", "@type": "Product", "name": "Kettle", "review": {"@type": "Review"}}`)
	if got := messages(b.Entities[0].Findings, Error); len(got) != 0 {
		t.Errorf("errors = %q", got)
	}
	if got := messages(b.Entities[0].Findings, Warning); len(got) != 4 {
		t.Errorf("warnings = %q, want 4", got)
	}
}

func TestArticleNeedsAHeadlineAndEmptyValuesCountAsMissing(t *testing.T) {
	b := CheckBlock(1, 1, `{"@context": "https://schema.org", "@type": ["https://schema.org/BlogPosting", "Thing"], "headline": "  ", "author": [], "image": "a.png", "datePublished": "2026-01-02", "dateModified": "2026-01-03", "publisher": {"@type": "Organization", "name": "A"}}`)
	if want := []string{"BlogPosting", "Thing"}; !reflect.DeepEqual(b.Entities[0].Types, want) {
		t.Errorf("types = %q, want %q", b.Entities[0].Types, want)
	}
	wantMessages(t, b,
		`error: BlogPosting: missing required "headline"`,
		`warning: BlogPosting: missing recommended "author"`,
		"info: Thing is not a type sdcheck has field rules for; only @context and @type were checked",
	)
	// "schema:" counts as a prefix too, and null and {} are missing.
	b = CheckBlock(1, 1, `{"@context": "https://schema.org", "@type": "schema:Article", "headline": "H", "image": null, "author": {}, "datePublished": 1, "dateModified": true, "publisher": "P"}`)
	wantMessages(t, b,
		`warning: Article: missing recommended "image"`,
		`warning: Article: missing recommended "author"`,
	)
}

func TestFAQPageQuestionsNeedANameAndAnAnswerWithText(t *testing.T) {
	b := CheckBlock(1, 1, `{"@context": "https://schema.org", "@type": "FAQPage", "mainEntity": [
		{"@type": "Question", "name": "Why?", "acceptedAnswer": {"@type": "Answer", "text": "Because."}},
		{"@type": "Question", "name": "How?", "acceptedAnswer": {"@type": "Answer"}},
		{"@type": "Answer", "text": "stray"},
		{"@type": "Question", "acceptedAnswer": "Yes"}
	]}`)
	wantMessages(t, b,
		`error: FAQPage mainEntity[1] acceptedAnswer: missing required "text"`,
		`error: FAQPage mainEntity[2]: expected an object with "@type": "Question"`,
		`error: FAQPage mainEntity[3]: missing required "name"`,
		`error: FAQPage mainEntity[3]: acceptedAnswer should be an Answer object with "text"`,
	)
}

func TestBreadcrumbListItemsNeedPositionNameAndItemExceptTheLast(t *testing.T) {
	b := CheckBlock(1, 1, `{"@context": "https://schema.org", "@type": "BreadcrumbList", "itemListElement": [
		{"@type": "ListItem", "position": 1, "item": {"@id": "https://a.test/", "name": "Home"}},
		{"@type": "ListItem", "position": 2, "name": "Docs"},
		{"@type": "ListItem", "name": "Page"}
	]}`)
	wantMessages(t, b,
		`error: BreadcrumbList itemListElement[1]: missing required "item"`,
		`error: BreadcrumbList itemListElement[2]: missing required "position"`,
	)
	b = CheckBlock(1, 1, `{"@context": "https://schema.org", "@type": "BreadcrumbList", "itemListElement": [{"position": 1, "item": "https://a.test/"}, 7]}`)
	wantMessages(t, b,
		`error: BreadcrumbList itemListElement[0]: missing required "name"`,
		`error: BreadcrumbList itemListElement[1]: expected a ListItem object`,
	)
}

func TestLocalBusinessNeedsANameAndAnAddress(t *testing.T) {
	b := CheckBlock(1, 1, `{"@context": "https://schema.org", "@type": "LocalBusiness", "name": "Cafe", "telephone": "555", "url": "u", "image": "i", "geo": {"latitude": 1}, "openingHours": "Mo-Fr 09:00-17:00"}`)
	wantMessages(t, b,
		`error: LocalBusiness: missing required "address"`,
		`warning: LocalBusiness: missing recommended "priceRange"`,
	)
}

func TestRepeatedTypesReportEachFindingOnce(t *testing.T) {
	b := CheckBlock(1, 1, `{"@context": "https://schema.org", "@type": ["WebSite", "WebSite"], "name": "A"}`)
	wantMessages(t, b, `error: WebSite: missing required "url"`)
}
