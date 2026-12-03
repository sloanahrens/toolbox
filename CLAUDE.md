# toolbox

The operator's machine-local tools for the Gas Town at ~/gt: one Go command per tool under cmd/, logic in internal/ with unit tests. This rig exists because the town's policy (wayfinder claude-rnk8, 2026-11-11) puts operator tools, which a human hand runs read-only against the town, in a rig with a gate, while town function (anything the daemon, a polecat, CI, a landing or a bead depends on) lives in the rig that owns the behaviour: gastown, devops, hm, om.

## Rules for every change

- Go with unit tests. No new shell or Python; a shell file survives only as a thin exec wrapper, Makefile glue, a pre-Go bootstrap or a platform-dictated file, with the reason in its header. Read ~/.claude/docs/standards/test-engineering.md before adding or changing a test.
- Every command's doc comment is its class header: `Class: operator tool. Owner: <role>. Reads: <what>. Writes: <local path or nothing>.` A tool that gains a non-human caller is promoted to town function: file the port bead in the same change.
- Read-only against the town: no writes to Dolt, beads, rig clones or the daemon's files.
- No credentials in code, tests, logs or docs.
- Work stays under ~/gt; never a session scratchpad or /tmp for anything that outlives one command.
- Agents sign their work with their own name, never the operator's; no AI attribution in commits.

## Build

`make gate` (lint, then test) is what the landing gate runs; `make presubmit` (lint, build) is the light pre-submit check; `make install` runs `go install ./cmd/...`, which puts the commands in ~/go/bin by default.
