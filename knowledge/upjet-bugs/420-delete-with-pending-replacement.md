---
description: "Deleting a resource with a refused change of an immutable argument panics or creates the resource again"
tags: [task/triage, task/config]
verified: 2026-12-17
issue: https://github.com/crossplane/upjet/issues/420
status: open
---

**Applies to:** terraform-plugin-sdk resources.

The delete reuses the difference that the last observe computed. If it needs a
replacement, the plugin library deletes and creates.

**Sign:** a resource that comes back after its deletion, or a panic in `Apply`. The
managed resource had `refuse to update the external resource` before.

**Workaround:** set the immutable argument back to its real value, wait for
`Synced=True`, then delete.
