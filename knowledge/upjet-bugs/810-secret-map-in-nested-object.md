---
description: "Secrets in a map inside a list or a map of objects are written to a path with a literal wildcard, so upstream never gets them"
tags: [task/triage, task/config]
verified: 2026-12-17
issue: https://github.com/crossplane/upjet/issues/810
status: fixed
fixedBy: 4f0ed97a93f0bd99f944239e7aae8be882151746
---

**Applies to:** sensitive map arguments below a list or a map of objects.

**Sign:** the API behaves as if the secret values weren't set. There's no error.

**Solution:** update upjet.
