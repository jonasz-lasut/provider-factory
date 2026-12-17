---
description: Which upstream version a Terraform provider bump goes to. One pull request takes every pending release up to the latest of the current major version, and a new major version gets a pull request of its own
tags: [task/bump]
verified: 2026-12-17
---

Move the pin to the **latest** release of the major version that's pinned now, over as
many releases as are pending. Never cross a major version in the same pull request.
When the current major version has nothing newer, the next bump goes to the first
release of the next major version and to nothing beyond it.

Only one bump is open at a time. Releases that appear meanwhile wait, also while the
open one is labelled `needs:maintainer-intervention`, and the next bump takes them
together.

**How to apply**
- Order releases by semantic version, not by publication date. Skip drafts and
  pre-releases.
- Read the upstream changelog of **every** release in the range. The schema
  comparison shows only the two ends: a field that one release deprecated and a later
  one removed appears as removed, without the deprecation message.
- Name in the pull request the upstream release that each breaking change comes from.
- A bump changes every pin together: the version in the `Makefile`, the commit SHA
  where the repository pins one, and the module version in `go.mod`. A bump that
  changes only the `Makefile` generates code for resources that the linked provider
  doesn't have, and the generator panics.
- Keep unrelated dependency updates out of the pull request. Updates that `go mod
  tidy` pulls in through the Terraform provider belong to it.
