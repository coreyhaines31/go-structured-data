// Command sdcheck checks the JSON-LD structured data on one HTML page, read
// from a local file or an http:// or https:// URL.
//
// Usage:
//
//	sdcheck [--json] <file-or-url>
//
// It exits 0 when the page has JSON-LD and no errors, 1 when structured data
// is missing or invalid, and 2 when the arguments are wrong or the page could
// not be read.
package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	structureddata "github.com/coreyhaines31/go-structured-data"
)

const version = "0.1.0"

const (
	// maxPageBytes is the largest page sdcheck reads, from a file or a URL.
	maxPageBytes = 10 * 1024 * 1024
	fetchTimeout = 30 * time.Second
	maxRedirects = 10
)

const usage = `usage: sdcheck [--json] <file-or-url>

Checks the JSON-LD structured data on one HTML page.

  <file-or-url>  a local HTML file, or an http:// or https:// URL
  --json         print the report as JSON instead of text
  --help         print this help
  --version      print the version

Exit status: 0 when the page has JSON-LD and no errors, 1 when structured
data is missing or invalid, 2 when the page could not be read.
`

// command is what the command line asks for.
type command struct {
	kind    string // "check", "help", "version" or "usage"
	target  string
	json    bool
	problem string // for "usage": what is wrong with the arguments
}

func parseArgs(args []string) command {
	asJSON := false
	target := ""
	for _, a := range args {
		switch {
		case a == "--help" || a == "-h":
			return command{kind: "help"}
		case a == "--version":
			return command{kind: "version"}
		case a == "--json":
			asJSON = true
		case strings.HasPrefix(a, "-") && a != "-":
			return command{kind: "usage", problem: "unknown option " + a}
		case target != "":
			return command{kind: "usage", problem: "give one file or URL"}
		default:
			target = a
		}
	}
	if target == "" {
		return command{kind: "usage", problem: "give a file or URL to check"}
	}
	return command{kind: "check", target: target, json: asJSON}
}

func isURL(target string) bool {
	lower := strings.ToLower(target)
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

var client = &http.Client{
	Timeout: fetchTimeout,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > maxRedirects {
			return fmt.Errorf("stopped after %d redirects", maxRedirects)
		}
		return nil
	},
}

// readLimited reads r, failing when it holds more than maxPageBytes.
func readLimited(r io.Reader, what string) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, maxPageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxPageBytes {
		return nil, fmt.Errorf("%s is larger than %d bytes", what, maxPageBytes)
	}
	return body, nil
}

// fetch gets url, following up to 10 redirects, and returns the body.
func fetch(target string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "sdcheck/"+version)
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.8")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("the server answered %s", resp.Status)
	}
	return readLimited(resp.Body, "the response")
}

func readFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if info, err := f.Stat(); err == nil && info.IsDir() {
		return nil, errors.New("it is a directory")
	}
	return readLimited(f, "the file")
}

// describe drops the operation and path that Go's file and URL errors
// repeat, since the message already names the target.
func describe(err error) string {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err.Error()
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		if urlErr.Timeout() {
			return fmt.Sprintf("no complete response within %s", fetchTimeout)
		}
		return urlErr.Err.Error()
	}
	return err.Error()
}

// load reads the page at target as UTF-8 text.
func load(target string) (string, error) {
	if isURL(target) {
		body, err := fetch(target)
		if err != nil {
			return "", fmt.Errorf("could not fetch %s: %s", target, describe(err))
		}
		return strings.ToValidUTF8(string(body), "\uFFFD"), nil
	}
	body, err := readFile(target)
	if err != nil {
		return "", fmt.Errorf("could not read %s: %s", target, describe(err))
	}
	return strings.ToValidUTF8(string(body), "\uFFFD"), nil
}

// run runs the command for args and returns the exit status.
func run(args []string, stdout, stderr io.Writer) int {
	cmd := parseArgs(args)
	switch cmd.kind {
	case "help":
		fmt.Fprint(stdout, usage)
		return 0
	case "version":
		fmt.Fprintf(stdout, "sdcheck %s\n", version)
		return 0
	case "usage":
		fmt.Fprintf(stderr, "sdcheck: %s\nrun `sdcheck --help` for usage\n", cmd.problem)
		return 2
	}
	page, err := load(cmd.target)
	if err != nil {
		fmt.Fprintf(stderr, "sdcheck: %s\n", err)
		return 2
	}
	report := structureddata.Analyze(cmd.target, page)
	if cmd.json {
		fmt.Fprint(stdout, report.JSON())
	} else {
		fmt.Fprint(stdout, report.Text())
	}
	return report.ExitCode()
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
