import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import test from "node:test";
import {
  existsSync,
  mkdirSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
const fixtureEnv = {
  ...process.env,
  WORKSPACE_ENABLED: "true",
  SUPABASE_URL: "https://aaaaaaaaaaaaaaaaaaaa.supabase.co",
  NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY: "sb_publishable_fixture",
  SUPABASE_DB_URL: "postgresql://postgres.aaaaaaaaaaaaaaaaaaaa:fixture@aws-1-eu-west-1.pooler.supabase.com:5432/postgres?sslmode=verify-full",
};

function preflight(github, env = fixtureEnv) {
  return spawnSync(process.execPath, ["--input-type=module", "-"], {
    encoding: "utf8",
    env,
    input: `
      import assert from "node:assert/strict";
      globalThis.fetch = async (url, options) => {
        assert.equal(url.href, process.env.SUPABASE_URL + "/auth/v1/settings");
        assert.equal(options.headers.apikey, process.env.NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY);
        assert.equal(options.redirect, "error");
        return Response.json({ external: { github: ${github} } });
      };
      process.argv.push("--verify-auth");
      await import("./scripts/configure-workspace-host.mjs");
    `,
  });
}

test("workspace deploy accepts a matching project with GitHub sign-in enabled", () => {
  const result = preflight(true);
  assert.equal(result.status, 0, result.stderr);
});

test("workspace deploy stops when GitHub sign-in is disabled", () => {
  const result = preflight(false);
  assert.equal(result.status, 1);
  assert.match(result.stderr, /Enable the GitHub sign-in provider/);
  assert.doesNotMatch(result.stderr, /sb_publishable_fixture|:fixture@/);
});

test("workspace deploy rejects a connection for another project", () => {
  const result = preflight(true, {
    ...fixtureEnv,
    SUPABASE_DB_URL: fixtureEnv.SUPABASE_DB_URL.replace("postgres.aaaaaaaaaaaaaaaaaaaa", "postgres.bbbbbbbbbbbbbbbbbbbb"),
  });
  assert.equal(result.status, 1);
  assert.match(result.stderr, /target the same Supabase project/);
});

for (const status of [401, 200]) {
  test(`workspace smoke check ${status === 401 ? "accepts denied" : "rejects exposed"} private routes`, () => {
    const result = spawnSync(process.execPath, ["--input-type=module", "-"], {
      encoding: "utf8",
      env: { ...fixtureEnv, KENRI_PRODUCTION_URL: "https://kenri.example" },
      input: `
        import assert from "node:assert/strict";
        globalThis.setTimeout = (callback) => { callback(); };
        globalThis.fetch = async (input, options) => {
          const url = new URL(input);
          assert.equal(url.origin, "https://kenri.example");
          assert.equal(options.redirect, "error");
          if (url.pathname === "/workspace/") return new Response("<title>Workspace dashboard | Kenri</title>");
          assert.equal(options.headers.apikey, "sb_publishable_fixture");
          if (url.pathname.endsWith("/workspace_live_programs")) return Response.json([]);
          assert.ok(["/workspace_proposals", "/workspace_saved_programs"].some((route) => url.pathname.endsWith(route)));
          return new Response(null, { status: ${status} });
        };
        await import("./scripts/smoke-workspace.mjs");
      `,
    });
    assert.equal(result.status, status === 401 ? 0 : 1, result.stderr);
    if (status === 200) assert.match(result.stderr, /must deny signed-out requests/);
  });
}
test("workspace deploy exposes the catalog search RPC", () => {
  const outputDir = new URL(
    "../out/",
    import.meta.url,
  );

  const output = new URL(
    "vercel.json",
    outputDir,
  );

  const previous = existsSync(output)
    ? readFileSync(output)
    : null;

  try {
    mkdirSync(outputDir, { recursive: true });

    const result = spawnSync(
      process.execPath,
      ["scripts/configure-workspace-host.mjs"],
      {
        encoding: "utf8",
        env: fixtureEnv,
      },
    );

    assert.equal(
      result.status,
      0,
      result.stderr,
    );

    const config = JSON.parse(
      readFileSync(output, "utf8"),
    );

    assert.ok(
      config.rewrites.some(
        (rewrite) =>
          rewrite.source ===
            "/workspace-api/rest/v1/rpc/search_live_programs" &&
          rewrite.destination ===
            `${fixtureEnv.SUPABASE_URL}/rest/v1/rpc/search_live_programs`,
      ),
      "Catalog search RPC rewrite is missing",
    );
  } finally {
    if (previous !== null) {
      writeFileSync(output, previous);
    } else {
      rmSync(output, { force: true });
    }
  }
});