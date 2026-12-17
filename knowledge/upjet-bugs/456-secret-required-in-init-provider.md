---
description: "A required sensitive argument is also required under spec.initProvider"
tags: [task/triage, task/config]
verified: 2026-12-17
issue: https://github.com/crossplane/upjet/issues/456
status: open
---

**Applies to:** kinds with a required sensitive argument, when a manifest uses
`spec.initProvider`.

**Workaround:** set the reference in both places.
