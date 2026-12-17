---
description: Tells a real regression from a blocked API, a leftover object, a timeout or a conflict when an end-to-end run fails
tags: [task/e2e, task/bump]
verified: 2026-12-17
sources:
  - https://github.com/crossplane/uptest
---

| Sign | Meaning | Next step |
| --- | --- | --- |
| Synced and Ready, no `Test` condition, repeated updates | Update loop | Real defect, see the note on update loops |
| `observe failed` before anything was created | Wrong external name setup | Real defect |
| 403 or 404 on **create** that says not enabled, or a bare 404 for a whole path | The API isn't switched on for the test account | Mark the example manual, say what access is needed |
| "Already exists" | Leftover of an earlier run, or two examples with one name | Remove the leftover or split the group, then run again |
| Every step passed, then `signal: killed` | Time budget used up | Raise `uptest.upbound.io/timeout` on the slow example |
| Other resources wait on one that can't be created | One bad example blocks the group | Run it alone |
| The delete step fails | Deletion protection, or a parent deleted before its children | Fix the example |
| `cannot get credentials secret` | The run includes a ProviderConfig example, or the secret isn't set | Fix the list or the setup |

`IsNotFoundDiagnosticFn` isn't the answer to a 404 on create.

**How to apply**
- Run only the failed examples again. The others have their result.
- One repeat is fine when the sign points to the environment. After the same failure
  twice, stop and label the pull request.
- Never make a run green by removing the failing example from the list.
