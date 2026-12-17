---
description: Anthropic models choices as objects with one empty member, which affects manifests, late initialization and offline diffs
tags: [task/config, task/triage, task/bump]
verified: 2026-12-17
---

A choice is an object with exactly one member, and that member is often empty:
`executionIdentity: {serviceAccount: {}}`, `workspaces: {all: {}}`.

- `config/late_init.go` finds every argument that can hold such an object and
  excludes it from late initialization. It reads the schema, so a new one needs only
  `make generate`. If a resource still updates forever, look for a parent that became
  `{}` for another reason.
- The offline diff server reports no change when the only change is that such an
  object is unset, while the reconciler acts on it. `TestObservedResourcesAreUpToDate`
  asks both.
- Nothing refuses two members, or none, before the API does.
