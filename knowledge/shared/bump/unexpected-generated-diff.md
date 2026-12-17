---
description: "Reasons for generated differences that have nothing to do with the change: a goimports built with another Go version, stale caches, renamed Go types"
tags: [task/bump, task/config]
verified: 2026-12-17
sources:
  - https://github.com/golang/go/issues/52605
---

| What you see | Cause |
| --- | --- |
| Double backticks became curly quotes, or the reverse, in comments of kinds you didn't touch | `goimports` on `PATH` was built with another Go version than in CI |
| Fields or descriptions of the **new** upstream version are missing | Docs or schema came from a cache of the old version |
| Go type names changed, such as `FooStateParameters` to `StateParameters`, while the CRD is the same | A renamed resource changed the order in which colliding names are assigned |
| `import cycle not allowed` after an interrupted run | Half generated resolvers. Delete them and generate again |

Upjet runs `goimports` from `PATH`, not the version in `go.mod`. Install it the way
CI does, with the Go version of `go.mod`: `go install
golang.org/x/tools/cmd/goimports`.

Go 1.27 changed how comments in generated files are formatted. A Go bump across that
version rewrites doc comments and descriptions once. Commit that result.

**How to apply:** `make check-diff` in CI is the judge. A difference that appears
only on one machine is a tooling problem, so don't commit it and don't edit a
generated file by hand.
