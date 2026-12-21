import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { fileURLToPath } from "node:url";
import { createClient } from "@supabase/supabase-js";
import {
  changeMemberView,
  fetchMemberPage,
  memberNamePattern,
  memberPageSize,
} from "../src/lib/workspace-members.ts";

function recordingClient() {
  const requests = [];
  const client = createClient("https://aaaaaaaaaaaaaaaaaaaa.supabase.co", "sb_publishable_fixture", {
    auth: { persistSession: false, autoRefreshToken: false },
    global: {
      fetch: async (input) => {
        requests.push(new URL(typeof input === "string" ? input : input.url));
        return Response.json([{ id: "1", display_name: "Asha Rao", role: "reviewer" }], {
          headers: { "content-range": "0-0/1" },
        });
      },
    },
  });
  return { client, requests };
}

test("member query filters by display name and role on the server", async () => {
  const { client, requests } = recordingClient();
  const result = await fetchMemberPage(client, { search: "  asha ", role: "reviewer", page: 0 });
  assert.equal(result.error, null);
  assert.equal(result.count, 1);
  const query = requests[0].searchParams;
  assert.equal(requests[0].pathname, "/rest/v1/workspace_members");
  assert.equal(query.get("display_name"), "ilike.%asha%");
  assert.equal(query.get("role"), "eq.reviewer");
  assert.equal(query.get("order"), "display_name.asc,id.asc");
});

test("member query sends no filters when search and role are empty", async () => {
  const { client, requests } = recordingClient();
  await fetchMemberPage(client, { search: "   ", role: "", page: 0 });
  const query = requests[0].searchParams;
  assert.equal(query.has("display_name"), false);
  assert.equal(query.has("role"), false);
});

test("member query requests the page that matches the current view", async () => {
  const { client, requests } = recordingClient();
  await fetchMemberPage(client, { search: "", role: "moderator", page: 2 });
  const query = requests[0].searchParams;
  assert.equal(query.get("role"), "eq.moderator");
  assert.equal(query.get("offset"), String(2 * memberPageSize));
  assert.equal(query.get("limit"), String(memberPageSize));
});

test("typed wildcards and backslashes match literally", () => {
  assert.equal(memberNamePattern("100%_a\\b"), "%100\\%\\_a\\\\b%");
  assert.equal(memberNamePattern("   "), null);
  assert.equal(memberNamePattern("x".repeat(200))?.length, 82);
});

test("changing the search or role returns to the first page", () => {
  const onThirdPage = { search: "asha", role: "", page: 2 };
  assert.deepEqual(changeMemberView(onThirdPage, { search: "rao" }), { search: "rao", role: "", page: 0 });
  assert.deepEqual(changeMemberView(onThirdPage, { role: "admin" }), { search: "asha", role: "admin", page: 0 });
  assert.deepEqual(changeMemberView(onThirdPage, { search: "", role: "reviewer" }), { search: "", role: "reviewer", page: 0 });
});

test("an unchanged filter keeps the current page", () => {
  const onThirdPage = { search: "asha", role: "admin", page: 2 };
  assert.equal(changeMemberView(onThirdPage, { search: "asha" }), onThirdPage);
  assert.equal(changeMemberView(onThirdPage, { role: "admin" }), onThirdPage);
});

test("the admin team panel uses the server-side member query and the page reset", () => {
  const root = fileURLToPath(new URL("../../..", import.meta.url));
  const source = readFileSync(`${root}apps/web/src/app/workspace/workspace.tsx`, "utf8");
  assert.match(source, /fetchMemberPage<Member>\(client, memberView\)/);
  assert.match(source, /changeMemberView\(view, \{ role:/);
  assert.match(source, /changeMemberView\(view, \{ search: memberSearchInput \}\)/);
  assert.doesNotMatch(source, /person\.display_name\.toLowerCase\(\)\.includes/);
});
