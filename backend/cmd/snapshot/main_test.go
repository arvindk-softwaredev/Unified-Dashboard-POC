package main

import (
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// stubRouter answers a fixed set of API paths, standing in for the real chi
// router so the snapshot layout can be asserted without calling GitHub.
type stubRouter map[string]string

func (s stubRouter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, ok := s[r.URL.Path]
	if !ok {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		_, _ = io.WriteString(w, `{"error":"not stubbed"}`)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, body)
}

func newTestSnapshotter(t *testing.T, routes stubRouter) *snapshotter {
	t.Helper()
	return &snapshotter{
		router: routes,
		outDir: t.TempDir(),
		log:    slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
}

// TestCaptureWritesPathTheFrontendRequests pins the contract between this
// generator and frontend/src/api/staticVersion.ts: an API path maps to the
// same path with a .json suffix, relative to the site root.
func TestCaptureWritesPathTheFrontendRequests(t *testing.T) {
	cases := []struct {
		apiPath string
		want    string
	}{
		{"/api/repositories", "api/repositories.json"},
		{"/api/tracking/trends", "api/tracking/trends.json"},
		{"/api/repositories/tektoncd/pipeline/insights", "api/repositories/tektoncd/pipeline/insights.json"},
	}

	routes := stubRouter{}
	for _, tc := range cases {
		routes[tc.apiPath] = `{"ok":true}`
	}
	s := newTestSnapshotter(t, routes)

	for _, tc := range cases {
		body, err := s.capture(tc.apiPath)
		if err != nil {
			t.Fatalf("capture(%q): %v", tc.apiPath, err)
		}
		if string(body) != `{"ok":true}` {
			t.Errorf("capture(%q) body = %q", tc.apiPath, body)
		}

		onDisk, err := os.ReadFile(filepath.Join(s.outDir, filepath.FromSlash(tc.want)))
		if err != nil {
			t.Fatalf("expected snapshot file %s: %v", tc.want, err)
		}
		if string(onDisk) != `{"ok":true}` {
			t.Errorf("%s contains %q", tc.want, onDisk)
		}
	}
}

// A non-200 response must not be written: serving an error body as a .json
// file would make the UI render it as empty data instead of failing loudly.
func TestCaptureDoesNotWriteFailedResponses(t *testing.T) {
	s := newTestSnapshotter(t, stubRouter{})

	if _, err := s.capture("/api/repositories/tektoncd/missing/insights"); err == nil {
		t.Fatal("expected an error for a 502 response")
	}
	path := filepath.Join(s.outDir, "api", "repositories", "tektoncd", "missing", "insights.json")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("failed response should not have been written to %s", path)
	}
}

func TestSplitFullNameRejectsUnsafeNames(t *testing.T) {
	cases := []struct {
		in        string
		wantOwner string
		wantName  string
		wantOK    bool
	}{
		{"tektoncd/pipeline", "tektoncd", "pipeline", true},
		{"tektoncd/dashboard.js", "tektoncd", "dashboard.js", true},
		{"pipeline", "", "", false},
		{"tektoncd/..", "", "", false},
		{"../etc/passwd", "", "", false},
		{"tektoncd/a/b", "", "", false},
		{"tektoncd/", "", "", false},
	}

	for _, tc := range cases {
		owner, name, ok := splitFullName(tc.in)
		if ok != tc.wantOK || owner != tc.wantOwner || name != tc.wantName {
			t.Errorf("splitFullName(%q) = (%q, %q, %v), want (%q, %q, %v)",
				tc.in, owner, name, ok, tc.wantOwner, tc.wantName, tc.wantOK)
		}
	}
}

// Writes must stay inside the output directory even if a path tries to escape.
func TestWriteStaysInsideOutputDir(t *testing.T) {
	s := newTestSnapshotter(t, stubRouter{})

	if err := s.write("/api/../../escaped.json", []byte(`{}`)); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(s.outDir), "escaped.json")); !os.IsNotExist(err) {
		t.Error("write escaped the output directory")
	}
	if _, err := os.Stat(filepath.Join(s.outDir, "escaped.json")); err != nil {
		t.Errorf("expected the path to be clamped into the output dir: %v", err)
	}
}
