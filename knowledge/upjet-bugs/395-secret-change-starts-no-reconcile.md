---
description: "A changed Secret is noticed only at the next poll, because the controllers don't watch Secrets"
tags: [task/triage, task/config]
verified: 2026-12-17
issue: https://github.com/crossplane/upjet/issues/395
status: open
---

**Applies to:** all sensitive arguments.

**Not a bug of the provider's configuration.** The new value is used at the next
reconcile, which is at most one poll interval away. A change of the managed resource,
such as an annotation, starts one at once.
