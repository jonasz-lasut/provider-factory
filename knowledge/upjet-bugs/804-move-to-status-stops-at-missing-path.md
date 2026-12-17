---
description: "config.MoveToStatus stops at the first field path that doesn't exist, and the paths after it stay in spec without an error"
tags: [task/triage, task/config, task/bump]
verified: 2026-12-17
issue: https://github.com/crossplane/upjet/issues/804
status: open
---

**Applies to:** every call with more than one path, typically after a bump that removed
or renamed an argument.

**Sign:** fields that the configuration moves to status show up in `spec.forProvider`
of the CRD.

**Workaround:** remove the path that's gone from the call, or use one call per path.
