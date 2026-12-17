---
description: Structure of release notes, how to present breaking changes and upgrade steps, and what to leave out
tags: [task/release]
verified: 2026-12-17
---

1. **Summary.** One or two sentences: what's new and whether the upgrade needs
   action. Then the install manifest.
2. **Before you upgrade**, only with breaking changes. A caution that names the
   affected kinds first. For each: what upstream changed, what **is removed from the
   CRD** and what replaces it, what happens to existing objects, and numbered steps.
   Say whether `spec`, `status` or both changed, and mention compositions that read a
   removed status field.
3. **What's new.** Kinds and fields, with the group.
4. **Fixes.**
5. **Known limitations.** Kinds that haven't passed end-to-end tests.
6. **Dependencies.**

Rules:
- A patch covers the step from the previous release of the same line. A nightly and
  the minor release after it cover everything since the last minor release: the notes
  of `v0.3.0-nightly.5` describe the whole way from `v0.2.0`. Don't repeat the
  migration of an older minor.
- Collect behaviour changes from the upstream changelog at the exact version. The CRD
  diff doesn't show them.
- Say once that field paths apply to both scopes.
- Changes only for Go importers get their own short section.
- State what was tested. Never turn an untested kind into a tested one.

Nightly notes: the summary, the breaking changes, the API changes and the list of
pull requests are enough, with a link that compares the nightly with the one before.
