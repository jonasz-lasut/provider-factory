---
description: "Keys that were removed from a map, such as labels, stay in status.atProvider"
tags: [task/triage, task/config]
verified: 2026-12-17
issue: https://github.com/crossplane/upjet/issues/774
status: open
---

**Applies to:** all map attributes.

The new state is decoded into the old status, and a map only gains keys that way. The
external resource is right, only the status is wrong. A restart doesn't help.

**Workaround:** don't wait for a key to disappear from `status.atProvider`.
