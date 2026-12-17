---
description: "A reference can't be generated for an argument of type number"
tags: [task/triage, task/config]
verified: 2026-12-17
issue: https://github.com/crossplane/upjet/issues/91
status: open
---

**Sign:** `make generate` leaves code that doesn't compile: `cannot use
mg.Spec.ForProvider.<Field> (variable of type *float64) as *string value`.

**Workaround:** change the type of the argument to string in the resource's
configuration, with a conversion back to a number, or leave the reference out.
