---
description: A field that upstream marks as sensitive leaves spec and status and comes back as a SecretRef, handled in place as a security fix and reported as breaking
tags: [task/bump]
verified: 2026-12-17
---

When an attribute gains `sensitive: true`, upjet removes it from `spec.forProvider`,
`spec.initProvider` and `status.atProvider`, and adds `<field>SecretRef` to `spec`. A
comparison of field names in the schema shows nothing, because the attribute is
still there. Compare the flag.

Users notice in two places: manifests that set the value inline, and compositions
that read it from `status`. Nothing can migrate the value, because it has to move
into a Secret.

**How to apply**
- Keep the change. It stops a secret from being shown. Don't override the flag, and
  don't add an API version for it.
- Update the examples: add a Secret and reference it.
- It is still breaking: label the pull request and list the field in the upgrade
  notes.
