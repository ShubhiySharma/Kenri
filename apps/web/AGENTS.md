<!-- BEGIN:nextjs-agent-rules -->

## This is NOT the Next.js you know

This version has breaking changes — APIs, conventions, and file structure may all differ from your training data. Read the relevant guide in `node_modules/next/dist/docs/` (resolved from this file's directory; in monorepos the `next` package may not be visible from the repo root) before writing any code. Heed deprecation notices.

This block is written and re-added by `next dev` — verify at `node_modules/next/dist/server/lib/generate-agent-files.js`. Removing it from a diff only re-creates the uncommitted change; committing it with your work keeps the tree clean.

<!-- END:nextjs-agent-rules -->

<!-- BEGIN:nextjs-agent-upgrade -->

## Next.js upgrade reminders

Upgrade reminders emitted by this project's installed Next.js CLI during `next dev` or `next build` are part of the `experimental.agentUpgrade` workflow. Follow these reminders' instructions while respecting user instructions declining upgrades.

<!-- END:nextjs-agent-upgrade -->

## Kenri Web Portal Conventions

- **Static Export (`output: "export"`):** Do not add Next.js Server Actions, dynamic server-rendered routes without static params, or server-only runtime APIs in `apps/web/src`. Use query-param or client-loaded routes (e.g. `/programs/detail?slug=...`).
- **Go WASM Evaluation:** Always evaluate eligibility locally via `kenri.wasm` (`src/lib/wasm.ts` / `eligibility-check.tsx`). Never transmit user answers off-device.
- **No Hardcoded Programs:** Load directory programs from Supabase (`workspace_live_programs`), and keep all copy global (no UK-only or hardcoded sample programs).
- **BYOK AI Keys:** Keep user-provided AI keys strictly in React/memory state for the active tab; never persist them to `localStorage`, `sessionStorage`, cookies, or Supabase.
- **Validation before PR:** Run `pnpm --dir apps/web build`, `pnpm --dir apps/web typecheck`, and `pnpm --dir apps/web test`.
