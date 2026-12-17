---
description: "Sensitive map and list arguments have the wrong type under spec.initProvider, so the values are never used"
tags: [task/triage, task/config]
verified: 2026-12-17
issue: https://github.com/crossplane/upjet/issues/836
status: open
---

**Applies to:** sensitive arguments of type map of strings or list of strings.

`spec.forProvider.<name>SecretRef` is right. Under `spec.initProvider` the field has
the same name, but the type of the plain value. A map accepts any entries and reads
them as a Secret reference, a list can't be used at all. There's no error.

**Workaround:** set the reference under `spec.forProvider`.
