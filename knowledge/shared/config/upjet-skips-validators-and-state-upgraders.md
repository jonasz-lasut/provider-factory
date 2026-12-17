---
description: Upjet doesn't run the Terraform provider's config validators or state upgraders, so invalid combinations reach the API and old state shapes aren't migrated
tags: [task/config, task/triage, task/bump]
verified: 2026-12-17
sources:
  - https://github.com/crossplane/upjet
---

The framework client of upjet calls read, plan and apply. It calls neither
`ValidateResourceConfig` nor `UpgradeResourceState`.

- A combination that Terraform refuses, such as "exactly one of a and b", is
  accepted here and fails at the API, or plans a strange change. An offline plan
  doesn't complain either.
- "Required unless x is set" is only in the upstream docs. Copy it into the example.
- An upstream state upgrader is a sign of a changed shape. See the note about stored
  objects.

**How to apply:** when an issue reports a 400 for a combination of fields, read the
validators in the upstream resource first. If they forbid it, the manifest is wrong
and the answer names the rule. Don't write "the provider rejects this value" for
something only a validator refuses.
