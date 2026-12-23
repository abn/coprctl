---
type: Reference
title: Agent contract
description: Exit codes, event schemas, error objects, and the generated skill.
status: stable
---

# Agent contract

The machine-facing contract is versioned independently of the CLI's human
surface. Breaking it is a major version bump.

## Principles

1. **Discoverable without `--help` parsing.** `coprctl schema` emits the whole
   command tree as JSON.
2. **Deterministic.** Stable field names, stable ordering, no spinners in
   non-TTY mode.
3. **Failure is legible.** Structured error objects with a retryability hint.
4. **Safe by construction.** Destructive operations require explicit consent an
   agent cannot supply by accident.
5. **Cheap in context.** `--fields id,state` keeps only those top-level fields
   of a result, in every output format; a name the result does not have is a
   warning on stderr, never a failure. `log failures` summarises build failures
   instead of ingesting whole logs.

## Exit codes

Codes `1`-`7` keep `copr-cli` meanings for script and muscle-memory
compatibility; `8`+ are new.

| Code | Meaning |
|---|---|
| 0 | Success |
| 1 | Generic failure / bad request |
| 2 | Usage error: unknown command or flag, wrong arguments |
| 3 | No configuration found |
| 4 | Build failed or was canceled; `status`/`monitor` unhealthy |
| 5 | Transport or protocol error |
| 6 | Configuration error |
| 7 | Authentication failed |
| 8 | Not found |
| 9 | Permission denied |
| 10 | Conflict / already exists |
| 11 | Timeout / deadline exceeded |
| 12 | Drift detected (`diff`, `apply --check`, `sync --check`) |
| 13 | Precondition failed |
| 130 | Interrupted |

## Error object

Errors are objects emitted to stderr, with a closed enumeration of codes:

```json
{
  "schema": "coprctl.error/v1",
  "code": "chroot_not_active",
  "message": "chroot 'fedora-38-x86_64' is EOL",
  "hint": "run 'coprctl chroot list --state active'",
  "retryable": false,
  "resource": "owner/project/chroot",
  "exit_code": 13
}
```

## Event stream (`--output jsonl`)

Long-running operations emit one JSON object per line:

```json
{"schema":"coprctl.event/v1","ts":"...","event":"chroot.state","build_id":10653539,"chroot":"srpm-builds","state":"running","previous":"pending"}
{"schema":"coprctl.event/v1","ts":"...","event":"log.line","build_id":10653539,"chroot":"fedora-rawhide-x86_64","stream":"builder-live","seq":1042,"line":"error: ..."}
```

Event kinds include `build.state`, `chroot.state`, `log.line`,
`log.truncated`, `build.finished`, and `error`.

## Discovery and execution

- **`coprctl schema`** emits the command tree as JSON, MCP tool definitions, or
  markdown. Generated from the command registry, so it is always accurate.
- **`coprctl mcp serve`** exposes the same surface as MCP tools over stdio,
  tiered into read (default), write (`--allow-write`), and destructive
  (`--allow-destructive`, which includes write). A command that is not known to
  be read-only counts as write, and the server refuses a call above its tier.
  Commands that need a terminal, such as `auth login`, are not offered. Each
  tool declares the command's flags as arguments and its positionals as the
  array `args`. `--reveal` is left out so secrets stay out of a model's
  context. `build watch` gives up after 10 minutes unless `timeout` says
  otherwise, because the server handles one call at a time. The server runs
  locally as the user who starts it, so the write tier includes local work:
  `try` and `build srpm` build a spec on this machine, and uploads read local
  files. A failed command is a result with `isError` set, holding its output
  and the error object.
- **`coprctl skill print` / `install`** ship agent skills. `coprctl` is
  organized by task and ends with a command list generated from the registry;
  `coprctl-debug` adds the debugging workflow. Their text lives in
  `internal/cli/skills/`, and a test parses every command they show against the
  registry.
  `skill install` writes each skill to a `SKILL.md` under a skills root. With
  no skill name it installs every bundled skill. The root is resolved as:
  `--target <dir>` for an explicit location, `--global` for
  `~/.agents/skills/` (mutually exclusive with `--target`), or the repo-local
  `./.agents/skills/` by default. For a user-level install that every project
  picks up:

  ```bash
  coprctl skill install --global
  ```

All of these are generated from one command registry, so the CLI, completions,
JSON schema, MCP tools, docs, and skills cannot drift. A CI drift check fails
the build if the generated files diverge.