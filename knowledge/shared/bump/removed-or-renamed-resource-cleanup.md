---
description: After a bump drops or renames a resource, make generate fails in angryjet with undefined kind until the stale zz_generated.managed files are deleted
tags: [task/bump]
verified: 2026-12-17
---

**Symptom:** `make generate` ends with
`angryjet: error: ... zz_generated.managed.go: undefined: <Kind>`. The CRDs are
already regenerated, so the tree looks complete, but the build is broken.

**Cause:** the cleanup step keeps `zz_generated.managed*.go`, and angryjet has to
type-check the package before it can rewrite them.

**Fix:** delete `zz_generated.managed*.go` in every API package that lost a kind,
for both scopes, then run `make generate` again.

**How to apply**
- Remove the resource from the external-name map, the group map, its references and
  every other table in `config/` that names it.
- Delete its examples in both scopes and its row in the README.
- A removed kind is a breaking change. A kind that keeps its group and name while
  the Terraform resource behind it changes isn't, if the fields match.
