---
description: "Behaviour of uptest v2.2.0 that silently skips steps or can't work: update parameters, disabled import, time budget, random values, ProviderConfigs"
tags: [task/e2e]
verified: 2026-12-17
sources:
  - https://github.com/crossplane/uptest/tree/v2.2.0
---

Read in the source of v2.2.0:

- **Steps:** apply, update, import, delete. Apply passes when every resource has the
  `Test` condition, which upjet sets only after a read with an empty plan.
- **The update step doesn't work.** The value of `uptest.upbound.io/update-parameter`
  is pasted unescaped into a double-quoted shell string and loses its quotes. Don't
  add the annotation. One root without it also turns the step off for the whole run.
- **The import step disappears for the whole run** if one root resource has
  `uptest.upbound.io/disable-import: "true"`. Test such an example alone.
- **The timeout is one budget** for all steps together, 1200 seconds by default. The
  largest `uptest.upbound.io/timeout` in the run wins.
- **The import step** restarts the provider, clears the conditions and expects the
  same ID afterwards. It also shows errors in rebuilding state from the object.
- **`${Rand.RFC1123Subdomain}`** gets a new value at every occurrence. Two fields
  that need the same random name have to be linked by a reference.
- **Root resource:** the document whose `meta.upbound.io/example-id` is
  `<group>/<version>/<kind>` of itself.
- **ProviderConfigs have no conditions**, so a file that contains one never passes.
  Create them in the setup script.
- Files in the list that aren't YAML manifests stop the run before it starts.

`uptest e2e <list> --render-only` shows the steps without a cluster.
