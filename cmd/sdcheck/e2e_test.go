package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestEndToEnd builds the sdcheck binary and runs it against the fixtures in
// ../../testdata, both as files and served by a local HTTP server on
// 127.0.0.1. Nothing here touches the public internet.
func TestEndToEnd(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the binary")
	}
	bin := filepath.Join(t.TempDir(), "sdcheck")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	fixtures := filepath.Join("..", "..", "testdata")

	var out, stdout string
	// expect runs the binary and checks its exit status; contains and
	// jsonOK then check what that run printed.
	expect := func(name string, want int, args ...string) {
		t.Helper()
		cmd := exec.Command(bin, args...)
		cmd.Dir = fixtures
		var outBuf, errBuf strings.Builder
		cmd.Stdout, cmd.Stderr = &outBuf, &errBuf
		err := cmd.Run()
		stdout = outBuf.String()
		out = stdout + errBuf.String()
		got := 0
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			got = exit.ExitCode()
		} else if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got != want {
			t.Errorf("%s: exit %d, want %d\n%s", name, got, want, out)
		}
	}
	contains := func(name, text string) {
		t.Helper()
		if !strings.Contains(out, text) {
			t.Errorf("%s: output lacks %q\n%s", name, text, out)
		}
	}
	jsonOK := func(name string, want bool) {
		t.Helper()
		var v struct{ OK *bool }
		if err := json.Unmarshal([]byte(stdout), &v); err != nil || v.OK == nil || *v.OK != want {
			t.Errorf("%s: stdout is not JSON with \"ok\": %v (%v)\n%s", name, want, err, stdout)
		}
	}

	expect("article passes", 0, "article.html")
	contains("article summary", "PASS: 2 JSON-LD blocks, 2 entities, 0 errors, 0 warnings")
	expect("@graph passes with warnings", 0, "graph.html")
	expect("missing fields fail", 1, "missing-fields.html")
	contains("missing address reported", `LocalBusiness: missing required "address"`)
	expect("invalid JSON fails", 1, "invalid-json.html")
	contains("invalid JSON line", "invalid JSON at line 11, column 1")
	expect("bad @context fails", 1, "bad-context.html")
	expect("no JSON-LD fails", 1, "no-jsonld.html")
	contains("no JSON-LD reported", "no JSON-LD found")
	expect("JSON output for a pass", 0, "--json", "article.html")
	jsonOK("JSON output parses (pass)", true)
	expect("JSON output for a failure", 1, "--json", "missing-fields.html")
	jsonOK("JSON output parses (failure)", false)
	expect("missing file", 2, "does-not-exist.html")
	expect("no arguments", 2)
	expect("unknown option", 2, "--strict", "article.html")
	expect("help", 0, "--help")
	contains("help text", "usage: sdcheck")
	expect("version", 0, "--version")
	contains("version text", "sdcheck 0.1.0")

	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.Dir(fixtures)))
	mux.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/article.html", http.StatusFound)
	})
	srv := httptest.NewServer(mux)
	base := srv.URL

	expect("URL: article passes", 0, base+"/article.html")
	contains("URL: source is the URL", "sdcheck: "+base+"/article.html")
	expect("URL: missing fields fail", 1, base+"/missing-fields.html")
	expect("URL: redirect is followed", 0, base+"/redirect")
	expect("URL: 404 cannot be read", 2, base+"/nope.html")
	contains("URL: 404 explained", "could not fetch "+base+"/nope.html")
	expect("URL: JSON output", 1, "--json", base+"/no-jsonld.html")
	jsonOK("URL: JSON parses", false)
	srv.Close()
	expect("URL: connection refused", 2, base+"/article.html")
}
