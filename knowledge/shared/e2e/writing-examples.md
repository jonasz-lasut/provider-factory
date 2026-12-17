---
description: "Conventions for examples that survive a shared test account and parallel runs: names, references, deletion protection, scope parity"
tags: [task/e2e, task/config]
verified: 2026-12-17
---

- One file per kind and scope, the same content apart from scope: the namespaced one
  adds `namespace`, and its Secret references have no `namespace`.
- Link resources with a selector on a label whose value is unique to the file. Two
  resources of one kind in a file link by name.
- Start from the CRD schema, not from `examples-generated/`: that one shows lists
  where the CRD has objects.
- Turn off deletion protection wherever a kind has it.
- If the API keeps names of deleted objects, use a random name.
- An object that several examples need has the same spec in all of them, or another
  name in each.
- An example that can't run unattended gets
  `upjet.upbound.io/manual-intervention: "<reason>"` on **every** manifest.

Check with `make example-lint`, which validates against the CRDs. Don't write another
validator.
