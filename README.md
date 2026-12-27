# go-structured-data

`sdcheck` is a small command-line checker for the structured data on one web page. Give it a local HTML file or a URL and it finds the page's JSON-LD, checks it, and tells you what is broken or missing. It exits non-zero when structured data is missing or invalid, so it fits in a CI step or a pre-publish script.

This is the Go version of [blood-structured-data](https://github.com/coreyhaines31/blood-structured-data), with the same checks, messages, output formats and exit codes. There is also a Rust version, [`rust-structured-data`](https://github.com/coreyhaines31/rust-structured-data).

It is one static binary built with the Go standard library only. It has no accounts, no hosted service, no analytics and no telemetry. The only network request it makes is fetching the URL you give it.

## What it checks

`sdcheck` does not do full schema.org validation. It checks these things and nothing else:

- **JSON-LD blocks.** Every `<script type="application/ld+json">` on the page, including several blocks per page, a list of objects in one block, and `@graph`. Blocks inside HTML comments are ignored.
- **Valid JSON.** A block that does not parse is an error, with the page line and column of the problem.
- **`@context`.** Each top-level object needs a `@context` of `https://schema.org` (`http://`, a trailing slash, a list containing it, or an object with `"@vocab": "https://schema.org"` also pass). Missing or any other context is an error. Items in `@graph` inherit the container's context.
- **`@type`.** Each top-level object and each `@graph` item needs a `@type`, as a string or list of strings. `https://schema.org/Product` and `schema:Product` count as `Product`.
- **Common fields for eight types.** Missing required fields are errors and missing recommended fields are warnings. A field that is `null`, `""`, `[]` or `{}` counts as missing. "One of" means any one of the listed fields is enough.

| Type | Required | Recommended |
|---|---|---|
| Article, BlogPosting | `headline` | `image`, `author`, `datePublished`, `dateModified`, `publisher` |
| Product | `name`; one of `offers`, `review`, `aggregateRating` | `image`, `description`, `brand`; one of `sku`, `gtin`, `gtin8`, `gtin12`, `gtin13`, `gtin14`, `mpn` |
| Product `offers` (each) | one of `price`, `lowPrice`, `priceSpecification`; one of `priceCurrency`, `priceSpecification` | `availability` |
| Organization | `name` | `url`, `logo`, `sameAs` |
| WebSite | `name`, `url` | |
| FAQPage | `mainEntity`; each item is a `Question` with `name` and an `acceptedAnswer` that has `text` | |
| BreadcrumbList | `itemListElement`; each item has `position`, `name` (or `item.name`), and `item` (except the last item, the current page) | |
| LocalBusiness | `name`, `address` | `telephone`, `url`, `image`, `geo`, one of `openingHoursSpecification`, `openingHours`, `priceRange` |

These lists follow the fields Google's structured data guides ask for most often, simplified. They are this tool's own choice of what to check, not an official list, and search engines may want more or less.

Other types, such as `Person` or `Recipe`, pass the `@context` and `@type` checks and get an `info` note that their fields were not checked.

**Extra context, not checks.** The report also lists the page's canonical links and Open Graph tags. It warns about more than one canonical link or an empty canonical `href`, and notes when there is no canonical link, no Open Graph, or no `og:title`, `og:type`, `og:image` or `og:url`. These notes never fail the run.

## Build

You need Go 1.24 or newer. CI tests Go 1.24, 1.25, 1.26 and 1.27.

```sh
git clone https://github.com/coreyhaines31/go-structured-data
cd go-structured-data
go build -o sdcheck ./cmd/sdcheck
```

Or install it into `$(go env GOPATH)/bin`:

```sh
go install github.com/coreyhaines31/go-structured-data/cmd/sdcheck@latest
```

**Dependencies:** none. `sdcheck` uses only the Go standard library (`net/http`, `encoding/json`, `html` and friends), so `go.mod` has no `require` lines and building downloads nothing.

## Run

```sh
./sdcheck page.html
./sdcheck https://example.com/blog/post
./sdcheck --json https://example.com/ > report.json
```

A page with missing fields:

```text
$ ./sdcheck testdata/missing-fields.html
sdcheck: testdata/missing-fields.html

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
```

A page with `@graph` that passes with warnings:

```text
$ ./sdcheck testdata/graph.html
sdcheck: testdata/graph.html

JSON-LD block 1 (line 7)
  WebSite at @graph[0]: ok
  Organization at @graph[1]
    warning  Organization: missing recommended "logo"
    warning  Organization: missing recommended "sameAs"
  BreadcrumbList at @graph[2]: ok
  FAQPage at @graph[3]: ok

Page
  canonical       https://acme.test/help
  og:title        Acme Help Center
  info     Open Graph is missing og:type, og:image, og:url

PASS: 1 JSON-LD block, 4 entities, 0 errors, 2 warnings
```

`--json` prints the same report as JSON: `source`, `ok`, `errors`, `warnings`, each block with its `index`, `line`, `valid_json`, `findings` and `entities` (each with `path`, `types` and `findings`), page-level `page` findings, `canonical` and `open_graph`. Each finding has a `level` (`error`, `warning` or `info`) and a `message`. Empty lists are `[]`, never `null`.

```sh
./sdcheck --json testdata/missing-fields.html | jq '{ok, errors, warnings}'
```

| Exit status | Meaning |
|---|---|
| 0 | The page has JSON-LD and no errors. Warnings and notes are allowed. |
| 1 | Structured data is missing or has at least one error. |
| 2 | Bad arguments, or the file or URL could not be read. |

URLs can be `http://` or `https://`. `sdcheck` follows up to 10 redirects, gives up after 30 seconds, reads at most 10 MiB, and treats any status other than 2xx as unreadable. It allows `localhost` and private addresses, so you can check a local dev server or a staging site. It honors the standard `HTTPS_PROXY`, `HTTP_PROXY` and `NO_PROXY` environment variables.

The checks are also a Go package, `github.com/coreyhaines31/go-structured-data`: `Analyze(source, html)` returns a `Report` with `Text()`, `JSON()` and `ExitCode()` methods, and `Scan` and `CheckBlock` expose the two steps on their own.

## Test

```sh
go test -race ./...   # unit, fixture and end-to-end tests
go vet ./...
go build ./...
```

The unit tests cover the HTML scanner, the JSON parser's error positions, every type rule, the text and JSON reports, and the command's arguments, file reading and URL fetching. `TestEndToEnd` in `cmd/sdcheck` builds the binary and runs the same 30 checks as the Blood version's `tests/e2e.sh`, against the files in `testdata/` and a local `httptest` server on `127.0.0.1`. The tests never reach the public internet. `go test -short` skips the end-to-end test.

## Limits of v1

- It checks one page per run. It does not crawl.
- It reads only JSON-LD. Microdata and RDFa are not read.
- It checks field presence, not values: it does not check that dates are dates, URLs resolve, images exist, or enumerations such as `availability` use schema.org values.
- Subtypes are not mapped to their parents, so `NewsArticle` or `Restaurant` get only the `@context` and `@type` checks.
- Only top-level objects, `@graph` items, Product offers, FAQ questions and breadcrumb items are checked. Other nested objects, such as an `author` or `publisher`, are not.
- It reads the HTML the server sends. JSON-LD that JavaScript adds after the page loads is not seen.
- It does not follow `<meta http-equiv="refresh">`, does not send cookies, and treats the page as UTF-8.
- If a JSON-LD object repeats a key, the last value wins.
- The tests cover HTTP only, because they never use the public internet. HTTPS uses Go's standard `crypto/tls` with the system's certificate roots.

## Related

If you want help fixing or writing structured data, [Marketing Skills](https://marketing-skills.com) by Corey Haines includes SEO and schema skills for AI agents. [Magister](https://magistermarketing.com/) is a marketing agent platform that gives AI agents marketing context and tools.

## Other Go primitives

Other small open-source tools in the same set of Go primitives:

- [go-analytics](https://github.com/coreyhaines31/go-analytics): a small self-hosted collector for pageviews and custom events
- [go-seo-crawler](https://github.com/coreyhaines31/go-seo-crawler): crawls a site and reports SEO problems
- [go-forms](https://github.com/coreyhaines31/go-forms): a single-binary endpoint that stores HTML form submissions
- [go-links](https://github.com/coreyhaines31/go-links): a short-link and UTM redirector with click reports
- [go-email-verifier](https://github.com/coreyhaines31/go-email-verifier): checks whether an email address can receive mail
- [go-sitemap](https://github.com/coreyhaines31/go-sitemap): checks sitemaps and robots.txt, and generates sitemaps
- [go-og-image](https://github.com/coreyhaines31/go-og-image): writes 1200x630 Open Graph PNG images
- [go-link-preview](https://github.com/coreyhaines31/go-link-preview): reads a page's title, description, and Open Graph and Twitter tags
- [go-uptime](https://github.com/coreyhaines31/go-uptime): checks a site's status, response time, and TLS certificate expiry
- [go-webhooks](https://github.com/coreyhaines31/go-webhooks): stores incoming webhooks and forwards them with retries
- [go-invoice](https://github.com/coreyhaines31/go-invoice): renders an invoice PDF from JSON
- [go-email-auth](https://github.com/coreyhaines31/go-email-auth): checks a domain's SPF, DMARC, and DKIM records
- [go-llms-txt](https://github.com/coreyhaines31/go-llms-txt): checks that a site's llms.txt exists and has the usual shape

## License

MIT. See [LICENSE](LICENSE).
