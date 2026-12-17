---
description: Checklist for a new resource or a new field, with what to check, where it's configured, and why tests don't notice when it's missing
tags: [task/bump, task/triage, task/config, task/review]
verified: 2026-12-17
---

`factory resource audit <provider> <base> <head>` lists what's mechanical: missing
references, singleton lists, secrets in plain text, lost descriptions and missing
examples. It prints hints, so decide about each one and say in the pull request why
one is left.

| Check | Where | Why it's easily missed |
| --- | --- | --- |
| External name | External-name map of the right plugin library | A wrong one never creates, or creates twice |
| Group and kind | Group map | The derived group can be the root group, or change with a later name |
| References | Configuration of the resource | Nothing fails, users paste IDs |
| Singleton lists | Configuration of the resource | Nothing fails, and the fix is breaking later |
| Secrets | `sensitive` in the schema, or an override | The value shows in `spec` and `status` |
| Write-only arguments | The provider's write-only configuration | Generated as a plain field |
| Arguments that depend on each other | Late initialization | The API fills in both, and the next update is refused |
| Long creates and deletes | Timeouts of the resource | Works in a small test only |
| Examples in both scopes | `examples/` | A resource without one is never tested |
| README row, resource count, group list | README | |

Fixing a reference, a list or a secret after a release changes the CRD, so settle
them before the merge.

**Read in the upstream source**, because the schema doesn't show it:
- what `Read` does with an empty ID and with a 404;
- the validators: "at most one", "exactly one of", "conflicts with";
- creates with two API calls, and private state;
- arguments that replace the object when they change.

**The example** has to set every part that was configured by hand: each reference by
selector, each converted list, each secret. Otherwise a green test proves nothing
about them.
