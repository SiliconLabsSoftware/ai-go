# AGENTS.md — ai-go

Context for AI agents working in this repository.

## Project overview

**ai-go** is a shared Go module (`github.com/SiliconLabsSoftware/ai-go`) for calling Silicon Labs–hosted LLM gateways and related agent tooling from internal tools and services. It is a **single module** with multiple importable packages.

Consumers include Gavel and related internal AI tooling. Prefer editing this library in place when a consumer uses a local `go.work` that includes `../ai-go` (or similar).

See [README.md](./README.md) for package summaries, server/API-key setup, and release tagging.

## Repository layout

| Path              | Purpose                                                                 |
| ----------------- | ----------------------------------------------------------------------- |
| `ai_llm/`         | Server registry, `LlmContext`, vLLM/OpenAI-compatible client, embeddings |
| `ai_util/`        | CLI helpers: print/extract responses, file-edit prompt builders         |
| `ai_agent/`       | Agent backends (Cursor, Copilot, Claude, Codex, OpenCode, unthinking, etc.) |
| `ai_elicit/`      | MCP elicitation helpers (`package elicit`)                              |
| `ai_marketplace/` | `ai-package.json`, plugin sync, and agent marketplace catalogs          |
| `src-dev/`        | Dev/CI CLI (`go run ./src-dev …`); see **src-dev CLI** below             |
| `VERSION`         | Semver `X.Y.Z` (no `v` prefix); must match release tags                 |

## src-dev CLI

Dev-time and CI-time logic for this repo belongs in [`src-dev/main.go`](./src-dev/main.go) (invoked as `go run ./src-dev …`). Prefer extending that CLI over adding ad-hoc scripts or workflow shell for the same jobs.

- Put new commands/subcommands in `src-dev/` (keep entry via `main.go`; split helpers into sibling files in `src-dev/` only when needed).
- **No Cobra, Viper, or other CLI frameworks** under `src-dev/`. Use plain `os.Args` (and stdlib only beyond this module’s own packages / existing deps). Do not add dependencies to `go.mod` just for `src-dev`.
- Reusable library logic belongs in an appropriate package (for version checks, use `util-go/w_dev`); `src-dev` should call those APIs.

Example: release tag vs `VERSION` is `go run ./src-dev version check <tag>` (used by `.github/workflows/release.yml`).

## Development commands

```bash
go build -v ./...
go test ./...
```

CI runs the same on `main` and PRs (see `.github/workflows/go.yml`).

## VERSION bump policy (required for agent work)

Every new unit of work that **starts from `main`** must bump the **patch** level in the root [`VERSION`](./VERSION) file (e.g. `0.1.6` → `0.1.7`).

When an AI agent authors changes in this repo:

1. Check the current git branch.
2. If the work is based on / started from **`main`**, verify whether `VERSION` has already been increased on the current branch relative to `origin/main` (or the merge-base with `main`).
3. **If `VERSION` has not yet been increased** for this line of work, increment the patch component automatically as part of the change set.
4. **If `VERSION` is already higher than on `main`** (bump already done on this branch), **do not bump again**.

Do not bump for drive-by reads, docs-only exploration with no repo edits, or when explicitly told not to. Releases still require tagging `vX.Y.Z` to match `VERSION` (see README).

### How to check

```bash
git branch --show-current
git show origin/main:VERSION 2>/dev/null || git show main:VERSION
cat VERSION
```

Bump only the patch segment unless the user asks for a minor/major bump.

## Coding conventions

- Match existing Go style in the package you edit (`gofmt`, copyright headers, package names).
- Keep changes scoped to the requested package; avoid drive-by refactors across unrelated trees.
- Prefer extending tests next to the package (`*_test.go`) when behavior changes.
- Use the Go version declared in [`go.mod`](./go.mod).

## When editing

- Library API changes affect consumers — prefer additive, backward-compatible changes.
- After behavioral changes, run `go test` for the touched package at minimum (`go test ./ai_llm/`, etc.).
- Do not commit `go.work` or local `replace` directives into this module; consumers use workspaces.
- Dev/CI tooling: extend `src-dev/` (plain Go, no Cobra/Viper); see **src-dev CLI**.
