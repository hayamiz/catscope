# Ticket conventions

This directory holds file-based work-item tickets for catscope. Each ticket is
a Markdown file with YAML frontmatter. Tickets are managed by the `ticket`
plugin (`/ticket-create`, `/ticket-check`, `/ticket-triage`, `/ticket-fix`)
and by the project skills `/issue-create`, `/issue-check`, `/issue-triage`,
`/issue-fix`, which follow the same rules.

## Language

- Ticket titles and bodies are written in Japanese.
- File names, the `##` section headings listed below, and the field names and
  values of the frontmatter and of `## Triage` stay in English, because the
  skills parse them.
- Code, paths, identifiers, commands, and quoted UI labels are kept as they
  are.
- Do not put a space between half-width and full-width characters
  (e.g., `mimetype.go`の対応表).
- Write the title as a plain YAML scalar without quotes. Do not start it with
  a backtick or quote, and do not use `: ` (use the full-width `：` instead).

## File naming

- Open / in-progress / blocked tickets: `doc/issues/NNNN-<kebab-subject>.md`
- Resolved tickets: `doc/issues/resolved/NNNN-<kebab-subject>.md`
- `NNNN` is a zero-padded 4-digit sequence. Take the highest number in both
  `doc/issues/` and `doc/issues/resolved/` and add 1. Never reuse numbers.
- `<kebab-subject>` is 2–5 English words in kebab-case.

## Frontmatter schema

```yaml
---
title: <one-line title in Japanese>
type: bug | feature | enhancement | refactor | docs | test | chore
priority: critical | high | medium | low
status: open | in-progress | blocked | resolved
created: YYYY-MM-DD
updated: YYYY-MM-DD
---
```

### type

- **bug** — Something is broken or behaves incorrectly.
- **feature** — New functionality that does not exist yet.
- **enhancement** — Improvement to existing functionality.
- **refactor** — Code restructuring without behavior change.
- **docs** — Documentation updates.
- **test** — Adding or improving tests.
- **chore** — Build, CI, tooling, dependency updates, etc.

### priority

- **critical** — Blocks development or causes data loss / security vulnerability. Fix immediately.
- **high** — Significant impact on usability or correctness. Fix soon.
- **medium** — Notable but not urgent. Fix in normal course of work.
- **low** — Minor or cosmetic. Fix when convenient.

## Body sections

Sections appear in this order.

Required:

- `## Description` — what and why. Include enough context that a reader
  unfamiliar with the conversation can act on it: the symptom or request, how
  it was found, why it matters, and the related files. Use `###` subsections
  (e.g., `### 背景`, `### 再現手順`) when the description is long.

Added by `/ticket-triage`:

```markdown
## Triage

- Complexity: <low|medium|high>
- Mechanical fix: <yes|no>
- Requires user decision: <yes|no>
- Affected files: <count> (<main paths if known>)
- Fix strategy: <in-place|worktree>
- Notes: <short rationale in Japanese>
```

- **Mechanical fix: yes** means the fix can be implemented without ambiguity —
  the correct behavior is clear from the spec, tests, or conventions.
- **Mechanical fix: no** means the fix requires design decisions, trade-offs,
  or clarification from the user.

Added by `/ticket-triage` when `Mechanical fix: no`, or whenever a plan or a
decision is recorded:

- `## Implementation Notes` — concrete plan, alternatives and their
  trade-offs, open questions, specific decision points for the user, and the
  decisions the user has made.

Added on resolution:

- `## Resolution` — what was changed, which tests were added, any follow-ups.
  During a worktree fix, `/ticket-fix` also records `Evaluator:`,
  `human-review:`, and `Review-state:` lines here.

## Lifecycle

- `open` — newly created, not yet resolved (triaged or not).
- `in-progress` — being worked on.
- `blocked` — waiting on external input; keep in the open directory.
- `resolved` — landed on the branch; the file moves to `doc/issues/resolved/`.

There is no `wontfix` status. A ticket that will not be fixed is set to
`resolved` and moved to `doc/issues/resolved/`, and its `## Resolution` starts
with `Won't fix:` followed by the reason.

During a worktree fix the ticket stays `open` in the main tree — its
review-gate progress is recorded as a `Review-state:` marker in
`## Resolution`, not as a `status:` value — and `/ticket-apply` transitions it
`open → resolved` when the fix lands.

Update the `updated` field whenever the substance of a ticket changes. Never
delete ticket files; resolved tickets stay in `doc/issues/resolved/` for
reference. Refer to tickets as `#NNNN` (e.g., `#0001`) in commit messages and
other documents.

## Project integration

Spec: doc/SPEC.md

When a fix changes user-visible behavior, update `doc/SPEC.md` as well.

## Verification

```bash
make lint   # go vet ./... and gofmt check
go test ./...
# When frontend behavior changes:
(cd e2e && npx playwright test)
```

## Concurrency

`/ticket-fix` may work on several tickets in parallel, each in its own git
worktree. To stop two agents from grabbing the same ticket, the `ticket`
plugin takes atomic claim locks under the repo's shared git dir
(`.git/ticket-locks/`, never committed) via the bundled `ticket-state.sh`
script. This protects agents running against the **same clone**; it does not
coordinate across separate clones (e.g. a cloud run vs. a local one), which
rely on git merge-conflict detection plus the `/ticket-apply` human gate.

- `Lock TTL: 2h` — how long a claim lock is honored before a fresh run may
  steal it (assuming the previous owner died).
