---
description: A create that saves state and then fails in a second API call becomes Ready under upjet, because there is no equivalent of Terraform's taint
tags: [task/config, task/bump, task/triage]
verified: 2026-12-17
---

Some resources register an object, save the state, and then call the API again, for
example to activate it. If the second call fails, Terraform marks the resource as
tainted and replaces it. Upjet keeps the partial state: the next read finds the
object, and the managed resource becomes Ready and up to date. Only the event of the
create shows the error.

**How to check:** in the upstream `Create`, look for a call to the API after
`resp.State.Set`.

**How to apply:** document it in the README and in the example, and name the status
field that shows the unfinished state. Mention it in the pull request that adds the
resource.
