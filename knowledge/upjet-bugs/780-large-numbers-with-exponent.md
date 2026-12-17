---
description: "A number of 1000000 or more that is converted to a string gets an exponent, such as 1e+06"
tags: [task/triage, task/config]
verified: 2026-12-17
issue: https://github.com/crossplane/upjet/issues/780
status: fixed
fixedBy: a9da5e791e7f81d628cec1020a86161ece0494e8
---

**Applies to:** arguments and IDs with a conversion from float to string.

**Sign:** `1e+06` in an API error or in an ID.

**Solution:** update upjet.
