---
description: A Terraform provider bump moves the pin to the next upstream release only, one release per pull request, and waits while an earlier bump is open or labelled needs:maintainer-intervention
tags: [task/bump]
verified: 2026-12-17
---

Move the pin to the **next** upstream release, never to the latest when several are
pending. Each release gets its own pull request, opened only after the previous one
is merged. A bump labelled `needs:maintainer-intervention` blocks every later bump.

**Why:** a breaking change, its upgrade notes and its end-to-end result then belong
to one upstream release, and a release of the provider can be cut between two bumps.

**How to apply**
- Order releases by semantic version, not by publication date. Skip drafts and
  pre-releases.
- A bump changes every pin together: the version in the `Makefile`, the commit SHA
  where the repository pins one, and the module version in `go.mod`. A bump that
  changes only the `Makefile` generates code for resources that the linked provider
  doesn't have, and the generator panics.
- Keep unrelated dependency updates out of the pull request. Updates that `go mod
  tidy` pulls in through the Terraform provider belong to it.
