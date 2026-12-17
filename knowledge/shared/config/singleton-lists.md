---
description: Terraform blocks that hold at most one element have to become objects in the CRD. How to find them in both plugin libraries, and how to configure them
tags: [task/bump, task/triage, task/config, task/review]
verified: 2026-12-17
sources:
  - https://github.com/crossplane/upjet
---

A block with at most one element belongs in the CRD as an object, not as a list.
Nothing fails when it's forgotten, and changing it after a release is breaking.

**Find them**
- terraform-plugin-sdk: `max_items: 1` in `config/schema.json`. `factory resource
  audit` lists the ones that are still lists.
- terraform-plugin-framework: the schema file never shows it. Search the source of the
  resource for `SizeAtMost(1)` and `SizeBetween(0, 1)` or `SizeBetween(1, 1)`, also in
  functions that return blocks. A block that the code reads as a single pointer is one
  as well, even without a validator.
- `nesting_mode: single` is an object already. Leave it alone.
- Look inside converted blocks. The nested ones are what people forget.
- Compare with the API. A list there stays a list, also when Terraform limits it.

**Configure them**
- terraform-plugin-sdk: `SingletonListEmbedder` as a schema traverser converts all of
  them.
- terraform-plugin-framework: the traverser doesn't see them. Call
  `r.AddSingletonListConversion("<terraform path>", "<CRD path>")` for each one. A
  nested block needs `[*]` after every parent: `"metadata[*].iceberg"`.

**An existing list in a released CRD stays a list** until the kind gets a new API
version. If a bump adds "at most one" to an existing block, report it and don't
convert it.
