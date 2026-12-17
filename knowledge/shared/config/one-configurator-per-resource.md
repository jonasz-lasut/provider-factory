---
description: Every resource gets its own AddResourceConfigurator block with the literal Terraform name. No loops over resources and no shared tables
tags: [task/config, task/review]
verified: 2026-12-17
---

Write one `AddResourceConfigurator("<terraform name>", ...)` block per resource, also
when two resources need the same lines. A reader finds everything about a resource by
searching for its Terraform name.

Inside one block, a loop over pairs of paths is fine. A package-level map keyed by
resource name, or a loop over resource names, isn't.

Use plain upjet calls instead of helper packages. Never write pointer helpers: use
`new(value)` with Go 1.26 or newer, and `ptr.To` from `k8s.io/utils/ptr` before that.
