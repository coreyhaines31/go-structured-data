package structureddata

import (
	"reflect"
	"testing"
)

func TestScanFindsEveryJSONLDBlockWithItsStartingLine(t *testing.T) {
	h := "<html>\n<head>\n<script type=\"application/ld+json\">{\"a\":1}</script>\n<script>var x = '<script type=\"application/ld+json\">';</script>\n<SCRIPT TYPE='Application/LD+JSON; charset=utf-8'>\n{\"b\":2}\n</Script>\n</head></html>"
	want := []Script{
		{Line: 3, Text: `{"a":1}`},
		{Line: 5, Text: "\n{\"b\":2}\n"},
	}
	if got := Scan(h).Scripts; !reflect.DeepEqual(got, want) {
		t.Fatalf("scripts = %#v, want %#v", got, want)
	}
}

func TestScanSkipsJSONLDInsideComments(t *testing.T) {
	page := Scan(`<!-- <script type="application/ld+json">{}</script> --><p>hi</p>`)
	if len(page.Scripts) != 0 {
		t.Fatalf("scripts = %#v, want none", page.Scripts)
	}
}

func TestScanReadsCanonicalLinksAndOpenGraphWithAnyQuoting(t *testing.T) {
	h := `<link rel="alternate canonical" href=" https://example.com/a?x=1&amp;y=2 "><link rel=stylesheet href=/s.css><meta property='og:title' content='Tom &amp; Jerry'><meta name="OG:Image" content=https://example.com/i.png /><meta name="description" content="x">`
	page := Scan(h)
	if want := []string{"https://example.com/a?x=1&y=2"}; !reflect.DeepEqual(page.Canonicals, want) {
		t.Errorf("canonicals = %q, want %q", page.Canonicals, want)
	}
	wantOG := []Meta{
		{Key: "og:title", Content: "Tom & Jerry"},
		{Key: "og:image", Content: "https://example.com/i.png"},
	}
	if !reflect.DeepEqual(page.OG, wantOG) {
		t.Errorf("og = %#v, want %#v", page.OG, wantOG)
	}
}

func TestScanSurvivesTruncatedMarkup(t *testing.T) {
	page := Scan(`<script type="application/ld+json">{"a":`)
	if len(page.Scripts) != 1 || page.Scripts[0].Text != `{"a":` {
		t.Errorf("truncated script = %#v", page.Scripts)
	}
	if og := Scan(`<meta property="og:title`).OG; len(og) != 1 {
		t.Errorf("truncated meta = %#v, want one tag", og)
	}
	for _, h := range []string{"<", "<a = = >", "<!-- never closed", "<script", "<style>x"} {
		if p := Scan(h); len(p.Scripts) != 0 {
			t.Errorf("Scan(%q) found scripts %#v", h, p.Scripts)
		}
	}
}
