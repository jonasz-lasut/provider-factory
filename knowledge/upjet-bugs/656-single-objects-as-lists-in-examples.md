---
description: "Generated examples show a single nested object as a list with one element"
tags: [task/triage, task/config]
verified: 2026-12-17
issue: https://github.com/crossplane/upjet/issues/656
status: fixed
fixedBy: 760f17e7ad31bf0dace7ccdfe94a5489e42604fc
---

**Applies to:** `examples-generated/` of terraform-plugin-framework resources with
single nested blocks.

**Sign:** an example that was copied from there doesn't pass the validation of the CRD.

**Solution:** update upjet and generate again, or write the field as an object.
