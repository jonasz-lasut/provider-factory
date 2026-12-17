---
description: Which Renovate pull requests need a closer look before a maintainer merges them, and the known ways they go red
tags: [task/renovate]
verified: 2026-12-17
---

A maintainer merges them by hand. Green CI isn't enough for:
- a minor update of a `0.x` dependency: breaking by convention, although Renovate
  calls it minor;
- major updates;
- upjet, crossplane-runtime and Kubernetes minor updates: they change generated code
  or the runtime.

**Known failures**

| Sign | Cause | Fix |
| --- | --- | --- |
| "go.mod is not tidy" | A `replace` points to a directory that isn't in git, so Renovate can't run Go | Extract the source, `go mod tidy`, push to the branch |
| The same, on a major Go module update | The imports still name the old major version | Rewrite the imports, or close it when the API is different |
| `check-diff` fails after a Go or tool update | The generated code has to be rebuilt | `make generate`, push to the branch |
| Lint fails after a Go update | The linter was built with an older Go | Update the linter in the same pull request |
| Offers upjet `v2.5.1` for `v2.5.1-0.<date>-<sha>` | The pinned commit of `main` sorts below the release tag | Close it if the pin is needed: it's a downgrade |

Renovate stops rebasing a branch that someone else pushed to, unless that author is
in `gitIgnoredAuthors`. A push with the workflow's `GITHUB_TOKEN` starts no CI.

The hosted Renovate app runs no custom commands, so `postUpgradeTasks` do nothing.
