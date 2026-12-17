---
description: "An asynchronous create succeeds, but the external name isn't saved, and the resource is created again"
tags: [task/triage, task/config]
verified: 2026-12-17
issue: https://github.com/crossplane/upjet/issues/632
status: open
---

**Applies to:** asynchronous terraform-plugin-sdk resources whose ID comes from the API.

**Sign:** `crossplane.io/external-create-succeeded` is set and
`crossplane.io/external-name` isn't. Duplicates appear, or the resource is stuck.

One cause is fixed: the state was rebuilt while the create was finishing (commit
`7d567fe` of upjet, after v2.5.1). The issue stays open for the others.

**Workaround:** set the external name by hand and delete the duplicates. Management
policies without `LateInitialize` make it more likely.
