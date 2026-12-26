---
name: mini-ci
description: Use when describing, showcasing, or adding the mini-ci project to a portfolio, resume, or OpenCode profile, or when answering questions about mini-ci, the self-hosted Go CI runner with GitHub webhook, Docker executor, pipeline runner, CLI, and SQLite store. Covers architecture, implemented phases, tech stack, commands, and honest resume wording.
---

# mini-ci — self-hosted CI runner in Go

Use the facts in this skill verbatim when writing portfolio entries, resume bullets, or
project summaries. Do **not** invent features that are not listed as implemented.
Where a fact might be stale (phase status, roadmap), prefer the live checks below
over memory.

## One-sentence pitch

mini-ci is a small self-hosted CI runner written in Go: a YAML pipeline runs inside
Docker containers, source is cloned at an exact commit, and job/step/log state is
persisted in SQLite behind a `Store` interface.

## Facts

| Item | Value |
|---|---|
| Module | `github.com/vaibhavmahiwal/Prism` |
| Language | Go 1.26 |
| Key dependencies | `github.com/docker/docker` v27.5.1, `gopkg.in/yaml.v3`, `modernc.org/sqlite` v1.64 (pure Go, no CGO) |
| Runtime requirement | Docker Engine (for real runs); tests need no Docker |
| Database | SQLite, WAL, embedded migration `internal/store/migrations/001_init.sql` |
| Config | Pipeline file `.mini-ci.yml`; CLI flags (no server config yet) |
| Platform | Developed on Windows (PowerShell); Docker via named pipe; WSL2 recommended for Linux parity |

## Resume-ready summary (use as-is)

> Built a self-hosted CI runner in Go with a YAML pipeline parser, a Docker-based
> executor with multiplexed log streaming and cancellation-safe container cleanup,
> a CLI that clones a repo at an exact commit and runs steps in order, and a
> SQLite-backed store for jobs, steps, and logs behind a testable interface.
> (In progress — webhook receiver, worker pool, and live log UI are next.)

Do not drop the "(In progress…)" caveat until the webhook + worker phases land.
The plan's own rule (PLAN §9) is to keep that label until Phase 8 passes.

## Architecture

```
GitHub --webhook--> HTTP server --> job queue --> worker pool       (planned, Phases 5-7)
                        |                             |
                        v                             v
                   SQLite store                  Docker Engine
                   (jobs, steps, logs)        (one container per step)
                        ^                             |
                        '------ log lines <-----------'

Today (implemented):  CLI -> pipeline.ParseFile -> runner.Run -> executor.Docker
                      CLI --repo/--sha--> scm.CloneToTemp (git clone + detached checkout)
```

Dependency rule: `pipeline`, `scm`, `store` never import `worker`/`api`; `worker`
and `runner` depend only on the `Executor` and `Store` interfaces — that is what
makes the run loop unit-testable with a fake executor, no Docker and no database.

## Repository layout

| Path | What it is |
|---|---|
| `cmd/mini-ci/` | CLI entrypoint: `run` subcommand, flags, signal context, exit codes 0/1/2/130 |
| `cmd/exec-try/` | Throwaway spike: run one command in a container |
| `internal/pipeline/` | `.mini-ci.yml` parsing + validation (strict unknown fields) |
| `internal/executor/` | `Executor` interface, `Spec`, `Mount`; Docker implementation (pull-if-missing, `stdcopy` split, deferred force-remove on a fresh context); opt-in integration test |
| `internal/runner/` | Step orchestration: sequential run, stop-at-first-failure, `Result`/`StepResult`, summary table |
| `internal/scm/` | `Clone(ctx, {URL, SHA, Dest})` + `CloneToTemp`: full clone, `--no-checkout`, detached checkout, `GIT_TERMINAL_PROMPT=0` |
| `internal/store/` | `Store` interface, models, sentinel errors; SQLite implementation with embedded migration (WAL, `foreign_keys=ON`, `busy_timeout`, pool capped at 1) |
| `docs/` | `PLAN.md` (master plan/frozen), `README.md` (index), `ARCHITECTURE.md`, `DECISIONS.md` (ADRs), `ROADMAP.md` (status — lags code), `NOTES.md` (engineering log) |

## Pipeline file format

```yaml
name: build-and-test
image: golang:1.26
steps:
  - name: test
    run: go test ./...
  - name: build
    run: go build ./...
```

Validation: image required, at least one step, step names non-empty and unique;
errors name the offending field.

## Implemented features (by phase)

### Phase 1 — Pipeline parser (done)
- `Pipeline`/`Step` structs with YAML tags; `Parse` + `ParseFile`; strict unknown-field rejection.
- Table-driven tests: valid file, missing image, empty steps, empty/duplicate names.

### Phase 2 — Docker executor (done, verified)
- `Executor.Run(ctx, Spec, stdout, stderr) (exitCode, error)`; `Spec` has `Image`, `Command`, `WorkDir`, `Env`, `Labels`, `Mounts`.
- Pulls image if missing (drains the whole pull stream), creates/starts container, copies multiplexed stdout/stderr via `stdcopy`, waits for exit code, force-removes on **every** path using a fresh 15s background context (cancelling a Go context does not stop a container — cleanup must not reuse it).
- Containers always labelled `ci_runner=true` plus caller labels. Cancellation proven by an opt-in test (`MINICI_DOCKER_TEST=1`): container reaches `running`, context cancelled, `context.Canceled` returned, zero labelled containers remain.

### Phase 3 — CLI pipeline run (done; manual Ctrl+C check outstanding)
- `mini-ci run` with `-f/--file`, `-w/--workspace`, `--repo`, `--sha`, `--keep`.
- `runner.Run`: steps in order, stop at first non-pass, later steps `skipped`; distinguishes command failure (`failed`) from infrastructure failure (`errored`) from cancellation; overall precedence `cancelled > errored > failed > passed`.
- `scm.CloneToTemp`: clone at exact SHA into temp dir; caller owns cleanup (`RemoveAll` unless `--keep`); `--file` resolves inside the clone for `--repo`.
- Exit codes: `0` passed, `1` failed, `2` errored/infra/usage, `130` cancelled.
- Verified end-to-end with pass/fail/clone fixtures; Ctrl+C path relies on the executor cancellation test plus `signal.NotifyContext` wiring.

### Phase 4 — SQLite store (code complete; durable CRUD tests pending)
- Models: `Job`, `Step`, `LogLine`; statuses `JobStatus` (`queued/running/passed/failed/cancelled`) and `StepStatus` (`pending/running/passed/failed/errored/skipped/cancelled`).
- Schema: `jobs`, `steps`, `log_lines` with `CHECK`s, `ON DELETE CASCADE`, unique `(job_id, position)` and `(step_id, seq)`, integer-millis timestamps, error-reason columns.
- Interface: `CreateJob`, `GetJob`, `ListJobs` (default limit 50 / cap 200), `UpdateJobStatus` (transactional, validated transitions, conditional update), `CreateSteps`, `ListSteps`, `StartStep`, `FinishStep` (allows `pending|running -> terminal`), `AppendLogLines` (transactional `MAX(seq)+1`), `ListLogLines` (`afterSeq` for SSE resume), `Close`.
- Timestamps are millisecond UTC integers via four helpers (`toMillis`, `fromMillis`, `nullableTime`, `nullableMillis`); `0` means epoch, `NULL` means absent.
- Mapping: runner `errored`/`failed` both persist as job `failed` with a reason; `skipped` is step-only (DECISIONS D-007, still marked proposed in docs — code follows it).

## Data model

| Table | Columns |
|---|---|
| `jobs` | id, repo, clone_url, commit_sha, branch, pipeline_name, status, error, created_at, started_at, finished_at |
| `steps` | id, job_id, name, position, status, exit_code, error, started_at, finished_at |
| `log_lines` | id, step_id, seq, text, created_at |

## Commands

```powershell
go build ./...
go vet ./...
go test ./...                                                     # no Docker needed
$env:MINICI_DOCKER_TEST="1"; go test ./internal/executor -run TestDocker -v
go run ./cmd/exec-try echo hello                                 # Docker smoke test
go run ./cmd/mini-ci run -f .mini-ci.yml -w .                     # local pipeline
go run ./cmd/mini-ci run --repo <url> --sha <sha>                 # clone at SHA
```

## Key design decisions (see `docs/DECISIONS.md` for ADRs)

- `Executor` and `Store` are interfaces — fakes for tests, Docker→Kubernetes and SQLite→Postgres swaps later.
- One container **per step** (documented deviation from the original "one container per pipeline" in PLAN §6): files persist via the workspace bind mount; env/process state do not.
- Full git clone + detached checkout (not shallow) for correctness across hosts; no auth support yet.
- Runner error split: non-nil error only when execution cannot start; command failures live in `Result`.
- Docker integration tests are opt-in (`MINICI_DOCKER_TEST=1`); unit tests use fakes.
- SQLite first; webhook (planned) returns `202` immediately.

## Limitations / security (state these in any public blurb)

- No sandboxing: it runs arbitrary code from repos. Local/throwaway machines only.
- Mounting the Docker socket grants root-equivalent host access.
- Single node, no scaling; no API authentication beyond the (planned) webhook HMAC.
- No secrets management, retries, timeouts, or resource limits yet.
- Windows notes: no `SIGTERM` (only `os.Interrupt`); bind-mount paths differ from Linux.

## Roadmap (what is next)

| Phase | Work |
|---|---|
| 3 wrap-up | Manual Ctrl+C verification; pin `.mini-ci.yml` to `golang:1.26` |
| 4 finish | Durable CRUD tests in `internal/store` |
| 5 | HTTP server + HMAC-verified `/webhook`, `/healthz` |
| 6 | Job queue, worker pool (bounded concurrency), per-job timeout/cancel, graceful shutdown |
| 7 | Step-attributed log streaming, `GET /jobs`, SSE logs, minimal web page |
| 8 | Crash recovery, orphan-container sweep, resource limits, log caps, retries |
| 9 | Dockerfile/compose, Makefile, self-hosting pipeline, README |
| 10 | Stretch: Kubernetes executor, metrics, caching, GitHub status checks |

## Freshness rule

Before quoting status in a portfolio, re-run `git log --oneline -5` and
`go test ./...`, and check `docs/ROADMAP.md`. The roadmap document lags the code
(it still lists Phase 4 as "not started" and was last updated 2026-11-17);
the code and git history are the source of truth.
