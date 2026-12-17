---
description: Upstream has a write-only argument such as token_wo with token_wo_version. Expose it as a Secret reference and derive the version from a digest, so users don't have to bump a number
tags: [task/config, task/bump]
verified: 2026-12-17
---

Terraform resends a write-only argument (`<x>_wo`) only when `<x>_wo_version`
changes. Users shouldn't have to raise a number on every rotation, and shouldn't see
`Wo` in a field name.

- If a classic argument `<x>` exists next to it, drop the write-only pair.
- If the write-only argument is the only way to set the secret, expose
  `<x>SecretRef` in `spec` and `<x>Version` in `status`, and derive the version from
  a digest of the secret's value.

**On a bump:** a new `_wo` attribute has to be covered. The schema JSON of Terraform
1.5 has no `write_only` flag, so recognise the pair by its names.
