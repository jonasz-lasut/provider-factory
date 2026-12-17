---
description: A patch branch gets fixes only, cherry-picked one commit at a time and from main, and only for the latest minor
tags: [task/release]
verified: 2026-12-17
---

- Patches go out for the **latest** minor only.
- Merge the fix to `main` first, then cherry-pick it with `git cherry-pick -x`. A
  commit that mixes a fix with other work has to be split before.
- Tests that belong to the fix travel with it. Features, refactoring, Terraform
  provider bumps and CRD changes don't.
- Run `make generate` on the branch after the cherry-pick. Generated files differ
  between lines, so never resolve a conflict in them by hand.
- A fix that doesn't apply cleanly goes to a maintainer.
