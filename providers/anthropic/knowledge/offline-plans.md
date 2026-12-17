---
description: Reproducing and pinning a wrong diff for the Anthropic provider without a cluster, credentials or API calls
tags: [task/triage, task/config, task/bump]
verified: 2026-12-17
---

`cmd/provider/diffserver_test.go` plans manifests with the linked Terraform provider,
a placeholder key and no network:

- `TestObservedResourcesAreUpToDate`: each manifest in `testdata/observed/` against
  itself. An update loop fails here.
- `TestDiffServerPlan`: what a change to one of them plans: update, replace, nothing.
- `TestExamplesPlanAsCreate`: every example as a create.

**For an issue about a wrong or endless update:** take the object from the issue, with
`status`, replace real IDs by example ones, add it to `testdata/observed/` and watch
it fail. The fix then makes it pass, and the manifest stays as the test.

Limits: no API behaviour, no defaults set by the API, no validators. Fields are named
after the Terraform attribute, so a rotated secret shows up as `...WoVersion`.
