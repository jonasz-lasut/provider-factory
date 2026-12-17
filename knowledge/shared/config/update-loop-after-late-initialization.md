---
description: A resource that is Ready but updates on every reconcile, because late initialization left an empty object in the spec or the API fills in nested values
tags: [task/config, task/triage, task/e2e]
verified: 2026-12-17
sources:
  - https://github.com/crossplane/upjet
---

**Symptom:** Synced and Ready are true, the provider log repeats "Updating the
external resource", and the `Test` condition never appears in an end-to-end run.

**Cause 1: empty object in the spec.** Upjet copies observed values into unset
fields. For an observed object without attributes, or one that holds only empty
collections, it creates the parent in `spec` and fills in nothing. The spec then has
`<field>: {}`, the plan unsets the object, and the resource updates forever.
Fix: add the **whole top-level argument** to
`r.LateInitializer.IgnoredFields`. A nested path isn't enough.

**Cause 2: values computed by the API** inside an object that the user set only
partly. Every plan differs. Fix: spell the values out in the example, or ignore the
field in late initialization.

**Cause 3: two alternatives are set**, and the API keeps one. Fix the manifest.

**How to check:** compare `spec.forProvider` with `status.atProvider` of the looping
object. `{}` in `spec` that no manifest set points to cause 1. Reproduce it offline
by planning the saved object against itself, if the repository has such tests.
