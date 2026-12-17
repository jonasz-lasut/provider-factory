---
description: Order of work for a Terraform provider bump, from pins to the pull request, with the check that ends each step
tags: [task/bump]
verified: 2026-12-17
---

1. **Pins.** Version, commit SHA and Go module. The source target fails if the tag
   doesn't point at the pinned commit. Never change the SHA to make that pass
   without checking where the tag points upstream.
2. **Schema comparison.** List changed, removed and added paths, and new resources.
3. **`make generate`.** Read the log. Parts of the pipeline log an error and still
   exit 0.
4. **Configuration.** New resources, renamed resources, resources to leave out. Commit,
   run `factory resource audit` and settle every hint: a bump adds fields to existing
   kinds too, and those can need a reference.
5. **Wrappers.** Run the unit tests. Tests that compare the wrapper with the real
   upstream provider catch a renamed provider argument, a new write-only attribute
   and a new optional interface.
6. **Recorded manifests** of the diff tests, where a type changed.
7. **Examples and README** in both scopes.
8. **Checks:** `make reviewable`, then `make example-lint`.
9. **Classify** the CRD changes and write the pull request: what changed upstream,
   what changes for users, what wasn't tested.

Commits: the bump with its generated code in one commit, and each added or renamed
resource in its own.
