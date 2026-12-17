---
description: What Terraform provider v0.2.0 and v0.3.0 changed for existing objects, to recognize errors after an upgrade of the provider
tags: [task/triage, task/bump]
verified: 2026-12-17
---

**v0.2.0: choices that were strings became objects with one empty member.**
`effort: high` is now `effort: {high: {}}`. An object stored in the old shape fails with
`json: cannot unmarshal string into Go struct field`, and its kind's controller can't
list anything. Affected:
- `Agent`: `model.effort`, every `permissionPolicy`, `webFetch.urlSources.userInput`,
  `inlineAgents`. The API fills in `model.effort`, so every `Agent` has one in `status`.
- `SlackChannel` and `SlackWorkspace`: `settings.guestPolicy`, `settings.replyMode`.
- `ComplianceSettings`: `state`.
- Only in `status`: `Deployment`, `ExternalKey`, `TelemetryDestination`.

**v0.3.0: `TelemetryDestination` uses the generally available resource.** Existing
objects stay up to date. `betas` is gone from the spec, so applying an old manifest
fails with `field not declared in schema`. Remove the field.

The way out is in the upgrade notes of the release that has the bump.
