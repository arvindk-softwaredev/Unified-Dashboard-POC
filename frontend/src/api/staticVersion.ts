/**
 * StaticVersion = the GitHub Pages build of this dashboard, which runs with no
 * Go backend at all. Instead of calling the API, it reads pre-generated JSON
 * files produced at build time by `backend/cmd/snapshot`.
 *
 * Both flags are inlined at build time by `bun build --env='BUN_PUBLIC_*'`
 * (and exposed to the dev server by `[serve.static] env` in bunfig.toml).
 * When BUN_PUBLIC_STATIC_VERSION is "false", the app behaves exactly as before
 * and talks to the live Go backend.
 *
 * IMPORTANT: every script in package.json must set BOTH variables, even to an
 * empty value. Bun only substitutes BUN_PUBLIC_* variables that are actually
 * set in the environment; an unset one is left as a literal `process.env.X`
 * reference, and `process` does not exist in the browser — the page would fail
 * to boot with "process is not defined".
 */
export const isStaticVersion = process.env.BUN_PUBLIC_STATIC_VERSION === "true";

/**
 * Path prefix the site is served under. A GitHub Pages *project* site lives at
 * /<repo>/, so data files must be requested with that prefix. Empty for a user
 * or org site served from the domain root.
 */
export const staticVersionBasePath = (process.env.BUN_PUBLIC_STATIC_VERSION_BASE ?? "").replace(/\/+$/, "");

/**
 * Maps a live API path to its snapshot file.
 * "/api/repositories" -> "/Unified-Dashboard-POC/api/repositories.json"
 */
export function staticVersionURL(apiPath: string): string {
  return `${staticVersionBasePath}${apiPath}.json`;
}

/** Contents of api/meta.json — tells the UI how fresh the snapshot is. */
export interface StaticVersionMeta {
  generated_at: string;
  organization: string;
  repository_count: number;
  /** Always false today: the StaticVersion is built without Gemini enrichment. */
  ai_insights: boolean;
}
