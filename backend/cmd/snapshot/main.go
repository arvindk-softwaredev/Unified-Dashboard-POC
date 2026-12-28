// Command snapshot renders the read-only Unified Dashboard API into a tree of
// static JSON files, so the React frontend can be served as the "StaticVersion"
// (GitHub Pages) with no Go backend running.
//
// Each route is replayed against the real chi router from internal/server, so
// the generated files are byte-identical to what the live API returns. A route
// at /api/foo/bar is written to <out>/api/foo/bar.json, which is exactly where
// the StaticVersion frontend looks for it (see frontend/src/api/staticVersion.ts).
//
// AI mode is deliberately never enabled here: the StaticVersion ships without
// Gemini issue-complexity insights, so no GEMINI_API_KEY is needed or used.
//
// Usage:
//
//	GITHUB_TOKEN=ghp_... go run ./cmd/snapshot -out ../frontend/dist
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/unified-dashboard/backend/internal/config"
	ghclient "github.com/unified-dashboard/backend/internal/github"
	"github.com/unified-dashboard/backend/internal/handler"
	"github.com/unified-dashboard/backend/internal/llm"
	"github.com/unified-dashboard/backend/internal/server"
)

// staticVersionFileExt is appended to every API path to form its snapshot file.
const staticVersionFileExt = ".json"

// staticVersionMetaPath is read by the UI to show when the snapshot was built.
// The StaticVersion has no live cache, so this replaces the "Cached" indicator.
const staticVersionMetaPath = "/api/meta"

// staticVersionMeta is the body written to api/meta.json.
type staticVersionMeta struct {
	GeneratedAt     string `json:"generated_at"`
	Organization    string `json:"organization"`
	RepositoryCount int    `json:"repository_count"`
	// AIInsights is always false: the StaticVersion skips Gemini enrichment.
	AIInsights bool `json:"ai_insights"`
}

// repoListEnvelope is the subset of GET /api/repositories needed to enumerate
// the per-repository routes to snapshot.
type repoListEnvelope struct {
	Organization string `json:"organization"`
	Repositories []struct {
		FullName string `json:"full_name"`
	} `json:"repositories"`
}

type snapshotter struct {
	router http.Handler
	outDir string
	log    *slog.Logger
}

func main() {
	outDir := flag.String("out", "../frontend/dist",
		"site root to write into; API files land under <out>/api")
	limit := flag.Int("limit", 0,
		"snapshot only the first N repositories (0 = all); useful for a quick local test")
	delay := flag.Duration("delay", 0,
		"pause between per-repository requests, e.g. 250ms, to go easier on GitHub rate limits")
	flag.Parse()

	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(log)

	cfg := config.Load()
	if !cfg.GitHubAuthenticated() {
		log.Error("GITHUB_TOKEN is not set",
			"why", "a full snapshot makes several hundred requests; unauthenticated GitHub allows ~60/hour")
		os.Exit(1)
	}

	gh := ghclient.NewClient(cfg.GitHubToken)

	// StaticVersion ships without AI insights. Construct the LLM client with an
	// empty key so ai_mode stays a no-op even if GEMINI_API_KEY is in the env.
	llmClient := llm.NewClient("", cfg.GeminiModel)

	h := handler.New(gh, llmClient, cfg.GitHubOrg, log, cfg.CacheTTL)
	s := &snapshotter{
		router: server.New(cfg, h),
		outDir: *outDir,
		log:    log,
	}

	started := time.Now()
	log.Info("building StaticVersion snapshot", "org", cfg.GitHubOrg, "out", *outDir)

	if _, err := s.capture("/api/health"); err != nil {
		log.Warn("health route failed; continuing", "error", err)
	}

	// Repositories must come first: the trends handler reads the repo list out
	// of the shared handler cache that this request fills, and returns empty
	// points if that cache is cold.
	reposBody, err := s.capture("/api/repositories")
	if err != nil {
		log.Error("cannot build a snapshot without the repository list", "error", err)
		os.Exit(1)
	}

	var repos repoListEnvelope
	if err := json.Unmarshal(reposBody, &repos); err != nil {
		log.Error("repository list is not valid JSON", "error", err)
		os.Exit(1)
	}

	for _, route := range []string{"/api/tracking/trends", "/api/tracking/summary"} {
		if _, err := s.capture(route); err != nil {
			// Org-wide aggregations lean on the GitHub search API and can fail
			// on rate limits. The dashboard degrades gracefully without them.
			log.Warn("org route failed; dashboard will fall back", "route", route, "error", err)
		}
	}

	total, failed := 0, 0
	for i, repo := range repos.Repositories {
		if *limit > 0 && i >= *limit {
			log.Info("stopping early", "limit", *limit)
			break
		}

		owner, name, ok := splitFullName(repo.FullName)
		if !ok {
			log.Warn("skipping repository with unusable name", "full_name", repo.FullName)
			continue
		}

		total++
		if _, err := s.capture(fmt.Sprintf("/api/repositories/%s/%s/insights", owner, name)); err != nil {
			failed++
			log.Warn("insights failed; this repository will show an error when expanded",
				"repository", repo.FullName, "error", err)
		}

		if *delay > 0 {
			time.Sleep(*delay)
		}
	}

	meta := staticVersionMeta{
		GeneratedAt:     time.Now().UTC().Format(time.RFC3339),
		Organization:    repos.Organization,
		RepositoryCount: len(repos.Repositories),
		AIInsights:      false,
	}
	metaBody, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		log.Error("failed to encode snapshot metadata", "error", err)
		os.Exit(1)
	}
	if err := s.write(staticVersionMetaPath+staticVersionFileExt, metaBody); err != nil {
		log.Error("failed to write snapshot metadata", "error", err)
		os.Exit(1)
	}

	log.Info("snapshot complete",
		"repositories", total,
		"failed", failed,
		"duration", time.Since(started).Round(time.Second))

	// A handful of per-repo failures is normal (archived repos, permissions).
	// A majority failing means the token or rate limit is the real problem, and
	// publishing that snapshot would quietly replace good data with errors.
	if total > 0 && failed*2 > total {
		log.Error("more than half of the repositories failed; refusing to publish this snapshot",
			"failed", failed, "total", total)
		os.Exit(1)
	}
}

// capture replays apiPath against the in-process router and writes the response
// body to <out><apiPath>.json. It returns the body so callers can chain requests.
func (s *snapshotter) capture(apiPath string) ([]byte, error) {
	req := httptest.NewRequest(http.MethodGet, apiPath, nil)
	rec := httptest.NewRecorder()

	started := time.Now()
	s.router.ServeHTTP(rec, req)
	body := rec.Body.Bytes()

	if rec.Code != http.StatusOK {
		return nil, fmt.Errorf("GET %s returned %d: %s", apiPath, rec.Code, truncate(body, 200))
	}
	if err := s.write(apiPath+staticVersionFileExt, body); err != nil {
		return nil, err
	}

	s.log.Info("captured",
		"path", apiPath,
		"bytes", len(body),
		"took", time.Since(started).Round(time.Millisecond))
	return body, nil
}

// write saves body at relPath beneath the output directory, creating parents.
func (s *snapshotter) write(relPath string, body []byte) error {
	clean := strings.TrimPrefix(path.Clean("/"+strings.TrimPrefix(relPath, "/")), "/")
	dest := filepath.Join(s.outDir, filepath.FromSlash(clean))

	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return fmt.Errorf("create directory for %s: %w", dest, err)
	}
	if err := os.WriteFile(dest, body, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", dest, err)
	}
	return nil
}

// splitFullName splits "owner/name" and rejects anything that would not be safe
// as a path segment on disk or in a URL.
func splitFullName(fullName string) (owner, name string, ok bool) {
	owner, name, found := strings.Cut(fullName, "/")
	if !found || !safeSegment(owner) || !safeSegment(name) {
		return "", "", false
	}
	return owner, name, true
}

func safeSegment(segment string) bool {
	if segment == "" || segment == "." || segment == ".." {
		return false
	}
	return !strings.ContainsAny(segment, `/\`)
}

func truncate(body []byte, max int) string {
	text := strings.TrimSpace(string(body))
	if len(text) <= max {
		return text
	}
	return text[:max] + "…"
}
