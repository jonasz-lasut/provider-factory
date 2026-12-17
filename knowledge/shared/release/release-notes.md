---
description: What the notes of a nightly cover, where their layout comes from, and what they can't show
tags: [task/release]
verified: 2026-12-17
---

The notes of a nightly cover everything since the last minor release, not since the
previous nightly. `v0.3.0-nightly.5` describes the whole way from `v0.2.0`, with a
link to the changes since `v0.3.0-nightly.4`.

`templates/nightly-notes.md.tmpl` sets the layout, and a provider can replace it with
its own `nightly-notes.md.tmpl`. Everything in the notes is computed: breaking
changes, new resources and fields, dependency and security updates, and the list of
pull requests. `factory nightly notes <provider>` prints the result.

**What they can't show:** a change of behaviour without a CRD change, such as a new
default or a value that upstream stops accepting. Put it into the description of the
pull request, which the notes link to.
