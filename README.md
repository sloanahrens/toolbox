# toolbox

Machine-local tools for the Gas Town operator: one Go command per tool under `cmd/`, logic and tests under `internal/`. `make install` installs every command under `cmd/` with `go install` (into `~/go/bin` by default); `make presubmit` (lint, build) is the light check before a submit, and `make gate` (lint, test) is what the landing gate runs.

## Part of Gas Town

This repository is one part of Gas Town.

- [the whole system](https://github.com/sloanahrens/gastown/blob/main/docs/overview.md): start here.
- [gastown](https://github.com/sloanahrens/gastown): the orchestrator that runs the work and lands it.

Placement policy (wayfinder claude-rnk8, 2026-11-11): operator tools (hand-run, read-only against the town) live here; town function lives in the rig that owns the behaviour; configuration, memory and docs stay in `~/.claude`. Each command's doc comment carries its class header; `internal/header` checks it (`TestEveryCommandCarriesAClassHeader` fails a command without one).
