import type { SupabaseClient } from "@supabase/supabase-js";

export const memberPageSize = 25;
export const memberSearchMaxLength = 80;

export interface MemberView<Role extends string = string> {
  search: string;
  role: Role | "";
  page: number;
}

/** Changing the search text or the role always returns to the first page. */
export function changeMemberView<Role extends string>(
  view: MemberView<Role>,
  change: Partial<Pick<MemberView<Role>, "search" | "role">>,
): MemberView<Role> {
  const next = { ...view, ...change };
  if (next.search === view.search && next.role === view.role) return view;
  return { ...next, page: 0 };
}

/** Builds an `ilike` pattern that matches the typed text literally, not as wildcards. */
export function memberNamePattern(search: string): string | null {
  const term = search.trim().slice(0, memberSearchMaxLength);
  return term ? `%${term.replace(/[\\%_]/g, "\\$&")}%` : null;
}

/** Loads one page of `workspace_members`, filtered on the server by display name and role. */
export function fetchMemberPage<Row>(client: SupabaseClient, view: MemberView) {
  const first = view.page * memberPageSize;
  let query = client.from("workspace_members").select("id,display_name,role", { count: "exact" });
  const pattern = memberNamePattern(view.search);
  if (pattern) query = query.ilike("display_name", pattern);
  if (view.role) query = query.eq("role", view.role);
  return query.order("display_name").order("id").range(first, first + memberPageSize - 1)
    .returns<Row[]>();
}
