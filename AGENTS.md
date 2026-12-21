<!-- OPENSPEC:START -->

# OpenSpec Instructions

These instructions are for AI assistants working in this project.

Always open `@/openspec/AGENTS.md` when the request:

- Mentions planning or proposals (words like proposal, spec, change, plan)
- Introduces new capabilities, breaking changes, architecture shifts, or big performance/security work
- Sounds ambiguous and you need the authoritative spec before coding

Use `@/openspec/AGENTS.md` to learn:

- How to create and apply change proposals
- Spec format and conventions
- Project structure and guidelines

Keep this managed block so 'openspec update' can refresh the instructions.

<!-- OPENSPEC:END -->

## Design Proposal Review Document

Every OpenSpec change proposal MUST ship with a human-readable review document so the maintainer can review it without reading raw Markdown.

**When:** after `openspec validate <change-id> --strict` passes, and again whenever `proposal.md`, `design.md`, `tasks.md` or any `specs/**/spec.md` in the change is edited. Do not ask for approval on a proposal whose `review.html` is missing or stale.

**Where:** `openspec/changes/<change-id>/review.html`. It is generated from the change's Markdown artifacts, which stay the source of truth; never edit the HTML by hand to diverge from them. Commit it with the change.

**Format:** one self-contained HTML file (inline CSS, no build step, readable on a phone, light and dark). Use the `show-me` skill to generate the visuals and the information layout: it is the source for the diagram forms (Mermaid `flowchart`, `sequenceDiagram`, `erDiagram`, `classDiagram`, `stateDiagram-v2`, plus diff or pseudocode views where they make the point clearer) and for how dense information is grouped and presented. Render diagrams with Mermaid loaded from a pinned CDN version (`https://cdn.jsdelivr.net/npm/mermaid@11/dist/mermaid.min.js`, `mermaid.initialize({ startOnLoad: true })`). Put each diagram's source in a `<details>` block under it so it is still readable offline.

**Sections, in order:**

1. **Header**: change id, title, validation status, date generated, and a one-paragraph summary.
2. **Decisions needed**: every open question or assumption that needs the maintainer's answer, each with the recommended option. Put this first so it is not missed.
3. **Why** and **What changes**: from `proposal.md`, with **BREAKING** items highlighted.
4. **Impact**: affected capabilities, code, dependencies, infrastructure, and secrets.
5. **Diagrams** (see below).
6. **Requirements**: each requirement from the spec deltas with its scenarios, grouped by capability and by ADDED / MODIFIED / REMOVED.
7. **Design decisions**: each decision with its rationale and the alternatives considered.
8. **Risks and mitigations**, **migration and rollback plan**.
9. **Tasks**: the checklist grouped by section, with progress.

**Diagrams:** include each of the following that applies, and for each one that does not apply write one line saying why it was omitted. Draw them from the real code, schema and specs, not from memory; if they disagree with the code, fix the diagram or flag the discrepancy.

- **Architecture / flow** (Mermaid `flowchart`): current versus proposed system, with the changed parts visibly marked. Include for any change that moves, adds or removes a component.
- **Sequence** (`sequenceDiagram`): one per important request or flow the change touches (for example authenticated request, sign-up, share-link read). Show the actors, services, database and external calls.
- **ER** (`erDiagram`): the tables the change reads or writes, derived from `supabase/migrations/`. Mark added or altered columns, policies or constraints. Include for any data-model, query or authorization change.
- **Class** (`classDiagram`): the main types, interfaces and their relationships in the new or changed code (Go structs and interfaces, TypeScript types). Include whenever new modules or types are introduced.
- **State** (`stateDiagram-v2`): lifecycle of any entity or process whose status changes (for example an item being unclaimed / claimed, a deployment moving from old to new backend). Include when such a lifecycle exists.

Keep labels in diagrams short, quote any label containing punctuation, and use no inline HTML. Because diagrams live inside HTML `<pre>` blocks, escape `<` and `>` as `&lt;` and `&gt;` (for example `&lt;&lt;interface&gt;&gt;` in class diagrams); an unescaped one is parsed as a tag and breaks the diagram.

**Check before handing over:** open the file in a browser, confirm every diagram renders with no Mermaid error, and that the section order above is intact. State in the hand-off message that this was done and where the file is.

## Local Memory

Proactively use local-memory MCP to store, retrieve, update, and analyze memories to maintain context and build expertise over time. Store key insights including lessons learned, architectural decisions, development strategies, and project outcomes. Use semantic search and relationship mapping to find relevant memories across all projects and sessions.

If you are unable to connect directly to the local-memory MCP server, try using jsonrpc directly to the binary (local-memory --mcp).

If you cannot connect to neither the MCP server nor via jsonrpc, try the REST API at http://localhost:3002.

When storing memories, use clear and descriptive titles, tags, and summaries to facilitate easy retrieval. Regularly review and curate stored memories to ensure relevance and accuracy.
