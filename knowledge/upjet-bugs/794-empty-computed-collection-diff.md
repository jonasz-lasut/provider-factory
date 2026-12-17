---
description: "An empty list, set or map that is optional and computed shows a difference on every reconcile"
tags: [task/triage, task/config]
verified: 2026-12-17
issue: https://github.com/crossplane/upjet/issues/794
status: open
---

**Applies to:** terraform-plugin-sdk resources.

**Sign:** an update on every reconcile. If the argument replaces the object, the update
is refused: `cannot change the value of the argument "email_filter.#" from "" to ""`.
`terraform plan` shows no change.
