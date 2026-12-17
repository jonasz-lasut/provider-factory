---
description: Upjet drops Terraform private state, so anything a provider stores there for a later read or delete is missing under Crossplane
tags: [task/config, task/bump]
verified: 2026-12-17
sources:
  - https://github.com/crossplane/upjet/issues/759
---

Terraform hands a provider's private state back on every call. Upjet's framework
client doesn't keep it.

Search the upstream source for `.Private`, `SetKey(` and `GetKey(`, on every bump
too. Providers often wrap the access in a helper package, so a search for
`Private.SetKey` alone misses most of it. Read what happens when the key is missing:
- an optional check is skipped: harmless;
- a read is refused: the resource can't work, leave it out;
- a **delete returns without calling the API**: the object stays behind while the
  managed resource is gone. Nothing reports it, so this one needs a test.
