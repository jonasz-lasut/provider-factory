---
description: "Values from spec.initProvider are applied again after the create"
tags: [task/triage, task/config]
verified: 2026-12-17
issue: https://github.com/crossplane/upjet/issues/749
status: fixed
fixedBy: 7b0ca4f362e7ecec64ddc819a52a97f5ad4a397d
---

**Applies to:** terraform-plugin-framework resources.

**Sign:** a change that was made outside of Crossplane to an argument in
`spec.initProvider` is reverted.

**Solution:** update upjet.
