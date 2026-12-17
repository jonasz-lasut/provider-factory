---
description: "A Secret reference that can't be resolved is left out without an error, and the resource is created without the value"
tags: [task/triage, task/config]
verified: 2026-12-17
issue: https://github.com/crossplane/upjet/issues/651
status: open
---

**Applies to:** all sensitive arguments.

**Sign:** a resource that was created together with its Secret has no password, or the
API complains about a missing argument. A later reconcile can fix it.

**Workaround:** create the Secret first.
