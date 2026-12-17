---
description: How to find out what changed between two versions of the Terraform provider. Compare config/schema.json of both first, how to read each difference, and what the schema can't show
tags: [task/bump]
verified: 2026-12-17
---

`config/schema.json` is the input of the code generator, so a comparison of the old
and the new file shows what a bump does before anything is generated. It is shorter
and more reliable than the CRD diff.

Resources built with terraform-plugin-framework keep nested attributes under
`nested_type`. A comparison that walks only `attributes` and `block_types` reports
no change for them.

| Difference at one path | Meaning |
| --- | --- |
| Only in the new schema | Added field or resource |
| Only in the old schema | Removed. Breaking if the resource is generated |
| `type` differs, or a plain type became nested | Type change. Breaking, also for stored objects |
| Optional became required | Breaking |
| Required became optional | Not breaking |
| `sensitive` became true | The field moves to a Secret reference. Breaking |
| `deprecated` became true | Announces a removal in a later release |
| Computed-only field became optional | New argument in `spec`, not breaking |
| Resource `version` went up | Upstream migrates state. Stored objects may not decode |

**The schema doesn't show** defaults, replace-on-change, validators (a list limited
to one element, "exactly one of"), or a changed API call. Read the upstream
changelog of every release in the range, and the diff of `resource.go` for every generated resource that the
schema comparison touches.

Compare only resources in `config/generated.lst`. Report new upstream resources
separately.
