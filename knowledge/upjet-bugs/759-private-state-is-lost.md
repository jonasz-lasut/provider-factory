---
description: "The private state of terraform-plugin-framework resources isn't kept between calls"
tags: [task/triage, task/config]
verified: 2026-12-17
issue: https://github.com/crossplane/upjet/issues/759
status: open
---

**Applies to:** framework resources that store something in private state and need it in
a later read, update or delete.

**Sign:** works right after the create, then fails, or behaves as if the resource
belonged to somebody else.

Leave such a resource out until this is fixed, and write the reason next to the
external-name map.
