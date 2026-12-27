package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestParseArgsReadsOneTargetAndJSON(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want command
	}{
		{[]string{"page.html"}, command{kind: "check", target: "page.html"}},
		{[]string{"--json", "https://a.test/"}, command{kind: "check", target: "https://a.test/", json: true}},
		{[]string{"x", "--help"}, command{kind: "help"}},
		{[]string{"-h"}, command{kind: "help"}},
		{[]string{"--version"}, command{kind: "version"}},
		{nil, command{kind: "usage", problem: "give a file or URL to check"}},
		{[]string{"--json"}, command{kind: "usage", problem: "give a file or URL to check"}},
		{[]string{"a", "b"}, command{kind: "usage", problem: "give one file or URL"}},
		{[]string{"--xml", "a"}, command{kind: "usage", problem: "unknown option --xml"}},
		{[]string{"-"}, command{kind: "check", target: "-"}},
	} {
		if got := parseArgs(tc.args); got != tc.want {
			t.Errorf("parseArgs(%q) = %+v, want %+v", tc.args, got, tc.want)
		}
	}
}

func TestIsURLOnlyTakesHTTPAndHTTPS(t *testing.T) {
	for _, s := range []string{"https://a.test/", "HTTP://a.test/"} {
		if !isURL(s) {
			t.Errorf("isURL(%q) = false", s)
		}
	}
	for _, s := range []string{"httpdocs/index.html", "ftp://a.test/", "page.html"} {
		if isURL(s) {
			t.Errorf("isURL(%q) = true", s)
		}
	}
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// runCapture runs the command and returns its exit status, stdout and stderr.
func runCapture(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestRunChecksAFileAndExitsByTheResult(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.html")
	bad := filepath.Join(dir, "bad.html")
	writeFile(t, good, []byte(`<script type="application/ld+json">{"@context":"https://schema.org","@type":"WebSite","name":"A","url":"https://a.test/"}</script>`))
	writeFile(t, bad, []byte("<p>nothing here</p>"))

	code, out, _ := runCapture(good)
	if code != 0 || !strings.Contains(out, "\nPASS: 1 JSON-LD block, 1 entity, 0 errors, 0 warnings\n") {
		t.Errorf("good: exit %d\n%s", code, out)
	}
	code, out, _ = runCapture("--json", bad)
	var v struct {
		OK     bool   `json:"ok"`
		Source string `json:"source"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatalf("bad: %v\n%s", err, out)
	}
	if code != 1 || v.OK || v.Source != bad {
		t.Errorf("bad: exit %d, ok %v, source %q", code, v.OK, v.Source)
	}
}

func TestRunExits2WhenThePageCannotBeRead(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.html")
	code, out, errOut := runCapture(missing)
	if code != 2 || out != "" || errOut != "sdcheck: could not read "+missing+": no such file or directory\n" {
		t.Errorf("missing: exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if code, _, errOut := runCapture(dir); code != 2 || !strings.Contains(errOut, "it is a directory") {
		t.Errorf("directory: exit %d, stderr %q", code, errOut)
	}
	big := filepath.Join(dir, "big.html")
	writeFile(t, big, bytes.Repeat([]byte("a"), maxPageBytes+1))
	if code, _, errOut := runCapture(big); code != 2 || !strings.Contains(errOut, "the file is larger than 10485760 bytes") {
		t.Errorf("big: exit %d, stderr %q", code, errOut)
	}
	if code, _, errOut := runCapture(); code != 2 || errOut != "sdcheck: give a file or URL to check\nrun `sdcheck --help` for usage\n" {
		t.Errorf("no args: exit %d, stderr %q", code, errOut)
	}
}

func TestRunPrintsHelpAndVersion(t *testing.T) {
	if code, out, _ := runCapture("--help"); code != 0 || !strings.HasPrefix(out, "usage: sdcheck [--json] <file-or-url>\n") {
		t.Errorf("help: exit %d\n%s", code, out)
	}
	if code, out, _ := runCapture("--version"); code != 0 || out != "sdcheck 0.1.0\n" {
		t.Errorf("version: exit %d, %q", code, out)
	}
}

func TestRunFetchesAURL(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/post", func(w http.ResponseWriter, r *http.Request) {
		if ua := r.Header.Get("User-Agent"); ua != "sdcheck/0.1.0" {
			t.Errorf("User-Agent = %q", ua)
		}
		w.Write([]byte(`<script type="application/ld+json">{"@context":"https://schema.org","@type":"Article"}</script>`))
	})
	mux.HandleFunc("/gone", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	})
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/loop", http.StatusFound)
	})
	// /hop/N redirects N times, then serves /post's page.
	mux.HandleFunc("/hop/", func(w http.ResponseWriter, r *http.Request) {
		n, _ := strconv.Atoi(strings.TrimPrefix(r.URL.Path, "/hop/"))
		if n == 0 {
			http.Redirect(w, r, "/post", http.StatusMovedPermanently)
			return
		}
		http.Redirect(w, r, "/hop/"+strconv.Itoa(n-1), http.StatusFound)
	})
	mux.HandleFunc("/big", func(w http.ResponseWriter, r *http.Request) {
		w.Write(bytes.Repeat([]byte(" "), maxPageBytes+1))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	code, out, _ := runCapture(srv.URL + "/post")
	if code != 1 || !strings.HasPrefix(out, "sdcheck: "+srv.URL+"/post\n") || !strings.Contains(out, `error    Article: missing required "headline"`) {
		t.Errorf("post: exit %d\n%s", code, out)
	}
	if code, _, errOut := runCapture(srv.URL + "/hop/9"); code != 1 {
		t.Errorf("10 redirects: exit %d, stderr %q", code, errOut)
	}
	for path, want := range map[string]string{
		"/hop/10": "stopped after 10 redirects",
		"/gone":   "could not fetch " + srv.URL + "/gone: the server answered 404 Not Found",
		"/loop":   "stopped after 10 redirects",
		"/big":    "the response is larger than 10485760 bytes",
	} {
		code, out, errOut := runCapture(srv.URL + path)
		if code != 2 || out != "" || !strings.Contains(errOut, want) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q, want %q", path, code, out, errOut, want)
		}
	}
}
