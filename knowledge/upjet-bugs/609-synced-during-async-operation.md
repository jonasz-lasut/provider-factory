---
description: "The condition Synced stays True while an asynchronous operation is running"
tags: [task/triage, task/config]
verified: 2026-12-17
issue: https://github.com/crossplane/upjet/issues/609
status: open
---

**Applies to:** asynchronous resources.

`Synced=True` means that the operation was started. Look at the condition
`AsyncOperation` for its progress.

**Not a bug of the provider's configuration.**
