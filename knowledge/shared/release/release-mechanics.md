---
description: Branches, tags and the order of steps for nightly, patch and minor releases of a provider built with the crossplane build submodule
tags: [task/release]
verified: 2026-12-17
sources:
  - https://docs.crossplane.io/latest/guides/extensions-release-process/
  - https://github.com/crossplane/build
---

| Release | Tag | Cut from | Trigger |
| --- | --- | --- | --- |
| Nightly | `v0.N+1.0-nightly.x` | `main` | Factory |
| Patch | `v0.N.x` | `release-0.N` | Factory |
| Minor | `v0.N+1.0` | new branch `release-0.N+1` | Maintainer only |

`x` of a nightly is one more than the highest existing nightly of that minor, and
starts at 1. Count tags, not GitHub releases: a failed run can leave a tag without a
release.

**Order:** tag, GitHub release with notes, publish. The publish workflow copies the
notes from the GitHub release, so the release has to exist first. Mark nightlies as
pre-release.

- Start the publish workflow on `main` or on a `release-*` branch, never on the tag:
  the build only pushes packages from those branches, and reports success otherwise.
  The branch head has to be the tagged commit.
- `make tag` refuses a version with a suffix. The tag workflow accepts it.
- **A nightly isn't picked up by accident.** Crossplane matches version constraints
  with semantic versioning, where `>=v0.3.0` doesn't match `v0.4.0-nightly.1`.
- After publishing, pull the package by its tag and compare the version in its
  metadata. A green workflow isn't proof.
- Don't move or reuse a tag. If a release is broken, cut the next one.
