---
description: Some upstream resources skip a delete when a token from their create doesn't match. Upjet always loses the token, so every read has to forget it
tags: [task/bump]
verified: 2026-12-17
---

Since v0.2.0, `internal/takeover` in the Terraform provider records a token for each
create, in memory and in private state. A delete returns without calling the API when
the two differ. Under upjet they always differ, because it keeps no private state.

It's harmless as long as `Read` of the resource forgets the token: upjet reads before
it deletes. That holds for the spend limit, the federation rule workspace, the workspace
service account, the bundle target and the Slack channel.

**On a bump:** look for new users of `internal/takeover`. One without that call in its
`Read` would leave the external object behind on a delete, without an error.
