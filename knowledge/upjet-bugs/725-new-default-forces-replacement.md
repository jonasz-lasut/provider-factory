---
description: "After an upgrade, existing resources refuse to update because a new optional and computed argument replaces the object"
tags: [task/triage, task/config, task/bump]
verified: 2026-12-17
issue: https://github.com/crossplane/upjet/issues/725
status: open
---

**Applies to:** terraform-plugin-framework resources, when upstream adds an argument
with a default and a plan modifier that requires replacement.

**Sign:** `diff contains fields that require resource replacement: AttributeName("...")`
for an argument that the manifest doesn't set. The plan is computed before late
initialization fills the argument in, so it never recovers.

**Workaround:** set the argument in the manifest. In the provider, an initializer can
fill it into `status.atProvider` before the first reconcile.

**On a bump:** look for new arguments with both properties. They break every existing
object of the kind.
