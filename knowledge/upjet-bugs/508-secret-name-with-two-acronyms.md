---
description: "The Secret of a sensitive argument is never read when its name ends in two acronyms, such as sas_url or gcp_json_credentials"
tags: [task/triage, task/config]
verified: 2026-12-17
issue: https://github.com/crossplane/upjet/issues/508
status: open
---

**Applies to:** sensitive arguments with adjacent acronyms in their name.

The generated connection details mapping spells the field differently from its JSON
name, so the lookup finds nothing. There's no error.

**How to check:** compare `GetConnectionDetailsMapping` in `zz_*_terraformed.go` with
the JSON tag in `zz_*_types.go`. They have to be equal, apart from the path.
