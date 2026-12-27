package structureddata

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func fixture(t *testing.T, name string) Report {
	t.Helper()
	path := "testdata/" + name
	h, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return Analyze(path, string(h))
}

func wantFindings(t *testing.T, what string, got []Finding, want ...Finding) {
	t.Helper()
	if want == nil {
		want = []Finding{}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s:\n  got  %v\n  want %v", what, got, want)
	}
}

func TestCompleteArticlePagePasses(t *testing.T) {
	r := fixture(t, "article.html")
	if !r.OK || r.ExitCode() != 0 || r.Errors != 0 || r.Warnings != 0 {
		t.Fatalf("ok=%v exit=%d errors=%d warnings=%d", r.OK, r.ExitCode(), r.Errors, r.Warnings)
	}
	if len(r.Blocks) != 2 || r.Blocks[0].Line != 11 {
		t.Errorf("blocks = %#v", r.Blocks)
	}
	if want := []string{"https://example.test/blog/checker"}; !reflect.DeepEqual(r.Canonical, want) {
		t.Errorf("canonical = %q", r.Canonical)
	}
	if len(r.OpenGraph) != 4 {
		t.Errorf("open graph = %#v", r.OpenGraph)
	}
	wantFindings(t, "page", r.Page)
}

func TestGraphPagePassesWithWarningsForItsOrganization(t *testing.T) {
	r := fixture(t, "graph.html")
	if !r.OK || r.Errors != 0 || r.Warnings != 2 {
		t.Fatalf("ok=%v errors=%d warnings=%d", r.OK, r.Errors, r.Warnings)
	}
	if len(r.Blocks) != 1 || r.Blocks[0].Line != 7 {
		t.Fatalf("blocks = %#v", r.Blocks)
	}
	e := r.Blocks[0].Entities
	if len(e) != 4 {
		t.Fatalf("entities = %#v", e)
	}
	if e[0].Path != "@graph[0]" || !reflect.DeepEqual(e[0].Types, []string{"WebSite"}) || len(e[0].Findings) != 0 {
		t.Errorf("entity 0 = %#v", e[0])
	}
	wantFindings(t, "entity 1", e[1].Findings,
		Finding{Warning, `Organization: missing recommended "logo"`},
		Finding{Warning, `Organization: missing recommended "sameAs"`},
	)
	if !reflect.DeepEqual(e[2].Types, []string{"BreadcrumbList"}) || len(e[2].Findings) != 0 {
		t.Errorf("entity 2 = %#v", e[2])
	}
	if !reflect.DeepEqual(e[3].Types, []string{"FAQPage"}) || len(e[3].Findings) != 0 {
		t.Errorf("entity 3 = %#v", e[3])
	}
	wantFindings(t, "page", r.Page, Finding{Info, "Open Graph is missing og:type, og:image, og:url"})
}

func TestMissingRequiredFieldsFailThePage(t *testing.T) {
	r := fixture(t, "missing-fields.html")
	if r.OK || r.ExitCode() != 1 || r.Errors != 2 || r.Warnings != 9 {
		t.Fatalf("ok=%v exit=%d errors=%d warnings=%d", r.OK, r.ExitCode(), r.Errors, r.Warnings)
	}
	// The full text report, as the Blood version prints it.
	want := `sdcheck: testdata/missing-fields.html

JSON-LD block 1 (line 5)
  Product
    warning  Product: missing recommended "description"
    warning  Product: missing recommended "brand"
    warning  Product: missing recommended one of "sku", "gtin", "gtin8", "gtin12", "gtin13", "gtin14", "mpn"
    error    Product offers[0]: missing required one of "priceCurrency", "priceSpecification"
    warning  Product offers[0]: missing recommended "availability"

JSON-LD block 2 (line 14)
  LocalBusiness
    error    LocalBusiness: missing required "address"
    warning  LocalBusiness: missing recommended "url"
    warning  LocalBusiness: missing recommended "image"
    warning  LocalBusiness: missing recommended "geo"
    warning  LocalBusiness: missing recommended one of "openingHoursSpecification", "openingHours"
    warning  LocalBusiness: missing recommended "priceRange"

Page
  info     no canonical link
  info     no Open Graph tags

FAIL: 2 JSON-LD blocks, 2 entities, 2 errors, 9 warnings
`
	if got := r.Text(); got != want {
		t.Errorf("text:\n%s\nwant:\n%s", got, want)
	}
}

func TestTextListsEntitiesCanonicalAndOpenGraph(t *testing.T) {
	r := fixture(t, "graph.html")
	text := r.Text()
	for _, line := range []string{
		"\n  WebSite at @graph[0]: ok\n",
		"\n  Organization at @graph[1]\n    warning  Organization: missing recommended \"logo\"\n",
		"\n  canonical       https://acme.test/help\n",
		"\n  og:title        Acme Help Center\n",
		"\n  info     Open Graph is missing og:type, og:image, og:url\n",
		"\nPASS: 1 JSON-LD block, 4 entities, 0 errors, 2 warnings\n",
	} {
		if !strings.Contains(text, line) {
			t.Errorf("text lacks %q:\n%s", line, text)
		}
	}
	if got := Analyze("x", `<script type="application/ld+json">{"@context":"https://schema.org"}</script>`).Text(); !strings.Contains(got, "\n  (no @type)\n    error    missing @type\n") {
		t.Errorf("entity without @type:\n%s", got)
	}
}

func TestInvalidJSONInOneBlockFailsThePageAndNamesTheLine(t *testing.T) {
	r := fixture(t, "invalid-json.html")
	if r.OK || r.Errors != 1 {
		t.Fatalf("ok=%v errors=%d", r.OK, r.Errors)
	}
	if r.Blocks[0].ValidJSON || !r.Blocks[1].ValidJSON {
		t.Errorf("valid_json = %v, %v", r.Blocks[0].ValidJSON, r.Blocks[1].ValidJSON)
	}
	wantFindings(t, "block 1", r.Blocks[0].Findings, Finding{Error, "invalid JSON at line 11, column 1: expected a quoted string"})
	if !reflect.DeepEqual(r.Blocks[1].Entities[0].Types, []string{"Organization"}) {
		t.Errorf("block 2 types = %q", r.Blocks[1].Entities[0].Types)
	}
}

func TestWrongContextAndMissingTypeAreErrors(t *testing.T) {
	r := fixture(t, "bad-context.html")
	if r.Errors != 3 {
		t.Errorf("errors = %d, want 3", r.Errors)
	}
	wantFindings(t, "block 1", r.Blocks[0].Findings, Finding{Error, `unexpected @context "https://schema.example/": expected "https://schema.org"`})
	wantFindings(t, "block 1 entity", r.Blocks[0].Entities[0].Findings)
	wantFindings(t, "block 2", r.Blocks[1].Findings, Finding{Error, "missing @context"})
	wantFindings(t, "block 2 entity", r.Blocks[1].Entities[0].Findings, Finding{Error, "missing @type"})
}

func TestPageWithoutJSONLDFailsAndStillReportsCanonicalAndOpenGraph(t *testing.T) {
	r := fixture(t, "no-jsonld.html")
	if r.OK || len(r.Blocks) != 0 || r.Errors != 1 || r.Warnings != 1 {
		t.Fatalf("ok=%v blocks=%d errors=%d warnings=%d", r.OK, len(r.Blocks), r.Errors, r.Warnings)
	}
	if want := []string{"https://plain.test/a", "https://plain.test/b"}; !reflect.DeepEqual(r.Canonical, want) {
		t.Errorf("canonical = %q", r.Canonical)
	}
	wantFindings(t, "page", r.Page,
		Finding{Error, `no JSON-LD found: the page has no <script type="application/ld+json"> block`},
		Finding{Warning, "2 canonical links; a page should have one"},
		Finding{Info, "Open Graph is missing og:type, og:image, og:url"},
	)
	r = Analyze("x", `<link rel=canonical href=""><script type="application/ld+json">{"@context":"https://schema.org","@type":"WebSite","name":"A","url":"u"}</script>`)
	wantFindings(t, "empty canonical", r.Page,
		Finding{Warning, "a canonical link has an empty href"},
		Finding{Info, "no Open Graph tags"},
	)
	if !r.OK {
		t.Errorf("warnings alone failed the page")
	}
}

func TestJSONReportDecodesBackToTheSameReport(t *testing.T) {
	r := fixture(t, "missing-fields.html")
	out := r.JSON()
	var back Report
	if err := json.Unmarshal([]byte(out), &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, r) {
		t.Errorf("decoded report differs:\n%#v\n%#v", back, r)
	}
	var v struct {
		OK     *bool `json:"ok"`
		Errors *int  `json:"errors"`
		Blocks []struct {
			Entities []struct {
				Types []string `json:"types"`
			} `json:"entities"`
		} `json:"blocks"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatal(err)
	}
	if v.OK == nil || *v.OK || v.Errors == nil || *v.Errors != 2 || v.Blocks[0].Entities[0].Types[0] != "Product" {
		t.Errorf("JSON = %s", out)
	}
	// Empty lists are [] rather than null, and < > & are not escaped.
	empty := fixture(t, "no-jsonld.html").JSON()
	for _, want := range []string{`"blocks": [],`, `<script type=\"application/ld+json\">`, "\n  \"open_graph\": [\n"} {
		if !strings.Contains(empty, want) {
			t.Errorf("JSON lacks %q:\n%s", want, empty)
		}
	}
}
