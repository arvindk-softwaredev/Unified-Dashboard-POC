# Unified Dashboard

A dashboard for the [tektoncd](https://github.com/tektoncd) GitHub organization: repository list, upstream tracking (good first issues, bugs, PRs, CI metrics), and charts. The frontend is React + MUI; the backend is Go and proxies the GitHub API.

## Prerequisites

- [Go](https://go.dev/dl/) 1.23+
- [Bun](https://bun.sh/) 1.1+
- GitHub [personal access token](https://github.com/settings/tokens) (recommended) with `public_repo` read access

Without a token the API is limited to **60 requests/hour** and will rate-limit quickly.

## Quick start (local)

### 1. Clone and configure the backend

```bash
cd backend
cp .env.example .env
```

Edit `backend/.env` and set your token:

```env
GITHUB_TOKEN=ghp_your_token_here
```

Do not commit `.env` — it is gitignored.

### 2. Start the API (terminal 1)

```bash
cd backend
make run
```

The server listens on **http://localhost:8081** by default. On startup you should see `GITHUB_TOKEN loaded` and rate-limit info in the logs.

Check health: [http://localhost:8081/api/health](http://localhost:8081/api/health)

### 3. Start the frontend (terminal 2)

```bash
cd frontend
bun install
bun dev
```

Open the URL printed in the terminal (usually **http://localhost:3000**). The dev server proxies `/api/*` to the Go backend.

If the backend uses another port:

```bash
BACKEND_URL=http://localhost:8081 bun dev
```

## Docker Compose (ignore this for now - not verified)

From the repo root:

```bash
cp backend/.env.example backend/.env   # add GITHUB_TOKEN
docker compose -f deploy/docker-compose.yml up --build
```

App: [http://localhost:8080](http://localhost:8080)

## StaticVersion (GitHub Pages)

The dashboard can also be published as a **StaticVersion**: the same React app, but
with no Go backend at serving time. At build time `backend/cmd/snapshot` replays
every read-only API route against the real router and writes each response to a
JSON file, which the frontend reads instead of calling the API.

```
GET /api/repositories                          ->  api/repositories.json
GET /api/tracking/trends                       ->  api/tracking/trends.json
GET /api/repositories/{owner}/{name}/insights  ->  api/repositories/{owner}/{name}/insights.json
                                                   api/meta.json  (snapshot timestamp)
```

Deployed automatically by
[`.github/workflows/deploy-pages.yml`](.github/workflows/deploy-pages.yml) on
every push to `main` and every 6 hours. One-time setup: **Settings → Pages →
Source = "GitHub Actions"**, and ideally add a `DASHBOARD_GITHUB_TOKEN` secret
(a PAT with `public_repo`) — the built-in `GITHUB_TOKEN` works but has a lower
rate limit, and a full snapshot makes several hundred GitHub API calls.

**What differs from the live version**

- Data is only as fresh as the last build. The header shows a **"Data as of …"**
  timestamp instead of the per-request cache indicator, and the per-repository
  **Refresh** button is hidden — there is nothing to refresh against.
- **AI insights are not included.** No `GEMINI_API_KEY` is used, so issues carry
  no complexity rating. The **AI Mode** toggle is hidden entirely and AI Mode is
  forced off, along with the complexity filters it drives.
- Dependabot alert counts read `0` unless the token has `security_events` access
  on each repository.

Build it locally:

```bash
cd frontend
BUN_PUBLIC_STATIC_VERSION=true BUN_PUBLIC_STATIC_VERSION_BASE=/Unified-Dashboard-POC bun run build:static

cd ../backend
make snapshot LIMIT=3     # omit LIMIT for all repositories; needs GITHUB_TOKEN
```

Both write into `frontend/dist/`. Build the frontend first — the snapshot fills
`dist/api/` afterwards. Serve `dist/` under the same base path you built with
(`/Unified-Dashboard-POC/`), or build with `BUN_PUBLIC_STATIC_VERSION_BASE=`
empty to serve it from a domain root.

## Project layout

```
backend/          Go API (GitHub client, cache, tracking)
  cmd/server/     Live HTTP API
  cmd/snapshot/   Renders the API to static JSON for the StaticVersion
frontend/         React + MUI UI (Bun dev server)
deploy/           Docker Compose (local), OpenShift manifests, GitHub Actions deploy
```

## API documentation

Full endpoint reference, trends behavior, and AI mode: **[backend/API.md](backend/API.md)**.

Quick links: `GET /api/health`, `GET /api/repositories`, `GET /api/repositories/{owner}/{name}/insights`, `GET /api/tracking/trends`. Append `?refresh=true` to bypass cache; `?ai_mode=true` enables Gemini issue complexity (requires `GEMINI_API_KEY`).

## Deployment (ignore this for now - not verified)

See [deploy/README.md](deploy/README.md) for Docker Compose and OpenShift (GitHub Actions).
