---
description: When the factory cuts a nightly, the order of the steps, and why a nightly can't be published from a tag
tags: [task/release]
verified: 2026-12-17
sources:
  - https://docs.crossplane.io/latest/guides/extensions-release-process/
  - https://github.com/crossplane/build
---

The factory releases only nightlies of the next minor version,
`v0.N+1.0-nightly.x`, from `main`. Minor and patch releases, release branches and
backports are up to the maintainers.

`factory nightly plan` decides: a nightly is due when a file of the package changed
since the last one. The kind of change doesn't matter, so a small fix goes into the
next nightly like a bump does. Docs, tests, examples and CI files don't count.

`x` is one more than the highest existing nightly of that minor, and starts at 1.
Count tags, not GitHub releases: a failed run can leave a tag without a release.

**Order:** tag, GitHub release with notes, publish. The publish workflow copies the
notes from the GitHub release, so the release has to exist first. Nightlies are
marked as pre-release.

- The provider repository's own publish workflow builds the package. Start it on
  `main`, never on the tag: the build pushes nothing from a tag, and reports success
  anyway. The branch head has to be the tagged commit.
- `make tag` refuses a version with a suffix. The tag workflow accepts it.
- **A nightly isn't picked up by accident.** Crossplane matches version constraints
  with semantic versioning, where `>=v0.3.0` doesn't match `v0.4.0-nightly.1`.
- After publishing, look the package up by its tag. A green workflow isn't proof.
- Don't move or reuse a tag. If a nightly is broken, cut the next one.
