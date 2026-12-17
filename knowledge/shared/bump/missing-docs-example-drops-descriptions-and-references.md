---
description: A resource whose upstream docs lose their HCL example disappears from provider-metadata.yaml, and with it the field descriptions, generated references and the generated example
tags: [task/bump]
verified: 2026-12-17
sources:
  - https://github.com/crossplane/upjet
---

The docs scraper only keeps documents with an HCL example. If upstream removes the
example, often while deprecating the resource, the next `make generate` succeeds but:
- the CRD loses its field descriptions and its summary ends in `<no value>`;
- references that were derived from the example are gone (`<field>Ref`,
  `<field>Selector`), which is breaking;
- no file is written to `examples-generated/`.

**How to check:** compare the resource keys of `config/provider-metadata.yaml` with
the base branch. A generated resource that's missing is a regression.

**Fix:** set the lost references explicitly in the resource's configuration block.
Explicit references win over derived ones.
