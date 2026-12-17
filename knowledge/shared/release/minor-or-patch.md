---
description: Decides whether the changes since the last release make a minor release or a patch release, or no release at all
tags: [task/release]
verified: 2026-12-17
---

Compare the last release of the line with the branch head and classify each change:

| Change | Release |
| --- | --- |
| New kind, field or provider configuration option | Minor |
| Terraform provider bump | Minor |
| Upjet or crossplane-runtime minor bump | Minor |
| Any breaking CRD change | Minor, with upgrade notes |
| Fix for wrong behaviour without a CRD change | Patch |
| Dependency update that closes a vulnerability | Patch |
| Documentation, tests, examples, CI only | None |

The largest one decides. If `main` holds minor and patch changes at once:
- `main` becomes the next nightly of the minor;
- a fix that users need now is cherry-picked to the release branch and released as a
  patch, without the rest.

Judge by the changed files, not by commit types or titles. A commit named `fix` that
changes `package/crds` is not a patch.

A security patch doesn't include a bump of the Terraform provider, even when that's
the only fix for a finding. Report the finding and label it for a maintainer.
