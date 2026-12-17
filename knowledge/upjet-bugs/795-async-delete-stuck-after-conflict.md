---
description: "A managed resource stays in Deleting although the external resource is gone, after a conflict when the finalizer was removed"
tags: [task/triage, task/config]
verified: 2026-12-17
issue: https://github.com/crossplane/upjet/issues/795
status: open
---

**Applies to:** asynchronous resources.

**Sign:** the provider log has `Async delete callback failed` with `the object has been
modified`. Every later reconcile fails to observe the resource, often with 403 or
404 because it no longer exists.

**Workaround:** check that the external resource is gone, then remove the finalizer
`finalizer.managedresource.crossplane.io` by hand.
