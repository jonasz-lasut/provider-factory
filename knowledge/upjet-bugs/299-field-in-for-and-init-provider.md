---
description: "A list or set that is set in both spec.forProvider and spec.initProvider loops on updates or keeps old elements"
tags: [task/triage, task/config]
verified: 2026-12-17
issue: https://github.com/crossplane/upjet/issues/299
status: open
---

**Applies to:** terraform-plugin-sdk resources.

**Sign:** endless updates, `Elements of a set are identified only by their value`, or
elements of the longer `initProvider` list that stay in the external resource.

**Workaround:** set the argument in one of the two places only.
