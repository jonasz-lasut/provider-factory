---
description: "The status of an asynchronous resource doesn't change while a create or an update is running"
tags: [task/triage, task/config]
verified: 2026-12-17
issue: https://github.com/crossplane/upjet/issues/662
status: open
---

**Applies to:** asynchronous resources.

The observe step is skipped as long as an operation runs. A cluster that takes an hour
to update shows its old state for an hour.

**Not a bug of the provider's configuration.** The condition `AsyncOperation` tells that
an operation is running.
