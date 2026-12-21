<div align="center">

# Kenri

**Global public benefits directory with local-first Go WebAssembly eligibility checks.**

Find public benefits, scholarships, healthcare, and social support by region and need, check eligibility privately in your browser, and follow official agency guidance.

[![Verify](https://github.com/SynthReaper/Kenri/actions/workflows/verify-all.yml/badge.svg)](https://github.com/SynthReaper/Kenri/actions/workflows/verify-all.yml)
[![Code license: Apache 2.0](https://img.shields.io/badge/code-Apache%202.0-145941)](LICENSE)
[![Rulepack license: CC BY 4.0](https://img.shields.io/badge/rulepacks-CC%20BY%204.0-48635a)](LICENSE-DATA)

[Live Portal](https://kenri-sr.vercel.app) · [Quickstart](#run-kenri-locally) · [Workspace](#contribution--moderation-workspace) · [WOCS 2026](#contributing--wocs-2026) · [Roadmap](https://github.com/users/SynthReaper/projects/1)

</div>

---

## Overview

Kenri is a global, cloud-backed directory and local-first eligibility engine designed for public transparency and zero citizen-data exfiltration:

- **Dynamic Global Directory (`/` & `/programs/detail`):** Listings load directly from Supabase (`workspace_live_programs`) across regions worldwide (India, the United States, Canada, the European Union, the United Kingdom, Australia, Singapore, South Africa, and any country added by contributors) with zero hardcoded UI catalogs.
- **Local-First Go WebAssembly Engine (`kenri.wasm`):** Eligibility rules evaluate 100% inside the user's browser tab using three-valued Kleene (`K3`) logic (`eligible`, `ineligible`, `needs_info`, `not_in_force`). Blank answers remain unknown rather than defaulting to "no", and personal answers never leave the browser.
- **Multi-Method Contribution & Moderation (`/workspace`):** Contributors, moderators, reviewers, and admins can author, review, and publish schemes via a single form, bulk CSV/JSON upload, official URL metadata extraction, or browser-memory BYOK AI.

<p align="center">
  <img src="docs/images/eligibility-preview.png" alt="Kenri directory with private checks and filters for region and type of support" width="900">
</p>

---

## Walk through a check

Open any published program with an eligibility check from the directory (for example **Free TV Licence for people aged 75 and over** or **Help to Save** on `/programs/detail`). Start with the blank form, test synthetic answers, and inspect how K3 logic reports met conditions vs missing inputs. Clicking **Clear answers** resets the form and result, and evaluation automatically disables after a rulepack's `review_by` date while keeping official agency links visible.

## Architecture

```mermaid
flowchart LR
    W["/workspace (Form, Bulk CSV/JSON, URL Extractor, BYOK AI)"] --> DB["Supabase (workspace_live_programs + RLS)"]
    Y["Versioned YAML rulepacks"] --> J["checks.json"]
    G["Go K3 evaluator"] --> Wasm["WebAssembly (kenri.wasm)"]
    DB --> P["/programs/detail"]
    J --> P
    Wasm --> P
    Q["Citizen answers (in-tab only)"] --> P
    P --> R["Conditions met, missing inputs, official guidance"]
```

---

## Contribution & Moderation Workspace

Authenticated via GitHub in `/workspace` with PostgreSQL Row-Level Security and optimistic version locking:

| Role | Capabilities |
| --- | --- |
| **Member (`user`)** | Manage profile and save a private shortlist of programs |
| **Contributor** | Submit schemes, attach interactive eligibility rules, and track drafts |
| **Moderator** | Triage submitted listings, approve or request changes, and withdraw outdated listings |
| **Reviewer** | Independently verify official sources and approve/return submissions |
| **Admin / Master Admin** | Publish approved listings live, manage team roles, and audit role changes |

### Four Ways to Add Schemes
1. **Single Form + Interactive Eligibility Rules Builder:** Define `bool` / `int` questions and `require` criteria compiled to `rulepack_spec` for `kenri.wasm`.
2. **Bulk CSV / JSON Upload:** Upload or paste `.csv` / `.json` batches (up to 200 items per transaction) with client-side validation.
3. **Official URL Extractor:** Parse official `.gov`, `.gov.in`, `.europa.eu`, `.gc.ca`, `.gov.au`, `.gov.sg`, `.gov.za`, and `.gov.uk` URLs + guidance text.
4. **Browser-Memory BYOK AI:** Bring your own **Gemini**, **OpenAI**, or **Anthropic** key (held strictly in React tab memory — never persisted to browser storage or sent to Kenri/Supabase) to structure scheme metadata and draft rules from official text.

---

## Run Kenri locally

| Tool | Version | Used for |
| --- | --- | --- |
| Git | Recent | Clone the repository and contribute |
| Go | 1.23+ | Build `kenri.wasm` and run engine/CLI tests |
| Node.js | 24 | Run Next.js static export and verification scripts |
| pnpm | 11.10.0 | Install pinned web dependencies |

```sh
git clone https://github.com/SynthReaper/Kenri.git
cd Kenri
npm install --global pnpm@11.10.0
pnpm --dir apps/web install --frozen-lockfile --ignore-scripts
pnpm --dir apps/web dev
```

Open [localhost:3000](http://localhost:3000). The portal compiles and runs locally without an API key; to populate live directory listings from Supabase and test `/workspace`, configure `NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY` and follow the [cloud workspace guide](apps/docs/workspace.md).

### Full Verification Suite

```sh
# Linux / macOS
node scripts/verify.mjs

# Windows (without GCC for -race)
node scripts/verify.mjs --no-race
```

For production static builds (`pnpm --dir apps/web build`) and Vercel deployment, see the [deployment guide](apps/docs/README.md).

---

## Repository Map

| Path | Contents |
| --- | --- |
| [`apps/web`](apps/web) | Next.js 16 static portal, `/programs/detail` Go WASM checker, and `/workspace` |
| [`packages/engine`](packages/engine) | Go K3 evaluator, conformance fixtures, and WASM bridge |
| [`supabase`](supabase) | PostgreSQL migrations, RLS policies, source staging helpers, and policy test suite |
| [`rulepacks`](rulepacks) | Versioned YAML rulepacks, fixtures, and `checks.json` sources |
| [`tools`](tools) | `rulepack-lint`, `rulepack-test --mutate`, `rulepack-diff`, `bundle`, and `scheme-scaffold` |
| [`apps/monitor`](apps/monitor), [`apps/api`](apps/api), [`apps/worker-packet`](apps/worker-packet) | Freshness/source-diff monitoring, optional Go API, and packet/consent primitives |
| [`docs`](docs) | Architecture Decision Records (`ADR-0001`–`ADR-0011`), [threat model](docs/threat-model.md), and [WOCS handbook](docs/wocs/README.md) |

---

## Contributing & WOCS 2026

We welcome global contributors through **Winter of Code Social (WOCS) 2026** and open source:

1. **Star** [`SynthReaper/Kenri`](https://github.com/SynthReaper/Kenri) first.
2. Pick an unassigned open issue tagged `wocs` + `status/ready` (or [`good first issue`](https://github.com/SynthReaper/Kenri/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22)) and comment `/claim` (max **2 open assigned issues** at a time; use `/unclaim` to release or `/status` to check your quota).
3. Inactive automated `/claim` assignments receive a check-in reminder at **3 days** and expire after **5 days** without a linked open PR (reviewed PRs inactive for **5+ days** are closed automatically, and unmerged closed PRs unassign linked issues).
4. Open your PR with `Closes #<issue>` in the description. Automated CI applies `type/*`, `area/*`, `ai-assisted`, `wocs`, and `level 1`/`2`/`3` labels and runs `verify` + `wocs-guard`.
5. **AI Policy:** AI-assisted contributions are allowed with restrictions and **mandatory human maintainer review**. Disclose AI use in the PR template and be able to explain every line.

See [CONTRIBUTING.md](CONTRIBUTING.md), the [Wiki](https://github.com/SynthReaper/Kenri/wiki), and [GitHub Discussions](https://github.com/SynthReaper/Kenri/discussions) for setup help and RFCs.

---

## Governance and Security

- **Roadmap & Decisions:** [ROADMAP.md](ROADMAP.md) · [GOVERNANCE.md](GOVERNANCE.md) · [ADRs](docs/adr/README.md) · [CHANGELOG.md](CHANGELOG.md)
- **Security & Support:** Report vulnerabilities privately via [SECURITY.md](SECURITY.md) (see [Threat Model](docs/threat-model.md) and [SUPPORT.md](SUPPORT.md)).

## License and citation

- **Licenses:** Code and documentation use [Apache 2.0](LICENSE); rulepack data uses [CC BY 4.0](LICENSE-DATA). See [NOTICE](NOTICE) for attribution and cite via [CITATION.cff](CITATION.cff).
