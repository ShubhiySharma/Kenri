import { readFileSync, writeFileSync } from "node:fs";

const config = JSON.parse(readFileSync(new URL("../vercel.json", import.meta.url), "utf8"));
const output = new URL("../apps/web/out/vercel.json", import.meta.url);
const { WORKSPACE_ENABLED, SUPABASE_URL, NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY, SUPABASE_DB_URL } = process.env;
const verifyAuth = process.argv.includes("--verify-auth");

if (WORKSPACE_ENABLED === "true") {
  if (!/^https:\/\/[a-z0-9]{20}\.supabase\.co\/?$/.test(SUPABASE_URL ?? "") ||
      !/^sb_publishable_[A-Za-z0-9_-]+$/.test(NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY ?? "")) {
    throw new Error("Set the workspace project URL and a public Supabase publishable key.");
  }
  const target = new URL(SUPABASE_URL);
  let db;
  try {
    db = new URL(SUPABASE_DB_URL ?? "postgresql://invalid");
  } catch {
    throw new Error("The migration connection URL is invalid.");
  }
  const projectRef = target.hostname.split(".")[0];
  const sameProject = db.hostname === `db.${projectRef}.supabase.co` ||
    (db.hostname.endsWith(".pooler.supabase.com") && db.username.endsWith(`.${projectRef}`));
  if (!sameProject || db.protocol !== "postgresql:" || db.searchParams.get("sslmode") !== "verify-full" || !db.password) {
    throw new Error("The migration URL must verify the TLS hostname and target the same Supabase project as the workspace.");
  }
  if (verifyAuth) {
    await requireGitHubProvider(target);
  }
  const exposed = [
    "auth/v1/authorize", "auth/v1/token", "auth/v1/logout", "auth/v1/user",
    "rest/v1/workspace_members", "rest/v1/workspace_proposals", "rest/v1/workspace_events",
    "rest/v1/workspace_live_programs", "rest/v1/workspace_imports", "rest/v1/rpc/workspace_join", "rest/v1/rpc/workspace_save",
    "rest/v1/rpc/workspace_save_spec", "rest/v1/rpc/workspace_bulk_submit",
    "rest/v1/rpc/workspace_transition", "rest/v1/rpc/workspace_set_role",
    "rest/v1/rpc/workspace_claim_import", "rest/v1/rpc/workspace_update_profile",
    "rest/v1/rpc/workspace_queue_counts", "rest/v1/rpc/workspace_editorial_summary", "rest/v1/workspace_saved_programs",
    "rest/v1/rpc/workspace_start_contributing",
    "rest/v1/rpc/search_live_programs",
  ];
  config.rewrites = exposed.map((route) => ({
    source: `/workspace-api/${route}`,
    destination: `${target.origin}/${route}`,
  }));
  config.headers.push({
    source: "/workspace-api/(.*)",
    headers: [{ key: "Cache-Control", value: "private, no-store" }],
  });
}

if (!verifyAuth && !process.argv.includes("--check")) writeFileSync(output, JSON.stringify(config, null, 2) + "\n");

async function requireGitHubProvider(project) {
  let response;
  try {
    response = await fetch(new URL("/auth/v1/settings", project), {
      headers: { apikey: NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY },
      redirect: "error",
      signal: AbortSignal.timeout(10000),
    });
  } catch {
    throw new Error("Could not reach Supabase Auth to verify the GitHub provider.");
  }
  if (!response.ok) throw new Error(`Supabase Auth settings check failed (HTTP ${response.status}). Verify the project URL and publishable key.`);
  const settings = await response.json().catch(() => null);
  if (settings?.external?.github !== true) {
    throw new Error("Enable the GitHub sign-in provider in Supabase before deploying the contributor workspace.");
  }
}
